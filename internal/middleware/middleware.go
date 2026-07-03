// Пакет middleware содержит HTTP-middleware.
package middleware

import (
	"encoding/json"
	"errors"
	"fmt"
	"gopherledger/internal/auth"
	"gopherledger/internal/userctx"
	"log"
	"net/http"
	"strings"
	"time"
)

// TokenValidator представляет поведение любого объекта для валидации токена.
type TokenValidator interface {
	ValidateToken(tokenString string) (int64, error)
}

// Auth проверяет токен из заголовка Authorization и помещает ID пользователя в контекст.
// Запросы без валидного токена получают ответ 401 Unauthorized.
func Auth(tv TokenValidator) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := r.Header.Get("Authorization")

			userID, err := tv.ValidateToken(token)

			if errors.Is(err, auth.ErrInvalidToken) {
				log.Printf("ошибка code=%s status=%d", "UNAUTHORIZED", http.StatusUnauthorized)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)

				json.NewEncoder(w).Encode(struct {
					Code    string `json:"code"`
					Message string `json:"message"`
				}{
					Code:    "UNAUTHORIZED",
					Message: "в доступе отказано",
				})
				return
			}

			ctx := userctx.WithUserID(r.Context(), userID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// statusRecorder оборачивает http.ResponseWriter для перехвата статус-кода.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

// WriteHeader перехватывает статус-код и вызывает WriteHeader у http.ResponseWriter
func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// Logging логирует метод, путь, статус ответа и время выполнения каждого запроса.
func Logging(logLevel string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			recorder := &statusRecorder{
				ResponseWriter: w,
				status:         http.StatusOK,
			}

			next.ServeHTTP(recorder, r)

			var sb strings.Builder
			sb.Grow(512)

			fmt.Fprintf(&sb, "method=%s path=%s status=%d duration=%s", r.Method, r.URL.Path, recorder.status, time.Since(start))

			if logLevel == "debug" {
				fmt.Fprintf(&sb, "\n  DEBUG Address: %s", r.RemoteAddr)
				for name, value := range r.Header {
					fmt.Fprintf(&sb, "\n  DEBUG Header: %s=%s", name, strings.Join(value, ", "))
				}
			}
			log.Print(sb.String())
		})
	}
}

// Recover перехватывает панику внутри handler, логирует её и возвращает
// клиенту ответ 500 Internal Server Error вместо того, чтобы уронить сервер.
func Recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if err := recover(); err != nil {
				log.Printf("PANIC RECOVERED: %v", err)
				w.WriteHeader(http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}
