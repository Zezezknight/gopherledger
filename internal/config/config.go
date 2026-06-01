package config

import (
	"fmt"
	"log"
	"os"
	"slices"
	"strconv"

	"github.com/joho/godotenv"
)

var logLevels = []string{"fatal", "error", "warn", "info", "debug"}

// Config содержит параметры запуска сервера.
type Config struct {
	Host              string `env:"SERVER_HOST"`
	Port              int    `env:"SERVER_PORT"`
	Log               string `env:"LOG_LEVEL"`
	AccrualInterval   int    `env:"ACCRUAL_INTERVAL"`
	WorkerConcurrency int    `env:"WORKER_CONCURRENCY"`

	GoogleClientID    string `env:"GOOGLE_CLIENT_ID"`
	GoogleSecret      string `env:"GOOGLE_CLIENT_SECRET"`
	GoogleRedirectURL string `env:"GOOGLE_REDIRECT_URL"`

	YandexClientID    string `env:"YANDEX_CLIENT_ID"`
	YandexSecret      string `env:"YANDEX_CLIENT_SECRET"`
	YandexRedirectURL string `env:"YANDEX_REDIRECT_URL"`

	DSN string `env:"DSN"`

	JWTSecret string `json:"JWT_SECRET"`
}

func (c *Config) Validate() error {
	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("некорректный порт: %d", c.Port)
	}
	if !slices.Contains(logLevels, c.Log) {
		return fmt.Errorf("неверный уровень логирования: %s", c.Log)
	}
	if c.AccrualInterval < 0 {
		return fmt.Errorf("интервал не может быть отрицательным: %d", c.AccrualInterval)
	}
	if c.WorkerConcurrency <= 0 {
		return fmt.Errorf("количество воркеров должно быть больше нуля: %d", c.WorkerConcurrency)
	}
	if c.GoogleClientID == "" || c.GoogleSecret == "" {
		return fmt.Errorf("секреты для google oauth не могут быть пустыми")
	}
	if c.DSN == "" {
		return fmt.Errorf("строка для подключения к бд не может быть пустой")
	}
	if c.JWTSecret == "" {
		return fmt.Errorf("секрет для JWT не может быть пустым")
	}
	if c.GoogleRedirectURL == "" {
		return fmt.Errorf("строка для редиректа с Google не может быть пустой")
	}
	if c.YandexClientID == "" || c.YandexSecret == "" {
		return fmt.Errorf("секреты для yandex oauth не могут быть пустыми")
	}
	if c.YandexRedirectURL == "" {
		return fmt.Errorf("строка для редиректа с Yandex не может быть пустой")
	}
	return nil
}

// Load читает конфигурацию из окружения (.env или системных переменных)
func Load() (*Config, error) {
	err := godotenv.Load()
	if err != nil {
		log.Printf("ошибка чтения .env файла: %v", err)
	}

	// Читаем строки
	host := getEnv("SERVER_HOST", "0.0.0.0")
	portStr := getEnv("SERVER_PORT", "8080")
	logLevel := getEnv("LOG_LEVEL", "info")

	portNum, err := strconv.Atoi(portStr)
	if err != nil {
		return nil, fmt.Errorf("порт должен быть числом: %s", portStr)
	}

	accrualIntervalNum, err := strconv.Atoi(getEnv("ACCRUAL_INTERVAL", "3"))
	if err != nil {
		return nil, fmt.Errorf("интервал должен быть числом")
	}

	workerConcurrencyNum, err := strconv.Atoi(getEnv("WORKER_CONCURRENCY", "5"))
	if err != nil {
		return nil, fmt.Errorf("количество воркеров должно быть числом")
	}

	conf := Config{
		Host:              host,
		Port:              portNum,
		Log:               logLevel,
		AccrualInterval:   accrualIntervalNum,
		WorkerConcurrency: workerConcurrencyNum,
		GoogleClientID:    os.Getenv("GOOGLE_CLIENT_ID"),
		GoogleSecret:      os.Getenv("GOOGLE_CLIENT_SECRET"),
		GoogleRedirectURL: os.Getenv("GOOGLE_REDIRECT_URL"),
		YandexClientID:    os.Getenv("YANDEX_CLIENT_ID"),
		YandexSecret:      os.Getenv("YANDEX_CLIENT_SECRET"),
		YandexRedirectURL: os.Getenv("YANDEX_REDIRECT_URL"),
		DSN:               os.Getenv("DSN"),
		JWTSecret:         os.Getenv("JWT_SECRET"),
	}

	if err := conf.Validate(); err != nil {
		return nil, fmt.Errorf("ошибка валидации конфига: %w", err)
	}

	return &conf, nil
}

// Хелпер для подстановки дефолтных значений, если переменная не задана
func getEnv(key, defaultValue string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return defaultValue
}
