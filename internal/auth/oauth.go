package auth

// OAuthProvider описывает поведение любого стороннего сервиса аутентификации или авторизации.
type OAuthProvider interface {
	// ExchangeCode принимает временный код, стучится к провайдеру и возвращает нужные данные.
	ExchangeCode(code string) (providerID string, email string, err error)
	// AuthURL генерирует правильную ссылку для перенаправления пользователя.
	AuthURL(state string) string
}
