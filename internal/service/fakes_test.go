package service

import (
	"context"
	"gopherledger/internal/domain"
	"sort"
	"time"
)

// fakeService представляет реализацию фейкового репозитория для тестирования
type fakeStore struct {
	users        map[int64]*domain.User
	usersByLogin map[string]*domain.User
	orders       map[string]*domain.Order
	balances     map[int64]*domain.Balance
	withdrawals  map[int64][]*domain.Withdrawal
	nextID       int64

	oauthIdentities map[string]int64
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		users:           make(map[int64]*domain.User),
		usersByLogin:    make(map[string]*domain.User),
		orders:          make(map[string]*domain.Order),
		balances:        make(map[int64]*domain.Balance),
		withdrawals:     make(map[int64][]*domain.Withdrawal),
		oauthIdentities: make(map[string]int64),
	}
}

func (s *fakeStore) CreateUser(login, passwordHash string) (*domain.User, error) {
	if _, exists := s.usersByLogin[login]; exists {
		return nil, domain.ErrUserExists
	}

	s.nextID++

	newUser := &domain.User{
		ID:           s.nextID,
		Login:        login,
		PasswordHash: passwordHash,
	}
	s.users[newUser.ID] = newUser
	s.usersByLogin[newUser.Login] = newUser

	s.balances[newUser.ID] = &domain.Balance{}

	s.withdrawals[newUser.ID] = make([]*domain.Withdrawal, 0)
	return newUser, nil
}

func (s *fakeStore) GetUserByLogin(login string) (*domain.User, error) {
	user, ok := s.usersByLogin[login]
	if !ok {
		return nil, domain.ErrUserNotFound
	}

	return user, nil
}

func (s *fakeStore) CreateOrder(userID int64, number string) (*domain.Order, error) {
	if order, exists := s.orders[number]; exists {
		if order.UserID == userID {
			return nil, domain.ErrOrderOwnedByUser
		}
		return nil, domain.ErrOrderExists
	}

	s.nextID++

	newOrder := &domain.Order{
		ID:         s.nextID,
		UserID:     userID,
		Number:     number,
		Status:     domain.OrderStatusNew,
		UploadedAt: time.Now(),
	}

	s.orders[newOrder.Number] = newOrder
	return newOrder, nil
}

func (s *fakeStore) GetUserOrders(userID int64) ([]domain.Order, error) {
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

func (s *fakeStore) GetOrdersForProcessing() ([]domain.Order, error) {
	orders := make([]domain.Order, 0, len(s.orders))
	for _, order := range s.orders {
		if order.Status == domain.OrderStatusProcessing || order.Status == domain.OrderStatusNew {
			orders = append(orders, *order)
		}
	}
	return orders, nil
}

func (s *fakeStore) UpdateOrderStatus(number, status string, accrual float64) error {
	order, ok := s.orders[number]
	if !ok {
		return domain.ErrInvalidOrder
	}

	if status == domain.OrderStatusProcessed && accrual > 0 {
		balance, ok := s.balances[order.UserID]
		if !ok {
			return domain.ErrUserNotFound
		}
		balance.Current += accrual
	}

	order.Status = status
	order.Accrual = accrual
	return nil
}

func (s *fakeStore) GetBalance(userID int64) (domain.Balance, error) {
	balance, ok := s.balances[userID]
	if !ok {
		return domain.Balance{}, domain.ErrUserNotFound
	}

	return *balance, nil
}

func (s *fakeStore) Withdraw(userID int64, orderNumber string, sum float64) error {
	balance, ok := s.balances[userID]
	if !ok {
		return domain.ErrUserNotFound
	}

	if balance.Current < sum {
		return domain.ErrInsufficientFunds
	}
	balance.Current -= sum
	balance.Withdrawn += sum

	s.nextID++
	s.withdrawals[userID] = append(s.withdrawals[userID], &domain.Withdrawal{
		ID:          s.nextID,
		UserID:      userID,
		OrderNumber: orderNumber,
		Sum:         sum,
		ProcessedAt: time.Now(),
	})
	return nil
}

func (s *fakeStore) GetWithdrawals(userID int64) ([]domain.Withdrawal, error) {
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

func (s *fakeStore) GetStats() (domain.Stats, error) {
	stats := domain.Stats{
		OrdersByStatus: make(map[string]int64),
	}

	stats.TotalUsers = int64(len(s.users))

	for _, order := range s.orders {
		stats.OrdersByStatus[order.Status]++
	}

	for _, balance := range s.balances {
		stats.TotalAccrual += balance.Current + balance.Withdrawn
		stats.TotalWithdrawn += balance.Withdrawn
	}

	return stats, nil
}

// Вспомогательная функция для генерации уникального составного ключа мапы
func makeOAuthKey(provider, providerID string) string {
	return provider + ":" + providerID
}

func (s *fakeStore) GetUserIDByOAuth(provider, providerID string) (int64, error) {
	key := makeOAuthKey(provider, providerID)
	userID, ok := s.oauthIdentities[key]
	if !ok {
		return 0, domain.ErrUserNotFound
	}
	return userID, nil
}

func (s *fakeStore) LinkOAuthIdentity(userID int64, provider, providerID string) error {
	if _, exists := s.users[userID]; !exists {
		return domain.ErrUserNotFound
	}

	key := makeOAuthKey(provider, providerID)
	if _, exists := s.oauthIdentities[key]; exists {
		return domain.ErrUserExists
	}

	s.oauthIdentities[key] = userID
	return nil
}

func (s *fakeStore) CreateUserWithOAuth(login, provider, providerID string) (*domain.User, error) {
	key := makeOAuthKey(provider, providerID)
	if _, exists := s.oauthIdentities[key]; exists {
		return nil, domain.ErrUserExists
	}
	if _, exists := s.usersByLogin[login]; exists {
		return nil, domain.ErrUserExists
	}

	s.nextID++

	newUser := &domain.User{
		ID:           s.nextID,
		Login:        login,
		PasswordHash: "",
	}

	s.users[newUser.ID] = newUser
	s.usersByLogin[newUser.Login] = newUser

	s.balances[newUser.ID] = &domain.Balance{}
	s.withdrawals[newUser.ID] = make([]*domain.Withdrawal, 0)

	s.oauthIdentities[key] = newUser.ID

	return newUser, nil
}

// Пустая заглушка для интерфейса TokenGenerator.
type stubTokenGenerator struct{}

func (s stubTokenGenerator) GenerateToken(userID int64) (string, error) {
	return "fake-token", nil
}

// Пустая заглушка для интерфейса OrderProducer
type stubOrderProducer struct{}

func (s stubOrderProducer) PublishOrderCreated(ctx context.Context, orderNumber string) error {
	return nil // Просто «проглатываем» вызов
}
