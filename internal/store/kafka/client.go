package kafka

import (
	"time"
)

// Config хранит настройки для подключения к Kafka.
type Config struct {
	Brokers      []string
	OrderTopic   string
	GroupID      string
	WriteTimeout time.Duration
	ReadTimeout  time.Duration
}
