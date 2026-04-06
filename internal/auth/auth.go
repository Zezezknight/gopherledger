// Пакет auth отвечает за генерацию и проверку токенов аутентификации.
// Токен - это случайная уникальная строка (например, UUID или hex-строка),
// которая однозначно связана с конкретным пользователем.
//
// Внутри пакета нужно хранить соответствие токен -> userID.
// Используйте для этого map с защитой от конкурентного доступа.
// Реализуйте этот пакет самостоятельно.
package auth

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
)

// ErrInvalidToken возвращается, если токен не найден или недействителен.
var (
	ErrInvalidToken = errors.New("недействительный токен")
	sessions        = make(map[string]int64)
	sessionsMu      sync.RWMutex
)

// GenerateToken создаёт новый токен для пользователя с указанным ID
// и сохраняет связь токен -> userID внутри пакета.
func GenerateToken(userID int64) (string, error) {
	key := make([]byte, 16)
	if _, err := rand.Read(key); err != nil {
		return "", fmt.Errorf("ошибка генерации токена сессии: %w", err)
	}
	token := hex.EncodeToString(key)

	sessionsMu.Lock()
	sessions[token] = userID
	sessionsMu.Unlock()
	return token, nil
}

// ValidateToken проверяет токен и возвращает ID пользователя.
// Возвращает ErrInvalidToken если токен не найден.
func ValidateToken(token string) (int64, error) {
	sessionsMu.RLock()
	defer sessionsMu.RUnlock()

	if userID, ok := sessions[token]; ok {
		return userID, nil
	}
	return -1, ErrInvalidToken
}
