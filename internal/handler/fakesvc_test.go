package handler

import "gopherledger/internal/domain"

// fakeService представляет реализацию фейкового сервиса для тестирования
type fakeService struct {
	RegisterUserFunc       func(login, password string) (string, error)
	LoginUserFunc          func(login, password string) (string, error)
	CreateOrderFunc        func(userID int64, number string) (*domain.Order, error)
	GetUserOrdersFunc      func(userID int64) ([]domain.Order, error)
	GetBalanceFunc         func(userID int64) (domain.Balance, error)
	WithdrawFunc           func(userID int64, orderNumber string, sum float64) error
	GetWithdrawalsFunc     func(userID int64) ([]domain.Withdrawal, error)
	GetServiceStatsFunc    func() (domain.Stats, error)
	LoginUserWithOAuthFunc func(provider, code string) (string, error)
	GetOAuthAuthURLFunc    func(providerName string, state string) (string, error)
}

func (f *fakeService) RegisterUser(login, password string) (string, error) {
	return f.RegisterUserFunc(login, password)
}

func (f *fakeService) LoginUser(login, password string) (string, error) {
	return f.LoginUserFunc(login, password)
}

func (f *fakeService) CreateOrder(userID int64, number string) (*domain.Order, error) {
	return f.CreateOrderFunc(userID, number)
}

func (f *fakeService) GetUserOrders(userID int64) ([]domain.Order, error) {
	return f.GetUserOrdersFunc(userID)
}

func (f *fakeService) GetBalance(userID int64) (domain.Balance, error) {
	return f.GetBalanceFunc(userID)
}

func (f *fakeService) Withdraw(userID int64, orderNumber string, sum float64) error {
	return f.WithdrawFunc(userID, orderNumber, sum)
}

func (f *fakeService) GetWithdrawals(userID int64) ([]domain.Withdrawal, error) {
	return f.GetWithdrawalsFunc(userID)
}

func (f *fakeService) GetServiceStats() (domain.Stats, error) {
	return f.GetServiceStatsFunc()
}

func (f *fakeService) LoginUserWithOAuth(provider, code string) (string, error) {
	return f.LoginUserWithOAuthFunc(provider, code)
}

func (f *fakeService) GetOAuthAuthURL(providerName string, state string) (string, error) {
	return f.GetOAuthAuthURLFunc(providerName, state)
}
