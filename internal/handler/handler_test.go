package handler

import (
	"fmt"
	"gopherledger/internal/ctxutil"
	"gopherledger/internal/domain"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// Напишите тесты для HTTP-обработчиков.
//
// Используйте пакет net/http/httptest:
// https://pkg.go.dev/net/http/httptest
//
// Для тестирования без реального сервиса реализуйте fakeService,
// который реализует локальный интерфейс service.
//
// Покройте тестами минимум:
//   - Register: успех, дублирование логина, пустые поля
//   - Login: успех, неверные данные
//   - CreateOrder: успех, неверный номер Луна, конфликты
//   - GetOrders: с заказами, без заказов
//   - GetBalance: успех
//   - Withdraw: успех, нехватка баллов
//   - GetWithdrawals: с записями, без записей
//   - ExportStats: успех, проверьте что файл создан на диске

func TestMain(m *testing.M) {
	log.SetOutput(io.Discard)
	os.Exit(m.Run())
}

func TestHandler_Register(t *testing.T) {
	tests := []struct {
		name           string
		requestBody    string
		setupMock      func(f *fakeService)
		expectedStatus int
	}{
		{
			name:        "Successful registration",
			requestBody: `{"login": "test", "password": "password"}`,
			setupMock: func(f *fakeService) {
				f.RegisterUserFunc = func(login, password string) (string, error) {
					return "token123", nil
				}
			},
			expectedStatus: http.StatusOK,
		},
		{
			name:        "User already exists",
			requestBody: `{"login": "exists", "password": "password"}`,
			setupMock: func(f *fakeService) {
				f.RegisterUserFunc = func(login, password string) (string, error) {
					return "", domain.ErrUserExists
				}
			},
			expectedStatus: http.StatusConflict,
		},
		{
			name:        "Empty fields",
			requestBody: `{"login": "", "password": ""}`,
			setupMock: func(f *fakeService) {
				f.RegisterUserFunc = func(login, password string) (string, error) {
					t.Error("Сервис не может быть вызван с пустыми полями")
					return "", nil
				}
			},
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:        "Incorrect format",
			requestBody: `{"login": "21312" password: pass}`,
			setupMock: func(f *fakeService) {
				f.RegisterUserFunc = func(login, password string) (string, error) {
					t.Error("Сервис не может быть вызван с некорректными полями")
					return "", nil
				}
			},
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:        "Internal error",
			requestBody: `{"login": "test", "password": "password"}`,
			setupMock: func(f *fakeService) {
				f.RegisterUserFunc = func(login, password string) (string, error) {
					return "", fmt.Errorf("ошибка сервера")
				}
			},
			expectedStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeService{}
			if tt.setupMock != nil {
				tt.setupMock(f)
			}

			h := New(f)

			req := httptest.NewRequest(http.MethodPost, "/api/user/register", strings.NewReader(tt.requestBody))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()

			h.Register(w, req)
			assert.Equal(t, w.Code, tt.expectedStatus)
			if tt.expectedStatus == http.StatusOK {
				assert.NotEmpty(t, w.Header().Get("Authorization"))
			}
		})
	}
}

func TestHandler_Login(t *testing.T) {
	tests := []struct {
		name           string
		requestBody    string
		setupMock      func(f *fakeService)
		expectedStatus int
	}{
		{
			name:        "Successful login",
			requestBody: `{"login": "test", "password": "password"}`,
			setupMock: func(f *fakeService) {
				f.LoginUserFunc = func(login, password string) (string, error) {
					return "token123", nil
				}
			},
			expectedStatus: http.StatusOK,
		},
		{
			name:        "User doesn't exist",
			requestBody: `{"login": "invalid", "password": "password"}`,
			setupMock: func(f *fakeService) {
				f.LoginUserFunc = func(login, password string) (string, error) {
					return "", domain.ErrUserNotFound
				}
			},
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name:        "Invalid password",
			requestBody: `{"login": "test", "password": "invalid"}`,
			setupMock: func(f *fakeService) {
				f.LoginUserFunc = func(login, password string) (string, error) {
					return "", domain.ErrInvalidPassword
				}
			},
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name:        "Empty fields",
			requestBody: `{"login": "", "password": ""}`,
			setupMock: func(f *fakeService) {
				f.LoginUserFunc = func(login, password string) (string, error) {
					t.Error("Сервис не может быть вызван с пустыми полями")
					return "", nil
				}
			},
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:        "Incorrect format",
			requestBody: `{"login": "21312" password: pass}`,
			setupMock: func(f *fakeService) {
				f.LoginUserFunc = func(login, password string) (string, error) {
					t.Error("Сервис не может быть вызван с некорректными полями")
					return "", nil
				}
			},
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:        "Internal error",
			requestBody: `{"login": "test", "password": "password"}`,
			setupMock: func(f *fakeService) {
				f.LoginUserFunc = func(login, password string) (string, error) {
					return "", fmt.Errorf("ошибка сервера")
				}
			},
			expectedStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeService{}
			if tt.setupMock != nil {
				tt.setupMock(f)
			}

			h := New(f)

			req := httptest.NewRequest(http.MethodPost, "/api/user/login", strings.NewReader(tt.requestBody))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()

			h.Login(w, req)
			assert.Equal(t, w.Code, tt.expectedStatus)
			if tt.expectedStatus == http.StatusOK {
				assert.NotEmpty(t, w.Header().Get("Authorization"))
			}
		})
	}
}

func TestHandler_CreateOrder(t *testing.T) {
	tests := []struct {
		name           string
		requestBody    string
		setupMock      func(f *fakeService)
		expectedStatus int
	}{
		{
			name:        "Successful order creation",
			requestBody: "79927398713",
			setupMock: func(f *fakeService) {
				f.CreateOrderFunc = func(userID int64, number string) (*domain.Order, error) {
					assert.Equal(t, int64(123), userID)
					return &domain.Order{}, nil
				}
			},
			expectedStatus: http.StatusAccepted,
		},
		{
			name:        "Invalid number luhn",
			requestBody: "79927398712",
			setupMock: func(f *fakeService) {
				f.CreateOrderFunc = func(userID int64, number string) (*domain.Order, error) {
					assert.Equal(t, int64(123), userID)
					return nil, domain.ErrInvalidOrder
				}
			},
			expectedStatus: http.StatusUnprocessableEntity,
		},
		{
			name:        "Order exists",
			requestBody: "79927398713",
			setupMock: func(f *fakeService) {
				f.CreateOrderFunc = func(userID int64, number string) (*domain.Order, error) {
					assert.Equal(t, int64(123), userID)
					return nil, domain.ErrOrderExists
				}
			},
			expectedStatus: http.StatusConflict,
		},
		{
			name:        "Order owned by user",
			requestBody: "79927398713",
			setupMock: func(f *fakeService) {
				f.CreateOrderFunc = func(userID int64, number string) (*domain.Order, error) {
					assert.Equal(t, int64(123), userID)
					return nil, domain.ErrOrderOwnedByUser
				}
			},
			expectedStatus: http.StatusOK,
		},
		{
			name:        "Empty field",
			requestBody: "",
			setupMock: func(f *fakeService) {
				f.CreateOrderFunc = func(userID int64, number string) (*domain.Order, error) {
					t.Error("Сервис не может быть вызван с пустыми полями")
					return nil, nil
				}
			},
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:        "Internal error",
			requestBody: "79927398713",
			setupMock: func(f *fakeService) {
				f.CreateOrderFunc = func(userID int64, number string) (*domain.Order, error) {
					return nil, fmt.Errorf("ошибка сервера")
				}
			},
			expectedStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeService{}
			if tt.setupMock != nil {
				tt.setupMock(f)
			}

			h := New(f)

			req := httptest.NewRequest(http.MethodPost, "/api/user/orders", strings.NewReader(tt.requestBody))
			req.Header.Set("Content-Type", "text/plain")

			ctx := ctxutil.WithUserID(req.Context(), int64(123))
			req = req.WithContext(ctx)

			w := httptest.NewRecorder()

			h.CreateOrder(w, req)
			assert.Equal(t, w.Code, tt.expectedStatus)
		})
	}
}

func TestHandler_GetOrders(t *testing.T) {
	fixedTime := time.Date(2024, time.March, 10, 15, 0, 0, 0, time.UTC)
	fixedTimeStr := "2024-03-10T15:00:00Z"

	tests := []struct {
		name           string
		setupMock      func(f *fakeService)
		expectedStatus int
		expectedBody   string
	}{
		{
			name: "Success with orders",
			setupMock: func(f *fakeService) {
				f.GetUserOrdersFunc = func(userID int64) ([]domain.Order, error) {
					return []domain.Order{
						{
							Number:     "12345",
							Status:     "PROCESSED",
							Accrual:    500.5,
							UploadedAt: fixedTime,
						},
					}, nil
				}
			},
			expectedStatus: http.StatusOK,
			expectedBody: `[
                {
                    "number": "12345",
                    "status": "PROCESSED",
                    "accrual": 500.5,
                    "uploaded_at": "` + fixedTimeStr + `"
                }
            ]`,
		},
		{
			name: "No orders",
			setupMock: func(f *fakeService) {
				f.GetUserOrdersFunc = func(userID int64) ([]domain.Order, error) {
					return []domain.Order{}, nil
				}
			},
			expectedStatus: http.StatusNoContent,
			expectedBody:   "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeService{}
			tt.setupMock(f)
			h := New(f)

			req := httptest.NewRequest(http.MethodGet, "/api/user/orders", nil)
			ctx := ctxutil.WithUserID(req.Context(), int64(123))
			req = req.WithContext(ctx)

			w := httptest.NewRecorder()
			h.GetOrders(w, req)

			assert.Equal(t, tt.expectedStatus, w.Code)

			if tt.expectedStatus == http.StatusOK {
				assert.JSONEq(t, tt.expectedBody, w.Body.String())
			}
		})
	}
}

func TestHandler_GetBalance(t *testing.T) {
	tests := []struct {
		name           string
		setupMock      func(f *fakeService)
		expectedStatus int
		expectedBody   string
	}{
		{
			name: "Successful balance",
			setupMock: func(f *fakeService) {
				f.GetBalanceFunc = func(userID int64) (domain.Balance, error) {
					assert.Equal(t, userID, int64(123))
					return domain.Balance{
						Current:   67.0,
						Withdrawn: 52.0,
					}, nil
				}
			},
			expectedStatus: http.StatusOK,
			expectedBody:   `{"current": 67.0, "withdrawn": 52.0}`,
		},
		{
			name: "Internal error",
			setupMock: func(f *fakeService) {
				f.GetBalanceFunc = func(userID int64) (domain.Balance, error) {
					assert.Equal(t, userID, int64(123))
					return domain.Balance{
						Current:   67.0,
						Withdrawn: 52.0,
					}, fmt.Errorf("ошибка сервера")
				}
			},
			expectedStatus: http.StatusInternalServerError,
			expectedBody:   ``,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeService{}
			tt.setupMock(f)
			h := New(f)

			req := httptest.NewRequest(http.MethodGet, "/api/user/balance", nil)
			ctx := ctxutil.WithUserID(req.Context(), int64(123))
			req = req.WithContext(ctx)

			w := httptest.NewRecorder()
			h.GetBalance(w, req)

			assert.Equal(t, tt.expectedStatus, w.Code)

			if tt.expectedStatus == http.StatusOK {
				assert.JSONEq(t, tt.expectedBody, w.Body.String())
			}
		})
	}
}

func TestHandler_Withdraw(t *testing.T) {
	tests := []struct {
		name           string
		requestBody    string
		setupMock      func(f *fakeService)
		expectedStatus int
	}{
		{
			name:        "Successful withdrawal",
			requestBody: `{"order": "79927398713", "sum": 100.0}`,
			setupMock: func(f *fakeService) {
				f.WithdrawFunc = func(userID int64, orderNumber string, sum float64) error {
					assert.Equal(t, userID, int64(123))
					return nil
				}
			},
			expectedStatus: http.StatusOK,
		},
		{
			name:        "Invalid number luhn",
			requestBody: `{"order": "79927398712", "sum": 100.0}`,
			setupMock: func(f *fakeService) {
				f.WithdrawFunc = func(userID int64, orderNumber string, sum float64) error {
					assert.Equal(t, userID, int64(123))
					return domain.ErrInvalidOrder
				}
			},
			expectedStatus: http.StatusUnprocessableEntity,
		},
		{
			name:        "Not enough bonuses",
			requestBody: `{"order": "79927398713", "sum": 100.0}`,
			setupMock: func(f *fakeService) {
				f.WithdrawFunc = func(userID int64, orderNumber string, sum float64) error {
					assert.Equal(t, userID, int64(123))
					return domain.ErrInsufficientFunds
				}
			},
			expectedStatus: http.StatusPaymentRequired,
		},
		{
			name:        "Negative sum",
			requestBody: `{"order": "79927398713", "sum": -50.0}`,
			setupMock: func(f *fakeService) {
				f.WithdrawFunc = func(userID int64, order string, sum float64) error {
					t.Error("Сервис не может быть вызван с отрицательной суммой")
					return nil
				}
			},
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:        "Incorrect format",
			requestBody: `{"order": "79927398713" "sum": -50.0}`,
			setupMock: func(f *fakeService) {
				f.WithdrawFunc = func(userID int64, order string, sum float64) error {
					t.Error("Сервис не может быть вызван при некорректных данных")
					return nil
				}
			},
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:        "Incorrect format",
			requestBody: `{"order": "79927398713", "sum": 50.0}`,
			setupMock: func(f *fakeService) {
				f.WithdrawFunc = func(userID int64, order string, sum float64) error {
					return fmt.Errorf("ошибка сервера")
				}
			},
			expectedStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeService{}
			tt.setupMock(f)
			h := New(f)

			req := httptest.NewRequest(http.MethodPost, "/api/user/balance/withdraw", strings.NewReader(tt.requestBody))
			ctx := ctxutil.WithUserID(req.Context(), int64(123))
			req = req.WithContext(ctx)

			w := httptest.NewRecorder()
			h.Withdraw(w, req)

			assert.Equal(t, tt.expectedStatus, w.Code)
		})
	}
}

func TestHandler_GetWithdrawals(t *testing.T) {
	fixedTime := time.Date(2024, time.March, 10, 15, 0, 0, 0, time.UTC)
	fixedTimeStr := "2024-03-10T15:00:00Z"

	tests := []struct {
		name           string
		setupMock      func(f *fakeService)
		expectedStatus int
		expectedBody   string
	}{
		{
			name: "Success with withdrawals",
			setupMock: func(f *fakeService) {
				f.GetWithdrawalsFunc = func(userID int64) ([]domain.Withdrawal, error) {
					assert.Equal(t, userID, int64(123))
					return []domain.Withdrawal{
						{
							OrderNumber: "79927398713",
							Sum:         100.0,
							ProcessedAt: fixedTime,
						},
					}, nil
				}
			},
			expectedStatus: http.StatusOK,
			expectedBody: `[
                {
                    "order": "79927398713",
					"sum": 100.0,
                    "processed_at": "` + fixedTimeStr + `"
                }
            ]`,
		},
		{
			name: "No withdrawals",
			setupMock: func(f *fakeService) {
				f.GetWithdrawalsFunc = func(userID int64) ([]domain.Withdrawal, error) {
					assert.Equal(t, userID, int64(123))
					return []domain.Withdrawal{}, nil
				}
			},
			expectedStatus: http.StatusNoContent,
			expectedBody:   "",
		},
		{
			name: "Internal error",
			setupMock: func(f *fakeService) {
				f.GetWithdrawalsFunc = func(userID int64) ([]domain.Withdrawal, error) {
					assert.Equal(t, userID, int64(123))
					return []domain.Withdrawal{}, fmt.Errorf("ошибка сервера")
				}
			},
			expectedStatus: http.StatusInternalServerError,
			expectedBody:   "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeService{}
			tt.setupMock(f)
			h := New(f)

			req := httptest.NewRequest(http.MethodGet, "/api/user/withdrawals", nil)
			ctx := ctxutil.WithUserID(req.Context(), int64(123))
			req = req.WithContext(ctx)

			w := httptest.NewRecorder()
			h.GetWithdrawals(w, req)

			assert.Equal(t, tt.expectedStatus, w.Code)

			if tt.expectedStatus == http.StatusOK {
				assert.JSONEq(t, tt.expectedBody, w.Body.String())
			}
		})
	}
}

func TestHandler_ExportStats(t *testing.T) {
	fileName := "stats.txt"

	tests := []struct {
		name           string
		setupMock      func(f *fakeService)
		expectedStatus int
	}{
		{
			name: "Success export",
			setupMock: func(f *fakeService) {
				f.GetServiceStatsFunc = func() (domain.Stats, error) {
					return domain.Stats{
						TotalUsers:     10,
						OrdersByStatus: make(map[string]int64),
						TotalAccrual:   512.5,
						TotalWithdrawn: 256.5,
					}, nil
				}
			},
			expectedStatus: http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeService{}
			if tt.setupMock != nil {
				tt.setupMock(f)
			}
			h := New(f)

			_ = os.Remove(fileName)

			req := httptest.NewRequest(http.MethodGet, "/api/stats/export", nil)
			w := httptest.NewRecorder()

			h.ExportStats(w, req)

			assert.Equal(t, tt.expectedStatus, w.Code)

			if tt.expectedStatus == http.StatusOK {
				_, err := os.Stat(fileName)
				assert.NoError(t, err, "Файл должен существовать")

				content, err := os.ReadFile(fileName)
				assert.NoError(t, err)
				assert.NotEmpty(t, content)

				_ = os.Remove(fileName)
			}
		})
	}
}
