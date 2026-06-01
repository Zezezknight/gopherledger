// Пакет handler содержит HTTP-обработчики.
//
// Взаимодействие с бизнес-логикой осуществляется через интерфейс.
// Определите этот интерфейс здесь, по месту использования.
// Реализуйте все обработчики самостоятельно.
package handler

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"gopherledger/internal/domain"
	"gopherledger/internal/dto"
	"gopherledger/internal/userctx"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	ErrCodeInvalidJSON        = "INVALID_JSON"
	ErrCodeInvalidData        = "INVALID_DATA"
	ErrCodeUserExists         = "USER_EXISTS"
	ErrCodeInternalError      = "INTERNAL_ERROR"
	ErrCodeInvalidCredentials = "INVALID_CREDENTIALS"
	ErrCodeReadError          = "READ_ERROR"
	ErrCodeInvalidOrder       = "INVALID_ORDER"
	ErrCodeOrderExists        = "ORDER_EXISTS"
	ErrCodeNEB                = "NOT_ENOUGH_BONUSES"
	ErrCodeTooLargeBody       = "TOO_LARGE_BODY"
	ErrCodeIsRequired         = "CODE_IS_REQUIRED"
	ErrUnknownProvider        = "UNKNOWN_PROVIDER"
	ErrSessionExpired         = "SESSION_EXPIRED"
)

const maxBodySize = 1024

type Provider interface {
	RegisterUser(login, password string) (string, error)
	LoginUser(login, password string) (string, error)
	LoginUserWithOAuth(provider, code string) (string, error)
	GetOAuthAuthURL(providerName string, state string) (string, error)

	CreateOrder(userID int64, number string) (*domain.Order, error)
	GetUserOrders(userID int64) ([]domain.Order, error)

	GetBalance(userID int64) (domain.Balance, error)
	Withdraw(userID int64, orderNumber string, sum float64) error
	GetWithdrawals(userID int64) ([]domain.Withdrawal, error)

	GetServiceStats() (domain.Stats, error)
}

// Handler хранит зависимость от бизнес-логики.
// Замените interface{} на свой интерфейс.
type Handler struct {
	svc Provider
}

// New создаёт Handler.
func New(svc Provider) *Handler {
	return &Handler{svc: svc}
}

// ---------------------------------------------------------------------------
// Вспомогательные функции для ответов - предоставлены
// ---------------------------------------------------------------------------

// writeError записывает JSON-ответ с ошибкой.
// Клиент видит только userMsg. Внутренние детали пишутся только в лог.
// Прочитайте ТЗ и создайте структуру тела ответа самостоятельно.
func writeError(w http.ResponseWriter, status int, code, userMsg string, internalErr error) {
	if internalErr != nil {
		log.Printf("ошибка code=%s status=%d: %v", code, status, internalErr)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	enc := json.NewEncoder(w)
	v := struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}{
		Code:    code,
		Message: userMsg,
	}
	err := enc.Encode(v)
	if err != nil {
		log.Printf("ошибка сериализации JSON: %v", err)
	}
}

// writeJSON записывает успешный JSON-ответ.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("writeJSON: %v", err)
	}
}

// generateState генерирует криптографически безопасную случайную строку заданной длины байт.
func generateState(length int) (string, error) {
	b := make([]byte, length)
	// Read заполняет слайс b случайными байтами из системного генератора энтропии
	_, err := rand.Read(b)
	if err != nil {
		return "", fmt.Errorf("ошибка генерации случайной строки: %w", err)
	}

	// Переводим байты в читаемую строку (шестнадцатеричный формат)
	return hex.EncodeToString(b), nil
}

// ---------------------------------------------------------------------------
// Обработчики - реализуйте самостоятельно
// ---------------------------------------------------------------------------
type userReq struct {
	Login    string `json:"login"`
	Password string `json:"password"`
}
type withdrawReq struct {
	Order string  `json:"order"`
	Sum   float64 `json:"sum"`
}

// Register обрабатывает POST /api/user/register.
// При успехе: 200 OK, заголовок Authorization с токеном.
// При дублировании логина: 409 Conflict.
// При некорректных данных: 400 Bad Request.
func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()

	var req userReq
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, ErrCodeInvalidJSON, "некорректный формат запроса", err)
		return
	}
	if req.Login == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, ErrCodeInvalidData, "логин и пароль не могут быть пустыми", nil)
		return
	}

	token, err := h.svc.RegisterUser(req.Login, req.Password)
	if err != nil {
		if errors.Is(err, domain.ErrUserExists) {
			writeError(w, http.StatusConflict, ErrCodeUserExists, err.Error(), err)
			return
		}
		writeError(w, http.StatusInternalServerError, ErrCodeInternalError, "ошибка сервера", err)
		return
	}

	w.Header().Set("Authorization", token)
	w.WriteHeader(http.StatusOK)
}

// Login обрабатывает POST /api/user/login.
// При успехе: 200 OK, заголовок Authorization с токеном.
// При неверных данных: 401 Unauthorized.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()

	var req userReq
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, ErrCodeInvalidJSON, "некорректный формат запроса", err)
		return
	}
	if req.Login == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, ErrCodeInvalidData, "логин и пароль не могут быть пустыми", nil)
		return
	}

	token, err := h.svc.LoginUser(req.Login, req.Password)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) || errors.Is(err, domain.ErrInvalidPassword) {
			writeError(w, http.StatusUnauthorized, ErrCodeInvalidCredentials, "неверные данные", err)
			return
		}
		writeError(w, http.StatusInternalServerError, ErrCodeInternalError, "ошибка сервера", err)
		return
	}
	w.Header().Set("Authorization", token)
	w.WriteHeader(http.StatusOK)
}

// CreateOrder обрабатывает POST /api/user/orders.
// Тело запроса: номер заказа в виде обычного текста.
// 202 Accepted - новый заказ принят в обработку.
// 200 OK - заказ уже загружен этим пользователем.
// 409 Conflict - заказ принадлежит другому пользователю.
// 422 Unprocessable Entity - номер не прошёл проверку Луна.
func (h *Handler) CreateOrder(w http.ResponseWriter, r *http.Request) {
	userID, _ := userctx.UserIDFromContext(r.Context())

	defer r.Body.Close()

	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodySize+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, ErrCodeReadError, "не удалось прочитать номер заказа", err)
		return
	}
	if len(body) > maxBodySize {
		writeError(w, http.StatusRequestEntityTooLarge, ErrCodeTooLargeBody, "тело запроса слишком большое", nil)
		return
	}

	orderNum := string(body)
	orderNum = strings.TrimSpace(orderNum)

	if orderNum == "" {
		writeError(w, http.StatusBadRequest, ErrCodeInvalidOrder, "номер заказа не может быть пустым", nil)
		return
	}

	_, err = h.svc.CreateOrder(userID, orderNum)
	if err != nil {
		if errors.Is(err, domain.ErrOrderExists) {
			writeError(w, http.StatusConflict, ErrCodeOrderExists, err.Error(), err)
			return
		} else if errors.Is(err, domain.ErrOrderOwnedByUser) {
			w.WriteHeader(http.StatusOK)
			return
		} else if errors.Is(err, domain.ErrInvalidOrder) {
			writeError(w, http.StatusUnprocessableEntity, ErrCodeInvalidOrder, err.Error(), err)
			return
		}
		writeError(w, http.StatusInternalServerError, ErrCodeInternalError, "ошибка сервера", err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// GetOrders обрабатывает GET /api/user/orders.
// 200 OK с JSON-массивом заказов или 204 No Content если заказов нет.
func (h *Handler) GetOrders(w http.ResponseWriter, r *http.Request) {
	userID, _ := userctx.UserIDFromContext(r.Context())

	orders, _ := h.svc.GetUserOrders(userID)
	if len(orders) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	responseOrders := make([]dto.Order, len(orders))
	for i, o := range orders {
		responseOrders[i] = dto.Order{
			Number:     o.Number,
			Status:     o.Status,
			Accrual:    o.Accrual,
			UploadedAt: o.UploadedAt,
		}
	}

	writeJSON(w, http.StatusOK, responseOrders)
}

// GetBalance обрабатывает GET /api/user/balance.
func (h *Handler) GetBalance(w http.ResponseWriter, r *http.Request) {
	userID, _ := userctx.UserIDFromContext(r.Context())

	balance, err := h.svc.GetBalance(userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, ErrCodeInternalError, "ошибка сервера", err)
		return
	}

	responseBalance := dto.Balance{
		Current:   balance.Current,
		Withdrawn: balance.Withdrawn,
	}

	writeJSON(w, http.StatusOK, responseBalance)
}

// Withdraw обрабатывает POST /api/user/balance/withdraw.
// 200 OK при успехе.
// 402 Payment Required при нехватке баллов.
// 422 Unprocessable Entity при неверном номере заказа.
func (h *Handler) Withdraw(w http.ResponseWriter, r *http.Request) {
	userID, _ := userctx.UserIDFromContext(r.Context())

	defer r.Body.Close()

	var req withdrawReq
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, ErrCodeInvalidJSON, "некорректный формат запроса", err)
		return
	}
	if req.Order == "" || req.Sum <= 0 {
		writeError(w, http.StatusBadRequest, ErrCodeInvalidData, "неверный номер заказа или сумма", nil)
		return
	}

	err := h.svc.Withdraw(userID, req.Order, req.Sum)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidOrder) {
			writeError(w, http.StatusUnprocessableEntity, ErrCodeInvalidOrder, err.Error(), err)
			return
		} else if errors.Is(err, domain.ErrInsufficientFunds) {
			writeError(w, http.StatusPaymentRequired, ErrCodeNEB, err.Error(), err)
			return
		}
		writeError(w, http.StatusInternalServerError, ErrCodeInternalError, "ошибка сервера", err)
		return
	}
	w.WriteHeader(http.StatusOK)
}

// GetWithdrawals обрабатывает GET /api/user/withdrawals.
// 200 OK с массивом или 204 No Content если списаний нет.
func (h *Handler) GetWithdrawals(w http.ResponseWriter, r *http.Request) {
	userID, _ := userctx.UserIDFromContext(r.Context())

	withdrawals, err := h.svc.GetWithdrawals(userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, ErrCodeInternalError, "ошибка сервера", err)
		return
	}
	if len(withdrawals) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	responseWithdrawals := make([]dto.Withdrawal, len(withdrawals))
	for i, o := range withdrawals {
		responseWithdrawals[i] = dto.Withdrawal{
			OrderNumber: o.OrderNumber,
			Sum:         o.Sum,
			ProcessedAt: o.ProcessedAt,
		}
	}

	writeJSON(w, http.StatusOK, responseWithdrawals)
}

// ExportStats обрабатывает POST /api/stats/export.
// Собирает статистику системы и записывает её в текстовый файл stats.txt
// в корне проекта. Возвращает 200 OK при успехе.
//
// Файл должен содержать:
//   - общее число зарегистрированных пользователей
//   - общее число заказов и их распределение по статусам
//   - суммарное количество начисленных баллов
//   - суммарное количество списанных баллов
//   - время генерации отчёта
//
// Для работы с файлами используйте пакет os (неделя 8).
func (h *Handler) ExportStats(w http.ResponseWriter, r *http.Request) {
	stats, _ := h.svc.GetServiceStats()

	f, err := os.Create("./stats.txt")
	if err != nil {
		writeError(w, http.StatusInternalServerError, ErrCodeInternalError, "ошибка сервера", err)
		return
	}
	defer func() {
		if closeErr := f.Close(); closeErr != nil {
			log.Printf("не удалось закрыть файл: %v", closeErr)
		}
	}()

	b := bufio.NewWriter(f)
	fmt.Fprintf(b, "Отчет системы от: %v\n", time.Now().Format(time.RFC3339))
	fmt.Fprintf(b, "Пользователей: %d\n", stats.TotalUsers)
	fmt.Fprintf(b, "Суммарно начислено: %.2f\n", stats.TotalAccrual)
	fmt.Fprintf(b, "Суммарно списано: %.2f\n", stats.TotalWithdrawn)

	fmt.Fprintln(b, "Заказы по статусам:")

	statuses := []string{
		domain.OrderStatusNew,
		domain.OrderStatusProcessing,
		domain.OrderStatusInvalid,
		domain.OrderStatusProcessed,
	}

	for _, s := range statuses {
		fmt.Fprintf(b, "  - %s: %d\n", s, stats.OrdersByStatus[s])
	}

	if err := b.Flush(); err != nil {
		writeError(w, http.StatusInternalServerError, ErrCodeInternalError, "ошибка сервера", err)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (h *Handler) OAuthCallback(w http.ResponseWriter, r *http.Request) {
	// Достаем имя провайдера из URL
	provider := r.PathValue("provider")
	code := r.URL.Query().Get("code")
	stateFromURL := r.URL.Query().Get("state")

	if code == "" {
		writeError(w, http.StatusBadRequest, ErrCodeIsRequired, "требуется код", nil)
		return
	}

	// Достаем оригинальный state из куки
	stateCookie, err := r.Cookie("oauth_state")
	if err != nil {
		writeError(w, http.StatusBadRequest, ErrSessionExpired, "сессия авторизации истекла или отсутствует", err)
		return
	}

	// Сразу затираем куку в браузере, чтобы сделать её одноразовой
	http.SetCookie(w, &http.Cookie{
		Name:     "oauth_state",
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
	})

	// Сверяем пришедший state с тем, что мы сохраняли
	if stateFromURL == "" || stateFromURL != stateCookie.Value {
		writeError(w, http.StatusBadRequest, ErrSessionExpired, "невалидное состояние", nil)
		return
	}

	// Передаем в сервис
	token, err := h.svc.LoginUserWithOAuth(provider, code)
	if err != nil {
		writeError(w, http.StatusInternalServerError, ErrCodeInternalError, "ошибка сервера", err)
		return
	}

	w.Header().Set("Authorization", token)
	w.WriteHeader(http.StatusOK)
}

func (h *Handler) OAuthLogin(w http.ResponseWriter, r *http.Request) {
	providerName := r.PathValue("provider")

	// Генерируем строку состояния
	state, err := generateState(16)
	if err != nil {
		writeError(w, http.StatusInternalServerError, ErrCodeInternalError, "ошибка сервера", err)
		return
	}

	// Записываем его в куку пользователю
	http.SetCookie(w, &http.Cookie{
		Name:     "oauth_state",
		Value:    state,
		HttpOnly: true,
		Secure:   r.TLS != nil,
		Path:     "/",
		MaxAge:   300,
		SameSite: http.SameSiteLaxMode,
	})

	// Просим сервис дать нам ссылку для этого провайдера
	url, err := h.svc.GetOAuthAuthURL(providerName, state)
	if err != nil {
		writeError(w, http.StatusBadRequest, ErrUnknownProvider, "неизвестный провайдер", err)
		return
	}

	// Делаем автоматический редирект пользователя
	http.Redirect(w, r, url, http.StatusTemporaryRedirect)
}
