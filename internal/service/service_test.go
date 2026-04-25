package service

import (
	"gopherledger/internal/domain"
	"testing"

	"github.com/stretchr/testify/assert"
)

// Напишите тесты для бизнес-логики.
//
// Для тестирования без реального хранилища реализуйте fakeStore -
// структуру, которая реализует интерфейс, определённый вами в пакете service.
// (domain.Repository в проекте отсутствует - интерфейс определяете вы сами)
//
// Покройте тестами минимум:
//   - RegisterUser: успех, повторная регистрация
//   - LoginUser: успех, неверный пароль, несуществующий пользователь
//   - CreateOrder: успех, неверный номер Луна, повторная загрузка тем же пользователем, другим пользователем
//   - Withdraw: успех, нехватка баллов, неверный номер Луна

func TestService_RegisterUser(t *testing.T) {
	testCases := []struct {
		name     string
		login    string
		password string
		prepare  func(f *fakeStore)
		expected error
	}{
		{
			name:     "Successful registration",
			login:    "new_user",
			password: "password",
			prepare:  func(f *fakeStore) {},
			expected: nil,
		},
		{
			name:     "User already exists",
			login:    "exists",
			password: "password",
			prepare: func(f *fakeStore) {
				f.CreateUser("exists", "hash")
			},
			expected: domain.ErrUserExists,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			store := NewFakeStore()
			tc.prepare(store)
			svc := New(store)

			_, err := svc.RegisterUser(tc.login, tc.password)

			assert.ErrorIs(t, err, tc.expected)

			if tc.expected == nil {
				user, err := store.GetUserByLogin(tc.login)

				assert.NoError(t, err)
				assert.Equal(t, tc.login, user.Login)
				assert.NotEqual(t, tc.password, user.PasswordHash)
			}
		})
	}
}

func TestService_LoginUser(t *testing.T) {
	testCases := []struct {
		name     string
		login    string
		password string
		prepare  func(f *fakeStore)
		expected error
	}{
		{
			name:     "Successful login",
			login:    "alice",
			password: "correct_password",
			prepare: func(f *fakeStore) {
				f.CreateUser("alice", hashPassword("correct_password"))
			},
			expected: nil,
		},
		{
			name:     "Invalid password",
			login:    "alice",
			password: "wrong_password",
			prepare: func(f *fakeStore) {
				f.CreateUser("alice", hashPassword("correct_password"))
			},
			expected: domain.ErrInvalidPassword,
		},
		{
			name:     "User not found",
			login:    "bob",
			password: "any_password",
			prepare:  func(f *fakeStore) {},
			expected: domain.ErrUserNotFound,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			store := NewFakeStore()
			tc.prepare(store)
			svc := New(store)

			_, err := svc.LoginUser(tc.login, tc.password)

			assert.ErrorIs(t, err, tc.expected)
		})
	}
}

func TestService_CreateOrder(t *testing.T) {
	testCases := []struct {
		name     string
		number   string
		userID   int64
		prepare  func(f *fakeStore)
		expected error
	}{
		{
			name:     "Successful creation",
			number:   "79927398713",
			userID:   1,
			prepare:  func(f *fakeStore) {},
			expected: nil,
		},
		{
			name:     "Invalid Luhn",
			number:   "79927398712",
			userID:   1,
			prepare:  func(f *fakeStore) {},
			expected: domain.ErrInvalidOrder,
		},
		{
			name:   "Owned by user",
			number: "79927398713",
			userID: 1,
			prepare: func(f *fakeStore) {
				f.CreateOrder(1, "79927398713")
			},
			expected: domain.ErrOrderOwnedByUser,
		},
		{
			name:   "Owned by another user",
			number: "79927398713",
			userID: 1,
			prepare: func(f *fakeStore) {
				f.CreateOrder(2, "79927398713")
			},
			expected: domain.ErrOrderExists,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			store := NewFakeStore()
			tc.prepare(store)
			svc := New(store)

			_, err := svc.CreateOrder(tc.userID, tc.number)

			assert.ErrorIs(t, err, tc.expected)
		})
	}
}

func TestService_Withdraw(t *testing.T) {
	testCases := []struct {
		name     string
		userID   int64
		number   string
		sum      float64
		prepare  func(f *fakeStore)
		expected error
	}{
		{
			name:   "Successful withdrawal",
			userID: 1,
			number: "79927398713",
			sum:    100.0,
			prepare: func(f *fakeStore) {
				f.balances[1] = &domain.Balance{Current: 500}
			},
			expected: nil,
		},
		{
			name:   "Not enough bonuses",
			userID: 1,
			number: "79927398713",
			sum:    100.0,
			prepare: func(f *fakeStore) {
				f.balances[1] = &domain.Balance{Current: 50}
			},
			expected: domain.ErrInsufficientFunds,
		},
		{
			name:     "Invalid luhn",
			userID:   1,
			number:   "79927398712",
			sum:      100.0,
			prepare:  func(f *fakeStore) {},
			expected: domain.ErrInvalidOrder,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			store := NewFakeStore()
			tc.prepare(store)
			svc := New(store)

			err := svc.Withdraw(tc.userID, tc.number, tc.sum)

			assert.ErrorIs(t, err, tc.expected)
		})
	}
}
