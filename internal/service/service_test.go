// Здесь представлены тесты для сервиса с бизнес-логикой.
package service

import (
	"gopherledger/internal/auth"
	"gopherledger/internal/domain"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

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
			store := newFakeStore()
			tc.prepare(store)

			providers := make(map[string]auth.OAuthProvider)

			svc := New(store, stubTokenGenerator{}, providers, stubOrderProducer{})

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
			store := newFakeStore()
			tc.prepare(store)
			providers := make(map[string]auth.OAuthProvider)

			svc := New(store, stubTokenGenerator{}, providers, stubOrderProducer{})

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
			store := newFakeStore()
			tc.prepare(store)
			providers := make(map[string]auth.OAuthProvider)

			svc := New(store, stubTokenGenerator{}, providers, stubOrderProducer{})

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
			store := newFakeStore()
			tc.prepare(store)
			providers := make(map[string]auth.OAuthProvider)

			svc := New(store, stubTokenGenerator{}, providers, stubOrderProducer{})

			err := svc.Withdraw(tc.userID, tc.number, tc.sum)

			assert.ErrorIs(t, err, tc.expected)
		})
	}
}

func TestService_GetUserOrders(t *testing.T) {
	testCases := []struct {
		name         string
		userID       int64
		prepare      func(f *fakeStore)
		expectedErr  error
		expectedBody []domain.Order
	}{
		{
			name:   "Successful orders retrieve",
			userID: 1,
			prepare: func(f *fakeStore) {
				f.orders["79927398713"] = &domain.Order{
					UserID:     1,
					UploadedAt: time.Date(2026, time.May, 5, 16, 46, 0, 0, time.UTC),
				}
			},
			expectedErr: nil,
			expectedBody: []domain.Order{
				domain.Order{
					UserID:     1,
					UploadedAt: time.Date(2026, time.May, 5, 16, 46, 0, 0, time.UTC),
				},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			store := newFakeStore()
			tc.prepare(store)
			providers := make(map[string]auth.OAuthProvider)

			svc := New(store, stubTokenGenerator{}, providers, stubOrderProducer{})

			orders, err := svc.GetUserOrders(tc.userID)

			assert.ErrorIs(t, err, tc.expectedErr)
			assert.Equal(t, orders, tc.expectedBody)
		})
	}
}

func TestService_GetBalance(t *testing.T) {
	testCases := []struct {
		name         string
		userID       int64
		prepare      func(f *fakeStore)
		expectedErr  error
		expectedBody domain.Balance
	}{
		{
			name:   "Successful balance retrieve",
			userID: 1,
			prepare: func(f *fakeStore) {
				f.balances[1] = &domain.Balance{
					Current: 100.0,
				}
			},
			expectedErr: nil,
			expectedBody: domain.Balance{
				Current: 100.0,
			},
		},
		{
			name:         "User not found",
			userID:       1,
			prepare:      func(f *fakeStore) {},
			expectedErr:  domain.ErrUserNotFound,
			expectedBody: domain.Balance{},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			store := newFakeStore()
			tc.prepare(store)
			providers := make(map[string]auth.OAuthProvider)

			svc := New(store, stubTokenGenerator{}, providers, stubOrderProducer{})

			balance, err := svc.GetBalance(tc.userID)

			assert.ErrorIs(t, err, tc.expectedErr)
			assert.Equal(t, balance, tc.expectedBody)
		})
	}
}

func TestService_GetWithdrawals(t *testing.T) {
	testCases := []struct {
		name         string
		userID       int64
		prepare      func(f *fakeStore)
		expectedErr  error
		expectedBody []domain.Withdrawal
	}{
		{
			name:   "Successful withdrawals retrieve",
			userID: 1,
			prepare: func(f *fakeStore) {
				f.withdrawals[1] = []*domain.Withdrawal{
					&domain.Withdrawal{
						ProcessedAt: time.Date(2026, time.May, 5, 16, 46, 0, 0, time.UTC),
					},
				}
			},
			expectedErr: nil,
			expectedBody: []domain.Withdrawal{
				domain.Withdrawal{
					ProcessedAt: time.Date(2026, time.May, 5, 16, 46, 0, 0, time.UTC),
				},
			},
		},
		{
			name:         "User not found",
			userID:       1,
			prepare:      func(f *fakeStore) {},
			expectedErr:  domain.ErrUserNotFound,
			expectedBody: nil,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			store := newFakeStore()
			tc.prepare(store)
			providers := make(map[string]auth.OAuthProvider)

			svc := New(store, stubTokenGenerator{}, providers, stubOrderProducer{})

			withdrawals, err := svc.GetWithdrawals(tc.userID)

			assert.ErrorIs(t, err, tc.expectedErr)
			assert.Equal(t, withdrawals, tc.expectedBody)
		})
	}
}

func TestService_GetServiceStats(t *testing.T) {
	testCases := []struct {
		name         string
		prepare      func(f *fakeStore)
		expectedErr  error
		expectedBody domain.Stats
	}{
		{
			name: "Successful stats retrieve",
			prepare: func(f *fakeStore) {
				f.users[1] = &domain.User{}
			},
			expectedErr:  nil,
			expectedBody: domain.Stats{TotalUsers: 1, OrdersByStatus: make(map[string]int64)},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			store := newFakeStore()
			tc.prepare(store)
			providers := make(map[string]auth.OAuthProvider)

			svc := New(store, stubTokenGenerator{}, providers, stubOrderProducer{})

			stats, err := svc.GetServiceStats()

			assert.ErrorIs(t, err, tc.expectedErr)
			assert.Equal(t, stats, tc.expectedBody)
		})
	}
}
