// Пакет service содержит бизнес-логику приложения.
//
// Взаимодействие с хранилищем осуществляется через интерфейс.
// Определите этот интерфейс здесь, по месту использования.
package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"gopherledger/internal/auth"
	"log"
	"math/rand"
	"strconv"
	"time"

	"gopherledger/internal/domain"
)

type Repository interface {
	CreateUser(login, passwordHash string) (*domain.User, error)
	CreateUserWithOAuth(login, provider, providerID string) (*domain.User, error)
	GetUserByLogin(login string) (*domain.User, error)
	GetUserIDByOAuth(provider, providerID string) (int64, error)
	LinkOAuthIdentity(userID int64, provider, providerID string) error

	CreateOrder(userID int64, number string) (*domain.Order, error)
	GetUserOrders(userID int64) ([]domain.Order, error)
	GetOrdersForProcessing() ([]domain.Order, error)
	UpdateOrderStatus(number, status string, accrual float64) error

	GetBalance(userID int64) (domain.Balance, error)
	Withdraw(userID int64, orderNumber string, sum float64) error
	GetWithdrawals(userID int64) ([]domain.Withdrawal, error)

	GetStats() (domain.Stats, error)
}

type TokenGenerator interface {
	GenerateToken(userID int64) (string, error)
}

type OrderProducer interface {
	PublishOrderCreated(ctx context.Context, orderNumber string) error
}

// Service реализует бизнес-логику приложения.
// Замените поле repo в структуре на свой интерфейс.
//
// processingOrders хранит номера заказов, которые сейчас обрабатываются воркером.
// Защитите конкурентный доступ к этому полю самостоятельно.
type Service struct {
	repo           Repository
	tg             TokenGenerator
	oauthProviders map[string]auth.OAuthProvider
	orderProducer  OrderProducer
}

// New создаёт Service.
func New(repo Repository, tg TokenGenerator, oauthProviders map[string]auth.OAuthProvider, orderProducer OrderProducer) *Service {
	return &Service{
		repo:           repo,
		tg:             tg,
		oauthProviders: oauthProviders,
		orderProducer:  orderProducer,
	}
}

// ---------------------------------------------------------------------------
// Методы бизнес-логики - реализуйте самостоятельно
// ---------------------------------------------------------------------------

// RegisterUser регистрирует нового пользователя и возвращает токен аутентификации.
// Хешируйте пароль перед сохранением с помощью crypto/sha256.
func (s *Service) RegisterUser(login, password string) (string, error) {
	passwordHash := hashPassword(password)

	user, err := s.repo.CreateUser(login, passwordHash)
	if err != nil {
		return "", err
	}

	token, err := s.tg.GenerateToken(user.ID)
	if err != nil {
		return "", err
	}
	return token, nil
}

// LoginUser проверяет учётные данные и возвращает токен аутентификации.
func (s *Service) LoginUser(login, password string) (string, error) {
	user, err := s.repo.GetUserByLogin(login)
	if err != nil {
		return "", err
	}

	passwordHash := hashPassword(password)
	if passwordHash != user.PasswordHash {
		return "", domain.ErrInvalidPassword
	}

	token, err := s.tg.GenerateToken(user.ID)
	if err != nil {
		return "", err
	}
	return token, nil
}

func (s *Service) LoginUserWithOAuth(providerName, code string) (string, error) {
	// Ищем провайдера
	provider, ok := s.oauthProviders[providerName]
	if !ok {
		return "", fmt.Errorf("неизвестный провайдер: %s", providerName)
	}

	// Получаем ID и email через провайдера
	providerID, email, err := provider.ExchangeCode(code)
	if err != nil {
		return "", err
	}

	// Проверяем существования связи с провайдером
	userID, err := s.repo.GetUserIDByOAuth(providerName, providerID)
	if err == nil {
		return s.tg.GenerateToken(userID)
	}

	if !errors.Is(err, domain.ErrUserNotFound) {
		return "", fmt.Errorf("ошибка проверки oauth связи: %w", err)
	}

	// Проверим наличие пользователя по обычному входу
	user, err := s.repo.GetUserByLogin(email)
	if err == nil {
		// Добавляем связь
		err = s.repo.LinkOAuthIdentity(user.ID, providerName, providerID)
		if err != nil {
			return "", fmt.Errorf("ошибка добавления oauth связи: %w", err)
		}
		return s.tg.GenerateToken(user.ID)
	}

	if !errors.Is(err, domain.ErrUserNotFound) {
		return "", fmt.Errorf("ошибка проверки существования пользователя: %w", err)
	}

	// Запускаем процесс "ленивой" регистрации
	newUser, err := s.repo.CreateUserWithOAuth(email, providerName, providerID)
	if err != nil {
		return "", fmt.Errorf("ошибка создания пользователя с oauth: %w", err)
	}

	return s.tg.GenerateToken(newUser.ID)
}

// GetOAuthAuthURL находит провайдера и возвращает собранный URL для входа
func (s *Service) GetOAuthAuthURL(providerName string, state string) (string, error) {
	// Ищем провайдера
	provider, ok := s.oauthProviders[providerName]
	if !ok {
		return "", fmt.Errorf("неизвестный провайдер: %s", providerName)
	}

	// Вызываем метод генерации URL у конкретного провайдера
	url := provider.AuthURL(state)

	return url, nil
}

func hashPassword(password string) string {
	hash := sha256.Sum256([]byte(password))
	return hex.EncodeToString(hash[:])
}

// CreateOrder проверяет номер заказа по алгоритму Луна и сохраняет заказ.
func (s *Service) CreateOrder(userID int64, number string) (*domain.Order, error) {
	if !validateLuhn(number) {
		return nil, domain.ErrInvalidOrder
	}
	newOrder, err := s.repo.CreateOrder(userID, number)
	if err != nil {
		return nil, err
	}

	err = s.orderProducer.PublishOrderCreated(context.Background(), number)
	if err != nil {
		log.Printf("ошибка отправки заказа %s в Kafka: %v", newOrder.Number, err)
	}

	return newOrder, nil
}

// GetUserOrders возвращает все заказы пользователя.
func (s *Service) GetUserOrders(userID int64) ([]domain.Order, error) {
	userOrders, err := s.repo.GetUserOrders(userID)
	return userOrders, err
}

// GetBalance возвращает текущий баланс пользователя.
func (s *Service) GetBalance(userID int64) (domain.Balance, error) {
	userBalance, err := s.repo.GetBalance(userID)
	return userBalance, err
}

// Withdraw проверяет номер заказа по алгоритму Луна и списывает сумму с баланса.
func (s *Service) Withdraw(userID int64, orderNumber string, sum float64) error {
	if f := validateLuhn(orderNumber); !f {
		return domain.ErrInvalidOrder
	}
	err := s.repo.Withdraw(userID, orderNumber, sum)
	return err
}

// GetWithdrawals возвращает историю списаний пользователя.
func (s *Service) GetWithdrawals(userID int64) ([]domain.Withdrawal, error) {
	userWithdrawals, err := s.repo.GetWithdrawals(userID)
	return userWithdrawals, err
}

// GetServiceStats возвращает статистику сервиса
func (s *Service) GetServiceStats() (domain.Stats, error) {
	stats, _ := s.repo.GetStats()
	return stats, nil
}

// validateLuhn проверяет контрольную сумму номера заказа по алгоритму Луна.
// Вызывается при загрузке заказа и при списании баллов.
func validateLuhn(number string) bool {
	ordNumber, err := strconv.Atoi(number)
	if err != nil {
		return false
	}
	return (ordNumber%10+checksum(ordNumber/10))%10 == 0
}
func checksum(number int) int {
	var luhn int

	for i := 0; number > 0; i++ {
		cur := number % 10

		if i%2 == 0 { // even
			cur = cur * 2
			if cur > 9 {
				cur = cur%10 + cur/10
			}
		}

		luhn += cur
		number = number / 10
	}
	return luhn % 10
}

// ProcessOrderAsync обрабатывает один заказ
func (s *Service) ProcessOrderAsync(ctx context.Context, number string) error {
	if err := s.repo.UpdateOrderStatus(number, domain.OrderStatusProcessing, 0); err != nil {
		return fmt.Errorf("ошибка обновления статуса на PROCESSING: %w", err)
	}

	select {
	case <-time.After(randomDelay()):
	case <-ctx.Done():
		return ctx.Err()
	}

	if isInvalid() {
		err := s.repo.UpdateOrderStatus(number, domain.OrderStatusInvalid, 0)
		if err != nil {
			return fmt.Errorf("ошибка обновления статуса на INVALID: %w", err)
		}
		return nil
	}
	accrual := randomAccrual()
	err := s.repo.UpdateOrderStatus(number, domain.OrderStatusProcessed, accrual)
	if err != nil {
		return fmt.Errorf("ошибка обновления статуса на PROCESSED: %w", err)
	}

	return nil
}

// ---------------------------------------------------------------------------
// Вспомогательные функции - предоставлены
// ---------------------------------------------------------------------------

// randomAccrual возвращает случайное начисление от 10 до 500 баллов.
func randomAccrual() float64 {
	return float64(rand.Intn(491) + 10)
}

// randomDelay возвращает случайную задержку от 2 до 6 секунд.
func randomDelay() time.Duration {
	return time.Duration(rand.Intn(5)+2) * time.Second
}

// isInvalid возвращает true примерно в 10% случаев.
func isInvalid() bool {
	return rand.Intn(10) == 0
}
