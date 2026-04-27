// Пакет store реализует хранилище данных в памяти.
// Используйте отдельные мьютексы для независимых групп данных.
// Реализуйте этот пакет самостоятельно.
package store

import (
	"gopherledger/internal/domain"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// Store хранит все данные приложения в памяти.
// Добавьте средства защиты конкурентного доступа самостоятельно.
type Store struct {
	// Мьютексы для различных групп
	userMu      sync.RWMutex
	ordersMu    sync.RWMutex
	balanceMu   sync.RWMutex
	withdrawnMu sync.RWMutex

	// users хранит пользователей по их ID
	users map[int64]*domain.User

	// usersByLogin хранит пользователей по логину - для быстрого поиска при авторизации
	usersByLogin map[string]*domain.User

	// orders хранит заказы по номеру заказа
	orders map[string]*domain.Order

	// balances хранит текущий баланс каждого пользователя по его ID
	balances map[int64]*domain.Balance

	// withdrawals хранит историю списаний для каждого пользователя по его ID
	withdrawals map[int64][]*domain.Withdrawal

	// nextID используется для генерации уникальных числовых ID
	nextID int64
}

// New создаёт и возвращает новое пустое хранилище.
func New() *Store {
	return &Store{
		users:        make(map[int64]*domain.User),
		usersByLogin: make(map[string]*domain.User),
		orders:       make(map[string]*domain.Order),
		balances:     make(map[int64]*domain.Balance),
		withdrawals:  make(map[int64][]*domain.Withdrawal),
	}
}

// CreateUser добавляет нового пользователя.
// Возвращает domain.ErrUserExists если логин уже занят.
func (s *Store) CreateUser(login, passwordHash string) (*domain.User, error) {
	s.userMu.Lock()
	defer s.userMu.Unlock()

	if _, exists := s.usersByLogin[login]; exists {
		return nil, domain.ErrUserExists
	}

	userID := atomic.AddInt64(&s.nextID, 1)

	newUser := &domain.User{
		ID:           userID,
		Login:        login,
		PasswordHash: passwordHash,
	}
	s.users[newUser.ID] = newUser
	s.usersByLogin[newUser.Login] = newUser

	s.balanceMu.Lock()
	s.balances[newUser.ID] = &domain.Balance{
		Current:   0.0,
		Withdrawn: 0.0,
	}
	s.balanceMu.Unlock()

	s.withdrawnMu.Lock()
	s.withdrawals[newUser.ID] = make([]*domain.Withdrawal, 0)
	s.withdrawnMu.Unlock()

	return newUser, nil
}

// GetUserByLogin возвращает пользователя по логину.
// Возвращает domain.ErrUserNotFound если пользователь не найден.
func (s *Store) GetUserByLogin(login string) (*domain.User, error) {
	s.userMu.RLock()
	defer s.userMu.RUnlock()

	user, ok := s.usersByLogin[login]
	if !ok {
		return nil, domain.ErrUserNotFound
	}
	return user, nil
}

// CreateOrder добавляет новый заказ для пользователя.
// Возвращает domain.ErrOrderOwnedByUser если этот пользователь уже загружал этот номер.
// Возвращает domain.ErrOrderExists если номер принадлежит другому пользователю.
func (s *Store) CreateOrder(userID int64, number string) (*domain.Order, error) {
	s.ordersMu.Lock()
	defer s.ordersMu.Unlock()

	if order, exists := s.orders[number]; exists {
		if order.UserID == userID {
			return nil, domain.ErrOrderOwnedByUser
		}
		return nil, domain.ErrOrderExists
	}

	orderID := atomic.AddInt64(&s.nextID, 1)

	newOrder := &domain.Order{
		ID:         orderID,
		UserID:     userID,
		Number:     number,
		Status:     domain.OrderStatusNew,
		UploadedAt: time.Now(),
	}

	s.orders[newOrder.Number] = newOrder
	return newOrder, nil
}

// GetUserOrders возвращает все заказы пользователя, сначала новые.
func (s *Store) GetUserOrders(userID int64) ([]domain.Order, error) {
	s.ordersMu.RLock()
	defer s.ordersMu.RUnlock()

	orders := make([]domain.Order, 0, len(s.orders))
	for _, order := range s.orders {
		if order.UserID == userID {
			orders = append(orders, *order)
		}
	}
	sort.Slice(orders, func(i, j int) bool {
		return orders[i].UploadedAt.After(orders[j].UploadedAt)
	})
	return orders, nil
}

// GetOrdersForProcessing возвращает все заказы в статусе NEW или PROCESSING.
func (s *Store) GetOrdersForProcessing() ([]domain.Order, error) {
	s.ordersMu.RLock()
	defer s.ordersMu.RUnlock()

	orders := make([]domain.Order, 0, len(s.orders))
	for _, order := range s.orders {
		if order.Status == domain.OrderStatusProcessing || order.Status == domain.OrderStatusNew {
			orders = append(orders, *order)
		}
	}
	return orders, nil
}

// UpdateOrderStatus обновляет статус и начисление заказа.
// Если статус PROCESSED и accrual > 0, баланс пользователя пополняется.
func (s *Store) UpdateOrderStatus(number, status string, accrual float64) error {
	s.ordersMu.Lock()
	defer s.ordersMu.Unlock()

	order, ok := s.orders[number]
	if !ok {
		return domain.ErrInvalidOrder
	}

	if status == domain.OrderStatusProcessed && accrual > 0 {
		s.balanceMu.Lock()
		balance, ok := s.balances[order.UserID]
		if !ok {
			s.balanceMu.Unlock()
			return domain.ErrUserNotFound
		}
		balance.Current += accrual
		s.balanceMu.Unlock()
	}

	order.Status = status
	order.Accrual = accrual
	return nil
}

// GetBalance возвращает баланс пользователя.
func (s *Store) GetBalance(userID int64) (domain.Balance, error) {
	s.balanceMu.RLock()
	defer s.balanceMu.RUnlock()

	balance, ok := s.balances[userID]
	if !ok {
		return domain.Balance{}, domain.ErrUserNotFound
	}

	return *balance, nil
}

// Withdraw списывает сумму с баланса и записывает операцию.
// Возвращает domain.ErrInsufficientFunds если баланса не хватает.
// Обе операции должны быть атомарны: либо обе успешны, либо ни одна.
func (s *Store) Withdraw(userID int64, orderNumber string, sum float64) error {
	s.balanceMu.Lock()
	defer s.balanceMu.Unlock()

	balance, ok := s.balances[userID]
	if !ok {
		return domain.ErrUserNotFound
	}

	if balance.Current < sum {
		return domain.ErrInsufficientFunds
	}
	balance.Current -= sum
	balance.Withdrawn += sum

	s.withdrawnMu.Lock()
	withdrawalID := atomic.AddInt64(&s.nextID, 1)
	s.withdrawals[userID] = append(s.withdrawals[userID], &domain.Withdrawal{
		ID:          withdrawalID,
		UserID:      userID,
		OrderNumber: orderNumber,
		Sum:         sum,
		ProcessedAt: time.Now(),
	})
	s.withdrawnMu.Unlock()
	return nil
}

// GetWithdrawals возвращает историю списаний пользователя, сначала новые.
func (s *Store) GetWithdrawals(userID int64) ([]domain.Withdrawal, error) {
	s.withdrawnMu.RLock()
	defer s.withdrawnMu.RUnlock()

	source, ok := s.withdrawals[userID]
	if !ok {
		return nil, domain.ErrUserNotFound
	}

	userWithdrawals := make([]domain.Withdrawal, 0, len(source))

	for i := len(source) - 1; i >= 0; i-- {
		userWithdrawals = append(userWithdrawals, *source[i])
	}
	return userWithdrawals, nil
}

// GetStats возвращает основную статистику по сервису
func (s *Store) GetStats() (domain.Stats, error) {
	stats := domain.Stats{
		OrdersByStatus: make(map[string]int64),
	}

	s.userMu.RLock()
	stats.TotalUsers = int64(len(s.users))
	s.userMu.RUnlock()

	s.ordersMu.RLock()
	for _, order := range s.orders {
		stats.OrdersByStatus[order.Status]++
	}
	s.ordersMu.RUnlock()

	s.balanceMu.RLock()
	for _, balance := range s.balances {
		stats.TotalAccrual += balance.Current + balance.Withdrawn
		stats.TotalWithdrawn += balance.Withdrawn
	}
	s.balanceMu.RUnlock()

	return stats, nil
}
