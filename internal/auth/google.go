package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

// GoogleProvider представляет провайдер для аутентификации через Google.
type GoogleProvider struct {
	config *oauth2.Config
}

// NewGoogleProvider создает новый GoogleProvider.
func NewGoogleProvider(clientID, clientSecret, redirectURL string) *GoogleProvider {
	return &GoogleProvider{
		config: &oauth2.Config{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			RedirectURL:  redirectURL,
			Scopes:       []string{"https://www.googleapis.com/auth/userinfo.email"},
			Endpoint:     google.Endpoint,
		},
	}
}

// ExchangeCode обменивает код и возвращает ID и email пользователя в Google.
func (g *GoogleProvider) ExchangeCode(code string) (string, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Обмениваем код на токен Google
	token, err := g.config.Exchange(ctx, code)
	if err != nil {
		return "", "", fmt.Errorf("ошибка получения токена Google: %v", err)
	}

	// Запрашиваем данные профиля
	req, err := http.NewRequestWithContext(ctx, "GET", "https://www.googleapis.com/oauth2/v2/userinfo", nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Authorization", "Bearer "+token.AccessToken)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()

	// Парсим ответ
	var data struct {
		ID    string `json:"id"`
		Email string `json:"email"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return "", "", err
	}

	return data.ID, data.Email, nil
}

// AuthURL генерирует URL для аутентификации с необходимым state.
func (g *GoogleProvider) AuthURL(state string) string {
	return g.config.AuthCodeURL(state)
}
