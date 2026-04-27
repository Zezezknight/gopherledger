// Пакет router собирает маршруты и middleware в единый HTTP-обработчик.
// Реализуйте этот пакет самостоятельно.
package router

import (
	"gopherledger/internal/middleware"
	"net/http"

	"gopherledger/internal/handler"
)

// New создаёт и возвращает HTTP-обработчик со всеми маршрутами.
//
// Публичные маршруты (без авторизации):
//
//	POST /api/user/register
//	POST /api/user/login
//
// Защищённые маршруты (требуют токен):
//
//	POST /api/user/orders
//	GET  /api/user/orders
//	GET  /api/user/balance
//	POST /api/user/balance/withdraw
//	GET  /api/user/withdrawals
//	POST /api/stats/export
func New(h *handler.Handler, logLevel string) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("POST /api/user/register", h.Register)
	mux.HandleFunc("POST /api/user/login", h.Login)

	protectedMux := http.NewServeMux()

	protectedMux.HandleFunc("POST /api/user/orders", h.CreateOrder)
	protectedMux.HandleFunc("GET /api/user/orders", h.GetOrders)
	protectedMux.HandleFunc("GET /api/user/balance", h.GetBalance)
	protectedMux.HandleFunc("POST /api/user/balance/withdraw", h.Withdraw)
	protectedMux.HandleFunc("GET /api/user/withdrawals", h.GetWithdrawals)
	protectedMux.HandleFunc("POST /api/stats/export", h.ExportStats)

	mux.Handle("/api/user/orders", middleware.Auth(protectedMux))
	mux.Handle("/api/stats/export", middleware.Auth(protectedMux))
	mux.Handle("/api/user/balance", middleware.Auth(protectedMux))
	mux.Handle("/api/user/balance/withdraw", middleware.Auth(protectedMux))
	mux.Handle("/api/user/withdrawals", middleware.Auth(protectedMux))

	return middleware.Recover(middleware.Logging(logLevel)(mux))
}
