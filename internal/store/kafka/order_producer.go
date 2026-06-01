// internal/store/kafka/producer.go
package kafka

import (
	"context"
	"fmt"
	"gopherledger/internal/domain"
	"time"

	"github.com/segmentio/kafka-go"
)

// OrderProducer оборачивает технический kafka.Writer
type OrderProducer struct {
	writer *kafka.Writer
}

// NewOrderProducer создаёт и настраивает новый экземпляр продюсера.
func NewOrderProducer(cfg Config) *OrderProducer {
	return &OrderProducer{
		writer: &kafka.Writer{
			Addr:         kafka.TCP(cfg.Brokers...),
			Topic:        cfg.OrderTopic,
			Balancer:     &kafka.LeastBytes{},
			WriteTimeout: cfg.WriteTimeout,
			Async:        false,
		},
	}
}

// PublishOrderCreated реализует интерфейс из слоя бизнес-логики.
func (p *OrderProducer) PublishOrderCreated(ctx context.Context, orderNumber string) error {
	err := p.writer.WriteMessages(ctx, kafka.Message{
		Key:   []byte(orderNumber),
		Value: []byte(domain.OrderStatusNew),
		Time:  time.Now(),
	})
	if err != nil {
		return fmt.Errorf("kafka: не удалось отправить сообщение для заказа %s: %w", orderNumber, err)
	}
	return nil
}

// Close корректно закрывает соединение при выключении приложения
func (p *OrderProducer) Close() error {
	return p.writer.Close()
}
