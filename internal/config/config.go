package config

import (
	"fmt"
	"log"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

var logLevels = []string{"fatal", "error", "warn", "info", "debug"}

// Config содержит параметры запуска сервера.
type Config struct {
	Host              string `env:"SERVER_HOST"`
	Port              int    `env:"SERVER_PORT"`
	Log               string `env:"LOG_LEVEL"`
	WorkerConcurrency int    `env:"WORKER_CONCURRENCY"`

	GoogleClientID    string `env:"GOOGLE_CLIENT_ID"`
	GoogleSecret      string `env:"GOOGLE_CLIENT_SECRET"`
	GoogleRedirectURL string `env:"GOOGLE_REDIRECT_URL"`

	YandexClientID    string `env:"YANDEX_CLIENT_ID"`
	YandexSecret      string `env:"YANDEX_CLIENT_SECRET"`
	YandexRedirectURL string `env:"YANDEX_REDIRECT_URL"`

	DSN string `env:"DSN"`

	KafkaBrokers []string `env:"KAFKA_BROKERS" envSeparator:","`
	KafkaTopic   string   `env:"KAFKA_ORDER_TOPIC"`
	KafkaGroupID string   `env:"KAFKA_GROUP_ID"`

	JWTSecret string `json:"JWT_SECRET"`
}

func (c *Config) Validate() error {
	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("некорректный порт: %d", c.Port)
	}
	if !slices.Contains(logLevels, c.Log) {
		return fmt.Errorf("неверный уровень логирования: %s", c.Log)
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
	if c.KafkaTopic == "" || c.KafkaGroupID == "" || len(c.KafkaBrokers) == 0 {
		return fmt.Errorf("настройки kafka не могут быть пустыми")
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
	brokers := getEnv("KAFKA_BROKERS", "localhost:9092")

	portNum, err := strconv.Atoi(portStr)
	if err != nil {
		return nil, fmt.Errorf("порт должен быть числом: %s", portStr)
	}

	workerConcurrencyNum, err := strconv.Atoi(getEnv("WORKER_CONCURRENCY", "5"))
	if err != nil {
		return nil, fmt.Errorf("количество воркеров должно быть числом")
	}

	conf := Config{
		Host:              host,
		Port:              portNum,
		Log:               logLevel,
		WorkerConcurrency: workerConcurrencyNum,
		GoogleClientID:    os.Getenv("GOOGLE_CLIENT_ID"),
		GoogleSecret:      os.Getenv("GOOGLE_CLIENT_SECRET"),
		GoogleRedirectURL: os.Getenv("GOOGLE_REDIRECT_URL"),
		YandexClientID:    os.Getenv("YANDEX_CLIENT_ID"),
		YandexSecret:      os.Getenv("YANDEX_CLIENT_SECRET"),
		YandexRedirectURL: os.Getenv("YANDEX_REDIRECT_URL"),
		DSN:               os.Getenv("DSN"),
		KafkaBrokers:      strings.Split(brokers, ","),
		KafkaTopic:        os.Getenv("KAFKA_ORDER_TOPIC"),
		KafkaGroupID:      os.Getenv("KAFKA_GROUP_ID"),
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
