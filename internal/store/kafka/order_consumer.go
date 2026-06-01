package kafka

import (
	"context"
	"fmt"

	"github.com/segmentio/kafka-go"
)

// OrderConsumer оборачивает технический kafka.Reader для работы в Consumer Group.
type OrderConsumer struct {
	reader *kafka.Reader
}

// NewOrderConsumer создаёт настроенный экземпляр консьюмера.
func NewOrderConsumer(cfg Config) *OrderConsumer {
	return &OrderConsumer{
		reader: kafka.NewReader(kafka.ReaderConfig{
			Brokers:  cfg.Brokers,
			GroupID:  cfg.GroupID,
			Topic:    cfg.OrderTopic,
			MaxBytes: 10e6,
		}),
	}
}

// FetchMessage читает сообщение из Kafka, но НЕ коммитит его автоматически.
// Это позволяет нам реализовать паттерн At-Least-Once (сначала обработай, потом подтверди).
func (c *OrderConsumer) FetchMessage(ctx context.Context) (kafka.Message, error) {
	msg, err := c.reader.FetchMessage(ctx)
	if err != nil {
		return kafka.Message{}, fmt.Errorf("kafka: ошибка чтения сообщения: %w", err)
	}
	return msg, nil
}

// CommitMessage подтверждает, что сообщение успешно обработано бизнес-логикой.
func (c *OrderConsumer) CommitMessage(ctx context.Context, msg kafka.Message) error {
	err := c.reader.CommitMessages(ctx, msg)
	if err != nil {
		return fmt.Errorf("kafka: не удалось закоммитить офсет: %w", err)
	}
	return nil
}

// Close закрывает консьюмер
func (c *OrderConsumer) Close() error {
	return c.reader.Close()
}
