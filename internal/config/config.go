// Пакет config загружает конфигурацию приложения из YAML-файла.
// Реализуйте этот пакет самостоятельно.
package config

import (
	"fmt"
	"os"
	"slices"

	"gopkg.in/yaml.v3"
)

var logLevels = []string{"fatal", "error", "warn", "info", "debug"}

// Config содержит параметры запуска сервера.
// Изучите config.yaml и добавьте поля самостоятельно.
type Config struct {
	Host              string `yaml:"server_host"`
	Port              int    `yaml:"server_port"`
	Log               string `yaml:"log_level"`
	AccrualInterval   int    `yaml:"accrual_interval_seconds"`
	WorkerConcurrency int    `yaml:"worker_concurrency"`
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
		return fmt.Errorf("количество воркеров не может быть отрицательным: %d", c.WorkerConcurrency)
	}
	return nil
}

// Load читает конфигурацию из файла config.yaml.
// Если файл не найден или поле не задано, применяются значения по умолчанию.
func Load() (*Config, error) {
	config := Config{
		Host:              "localhost",
		Port:              8080,
		Log:               "info",
		AccrualInterval:   3,
		WorkerConcurrency: 5,
	}

	yamlFile, err := os.ReadFile("config.yaml")
	if err != nil {
		if os.IsNotExist(err) {
			return &config, nil
		}
		return nil, fmt.Errorf("ошибка чтения config-файла: %w", err)
	}
	err = yaml.Unmarshal(yamlFile, &config)
	if err != nil {
		return nil, fmt.Errorf("ошибка десериализации config-файла: %w", err)
	}

	if err = config.Validate(); err != nil {
		return nil, fmt.Errorf("ошибка валидации: %w", err)
	}
	return &config, nil
}
