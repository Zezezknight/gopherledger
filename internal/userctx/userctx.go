package userctx

import "context"

type contextKey string

const CtxKeyUserID contextKey = "userID"

// ---------------------------------------------------------------------------
// Вспомогательная функция для работы с контекстом - предоставлена
// ---------------------------------------------------------------------------

func WithUserID(ctx context.Context, userID int64) context.Context {
	return context.WithValue(ctx, CtxKeyUserID, userID)
}

// UserIDFromContext извлекает ID аутентифицированного пользователя из контекста.
// Возвращает 0, false если значение отсутствует.
func UserIDFromContext(ctx context.Context) (int64, bool) {
	// реализуйте самостоятельно
	value := ctx.Value(CtxKeyUserID)
	if id, ok := value.(int64); ok {
		return id, true
	}
	return 0, false
}
