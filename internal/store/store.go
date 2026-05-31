// Пакет store реализует хранилище данных в памяти.
// Используйте отдельные мьютексы для независимых групп данных.
// Реализуйте этот пакет самостоятельно.
package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"gopherledger/internal/domain"
	"log"

	"github.com/jackc/pgx/v5/pgconn"
)

// Store хранит все данные приложения в памяти.
// Добавьте средства защиты конкурентного доступа самостоятельно.
type Store struct {
	db *sql.DB
}

// New создаёт и возвращает новое пустое хранилище.
func New(db *sql.DB) *Store {
	return &Store{
		db: db,
	}
}

// CreateUser добавляет нового пользователя.
// Возвращает domain.ErrUserExists если логин уже занят.
func (s *Store) CreateUser(login, passwordHash string) (*domain.User, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("не удалось начать транзакцию: %w", err)
	}
	defer tx.Rollback()

	var newID int64
	userQuery := `INSERT INTO Users (login, password) VALUES ($1, $2) RETURNING id;`
	err = tx.QueryRow(userQuery, login, passwordHash).Scan(&newID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			switch pgErr.Code {
			case "23505":
				return nil, domain.ErrUserExists
			}
		}
		return nil, fmt.Errorf("ошибка создания пользователя: %w", err)
	}

	balanceQuery := `INSERT INTO Balances (user_id, current, withdrawn) VALUES ($1, 0, 0);`
	_, err = tx.Exec(balanceQuery, newID)
	if err != nil {
		return nil, fmt.Errorf("ошибка создания баланса пользователя: %w", err)
	}

	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("не удалось зафиксировать транзакцию: %w", err)
	}

	user := &domain.User{
		ID:           newID,
		Login:        login,
		PasswordHash: passwordHash,
	}
	return user, nil
}

// GetUserByLogin возвращает пользователя по логину.
// Возвращает domain.ErrUserNotFound если пользователь не найден.
func (s *Store) GetUserByLogin(login string) (*domain.User, error) {
	var user domain.User
	query := `SELECT id, login, COALESCE(password, '') FROM Users WHERE login = $1;`

	err := s.db.QueryRow(query, login).Scan(&user.ID, &user.Login, &user.PasswordHash)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrUserNotFound
		}
		return nil, fmt.Errorf("ошибка получения пользователя по логину: %w", err)
	}

	return &user, nil
}

func (s *Store) GetUserIDByOAuth(provider, providerID string) (int64, error) {
	var userID int64

	query := `SELECT user_id FROM User_identities WHERE provider = $1 AND provider_user_id = $2;`

	err := s.db.QueryRow(query, provider, providerID).Scan(&userID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, domain.ErrUserNotFound
		}
		return 0, err
	}

	return userID, nil
}

func (s *Store) LinkOAuthIdentity(userID int64, provider, providerID string) error {
	insertQuery := `INSERT INTO User_identities (user_id, provider, provider_user_id) VALUES ($1, $2, $3)`

	_, err := s.db.Exec(insertQuery, userID, provider, providerID)
	if err != nil {
		return err
	}

	return nil
}

func (s *Store) CreateUserWithOAuth(login, provider, providerID string) (*domain.User, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("не удалось начать транзакцию: %w", err)
	}
	defer tx.Rollback()

	var newID int64
	userQuery := `INSERT INTO Users (login) VALUES ($1) RETURNING id;`
	err = tx.QueryRow(userQuery, login).Scan(&newID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			switch pgErr.Code {
			case "23505":
				return nil, domain.ErrUserExists
			}
		}
		return nil, fmt.Errorf("ошибка создания пользователя с oauth: %w", err)
	}

	balanceQuery := `INSERT INTO Balances (user_id, current, withdrawn) VALUES ($1, 0, 0);`
	_, err = tx.Exec(balanceQuery, newID)
	if err != nil {
		return nil, fmt.Errorf("ошибка создания баланса пользователя: %w", err)
	}

	oauthQuery := `INSERT INTO User_identities (user_id, provider, provider_user_id) VALUES ($1, $2, $3)`
	_, err = tx.Exec(oauthQuery, newID, provider, providerID)
	if err != nil {
		return nil, fmt.Errorf("ошибка привязки oauth идентичности: %w", err)
	}

	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("не удалось зафиксировать транзакцию: %w", err)
	}

	user := &domain.User{
		ID:    newID,
		Login: login,
	}
	return user, nil
}

// CreateOrder добавляет новый заказ для пользователя.
// Возвращает domain.ErrOrderOwnedByUser если этот пользователь уже загружал этот номер.
// Возвращает domain.ErrOrderExists если номер принадлежит другому пользователю.
func (s *Store) CreateOrder(userID int64, number string) (*domain.Order, error) {
	var orderID int64

	insertQuery := `INSERT INTO Orders (user_id, number, status, accrual) VALUES ($1, $2, $3, $4) RETURNING id;`

	err := s.db.QueryRow(insertQuery, userID, number, domain.OrderStatusNew, 0).Scan(&orderID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {

			var existingUserID int64
			selectQuery := `SELECT user_id FROM Orders WHERE number = $1;`

			selectErr := s.db.QueryRow(selectQuery, number).Scan(&existingUserID)
			if selectErr != nil {
				return nil, fmt.Errorf("ошибка проверки владельца заказа: %w", selectErr)
			}

			if existingUserID == userID {
				return nil, domain.ErrOrderOwnedByUser
			}
			return nil, domain.ErrOrderExists
		}

		return nil, fmt.Errorf("ошибка создания заказа: %w", err)
	}

	return &domain.Order{
		ID:     orderID,
		UserID: userID,
		Number: number,
		Status: domain.OrderStatusNew,
	}, nil
}

// GetUserOrders возвращает все заказы пользователя, сначала новые.
func (s *Store) GetUserOrders(userID int64) ([]domain.Order, error) {
	ordersQuery := `SELECT id, user_id, number, status, accrual, created_at FROM Orders WHERE user_id = $1`
	rows, err := s.db.Query(ordersQuery, userID)

	if err != nil {
		return nil, fmt.Errorf("ошибка получения заказов: %w", err)
	}

	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			log.Printf("ошибка закрытия строк: %v", closeErr)
		}
	}()

	orders := make([]domain.Order, 0)
	for rows.Next() {
		var o domain.Order

		err = rows.Scan(&o.ID, &o.UserID, &o.Number, &o.Status, &o.Accrual, &o.UploadedAt)
		if err != nil {
			return nil, fmt.Errorf("ошибка сканирования строки заказа: %w", err)
		}

		orders = append(orders, o)
	}

	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("ошибка во время чтения строк заказов: %w", err)
	}

	return orders, nil
}

// GetOrdersForProcessing возвращает все заказы в статусе NEW или PROCESSING.
func (s *Store) GetOrdersForProcessing() ([]domain.Order, error) {
	ordersQuery := `SELECT id, user_id, number, status, accrual, created_at FROM Orders WHERE status IN ($1, $2);`
	rows, err := s.db.Query(ordersQuery, domain.OrderStatusNew, domain.OrderStatusProcessing)

	if err != nil {
		return nil, fmt.Errorf("ошибка получения заказов: %w", err)
	}

	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			log.Printf("ошибка закрытия строк: %v", closeErr)
		}
	}()

	orders := make([]domain.Order, 0)
	for rows.Next() {
		var o domain.Order

		err = rows.Scan(&o.ID, &o.UserID, &o.Number, &o.Status, &o.Accrual, &o.UploadedAt)
		if err != nil {
			return nil, fmt.Errorf("ошибка сканирования строки заказа: %w", err)
		}

		orders = append(orders, o)
	}

	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("ошибка во время чтения строк заказов: %w", err)
	}

	return orders, nil
}

// UpdateOrderStatus обновляет статус и начисление заказа.
// Если статус PROCESSED и accrual > 0, баланс пользователя пополняется.
func (s *Store) UpdateOrderStatus(number, status string, accrual float64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("не удалось начать транзакцию: %w", err)
	}
	defer tx.Rollback()

	var userID int64
	updateOrderQuery := `
        UPDATE Orders 
        SET status = $1, accrual = $2 
        WHERE number = $3 
        RETURNING user_id;`

	err = tx.QueryRow(updateOrderQuery, status, accrual, number).Scan(&userID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ErrInvalidOrder
		}
		return fmt.Errorf("ошибка обновления статуса заказа: %w", err)
	}

	if status == domain.OrderStatusProcessed && accrual > 0 {

		updateBalanceQuery := `
            UPDATE Balances 
            SET current = current + $1 
            WHERE user_id = $2;`

		res, err := tx.Exec(updateBalanceQuery, accrual, userID)
		if err != nil {
			return fmt.Errorf("ошибка начисления баллов на баланс: %w", err)
		}

		rowsAffected, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("ошибка проверки затронутых строк баланса: %w", err)
		}
		if rowsAffected == 0 {
			return fmt.Errorf("баланс для пользователя %d не найден", userID)
		}
	}

	if err = tx.Commit(); err != nil {
		return fmt.Errorf("не удалось зафиксировать транзакцию: %w", err)
	}

	return nil
}

// GetBalance возвращает баланс пользователя.
func (s *Store) GetBalance(userID int64) (domain.Balance, error) {
	balanceQuery := `SELECT current, withdrawn FROM Balances WHERE user_id = $1`
	var balance domain.Balance
	err := s.db.QueryRow(balanceQuery, userID).Scan(&balance.Current, &balance.Withdrawn)
	if err != nil {
		return domain.Balance{}, fmt.Errorf("ошибка получения баланса: %w", err)
	}
	return balance, nil
}

// Withdraw списывает сумму с баланса и записывает операцию.
// Возвращает domain.ErrInsufficientFunds если баланса не хватает.
// Обе операции должны быть атомарны: либо обе успешны, либо ни одна.
func (s *Store) Withdraw(userID int64, orderNumber string, sum float64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("не удалось начать транзакцию: %w", err)
	}
	defer tx.Rollback()

	balanceQuery := `
		UPDATE Balances 
		SET current = current - $1, withdrawn = withdrawn + $1 
        WHERE user_id = $2 AND current >= $1;`

	res, err := tx.Exec(balanceQuery, sum, userID)
	if err != nil {
		return fmt.Errorf("ошибка выполнения списания: %w", err)
	}

	rowsAffected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("ошибка проверки затронутых строк: %w", err)
	}

	if rowsAffected == 0 {
		return domain.ErrInsufficientFunds
	}

	withdrawalQuery := `INSERT INTO Withdrawals (user_id, order_number, sum) VALUES ($1, $2, $3)`
	_, err = tx.Exec(withdrawalQuery, userID, orderNumber, sum)
	if err != nil {
		return fmt.Errorf("ошибка записи списания: %w", err)
	}

	if err = tx.Commit(); err != nil {
		return fmt.Errorf("не удалось зафиксировать транзакцию: %w", err)
	}
	return nil
}

// GetWithdrawals возвращает историю списаний пользователя, сначала новые.
func (s *Store) GetWithdrawals(userID int64) ([]domain.Withdrawal, error) {
	withdrawalsQuery := `SELECT id, user_id, order_number, sum, processed_at 
						 FROM Withdrawals 
						 WHERE user_id = $1 
						 ORDER BY processed_at DESC`

	rows, err := s.db.Query(withdrawalsQuery, userID)

	if err != nil {
		return nil, fmt.Errorf("ошибка получения списаний: %w", err)
	}

	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			log.Printf("ошибка закрытия строк: %v", closeErr)
		}
	}()

	withdrawals := make([]domain.Withdrawal, 0)
	for rows.Next() {
		var w domain.Withdrawal

		err = rows.Scan(&w.ID, &w.UserID, &w.OrderNumber, &w.Sum, &w.ProcessedAt)
		if err != nil {
			return nil, fmt.Errorf("ошибка сканирования строки списания: %w", err)
		}

		withdrawals = append(withdrawals, w)
	}

	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("ошибка во время чтения строк списаний: %w", err)
	}

	return withdrawals, nil
}

// GetStats возвращает основную статистику по сервису
func (s *Store) GetStats() (domain.Stats, error) {
	query := `
        WITH 
        user_stats AS (SELECT COUNT(*) AS total_users FROM Users),
        order_sums AS (SELECT COALESCE(SUM(accrual), 0) AS total_accrual FROM Orders),
        balance_sums AS (SELECT COALESCE(SUM(withdrawn), 0) AS total_withdrawn FROM Balances),
        order_counts AS (
            SELECT COALESCE(jsonb_object_agg(status, cnt), '{}'::jsonb) AS statuses_json
            FROM (SELECT status, COUNT(*) AS cnt FROM Orders GROUP BY status) sub
        )
        SELECT u.total_users, o_sum.total_accrual, b_sum.total_withdrawn, o_cnt.statuses_json
        FROM user_stats u
        CROSS JOIN order_sums o_sum
        CROSS JOIN balance_sums b_sum
        CROSS JOIN order_counts o_cnt;
    `

	var stats domain.Stats
	var rawJSON []byte

	err := s.db.QueryRow(query).Scan(
		&stats.TotalUsers,
		&stats.TotalAccrual,
		&stats.TotalWithdrawn,
		&rawJSON, // Читаем байты сюда
	)
	if err != nil {
		return domain.Stats{}, fmt.Errorf("ошибка сбора статистики из БД: %w", err)
	}

	stats.OrdersByStatus = make(map[string]int64)
	if len(rawJSON) > 0 {
		if err := json.Unmarshal(rawJSON, &stats.OrdersByStatus); err != nil {
			return domain.Stats{}, fmt.Errorf("ошибка десериализации статусов: %w", err)
		}
	}

	return stats, nil
}
