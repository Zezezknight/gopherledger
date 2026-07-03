package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/yandex"
)

// YandexProvider представляет провайдер для аутентификации через Yandex.
type YandexProvider struct {
	config *oauth2.Config
}

// NewYandexProvider создает новый YandexProvider.
func NewYandexProvider(clientID, clientSecret, redirectURL string) *YandexProvider {
	return &YandexProvider{
		config: &oauth2.Config{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			RedirectURL:  redirectURL,
			Scopes:       []string{"login:email"},
			Endpoint:     yandex.Endpoint,
		},
	}
}

// ExchangeCode обменивает код и возвращает ID и email пользователя в Google.
func (y *YandexProvider) ExchangeCode(code string) (string, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Обмениваем код на токен Яндекса
	token, err := y.config.Exchange(ctx, code)
	if err != nil {
		return "", "", fmt.Errorf("ошибка получения токена Yandex: %v", err)
	}

	// Запрашиваем данные профиля
	req, err := http.NewRequestWithContext(ctx, "GET", "https://login.yandex.ru/info", nil)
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
		Email string `json:"default_email"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return "", "", err
	}

	return data.ID, data.Email, nil
}

// AuthURL генерирует URL для аутентификации с необходимым state.
func (y *YandexProvider) AuthURL(state string) string {
	return y.config.AuthCodeURL(state)
}
