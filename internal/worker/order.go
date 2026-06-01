package worker

import (
	"context"
	"errors"
	"log"
	"sync"

	"github.com/segmentio/kafka-go"
)

type OrderConsumer interface {
	FetchMessage(ctx context.Context) (kafka.Message, error)
	CommitMessage(ctx context.Context, msg kafka.Message) error
}

type OrderService interface {
	ProcessOrderAsync(ctx context.Context, number string) error
}

type OrderWorker struct {
	consumer OrderConsumer
	service  OrderService
}

func NewOrderWorker(consumer OrderConsumer, service OrderService) *OrderWorker {
	return &OrderWorker{
		consumer: consumer,
		service:  service,
	}
}

// Run запускает воркер. Сюда мы передаем concurrency — количество параллельных горутин.
func (w *OrderWorker) Run(ctx context.Context, concurrency int) {
	var wg sync.WaitGroup

	log.Printf("[Order Worker] Запуск воркера обработки заказов (потоков: %d)", concurrency)

	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			w.startConsumerLoop(ctx, workerID)
		}(i)
	}

	wg.Wait()
}

func (w *OrderWorker) startConsumerLoop(ctx context.Context, workerID int) {
	log.Printf("[Worker #%d] Поток запущен и слушает Kafka...", workerID)

	for {
		select {
		case <-ctx.Done():
			log.Printf("[Worker #%d] Завершение работы потока по сигналу контекста", workerID)
			return
		default:
			// FetchMessage заблокирует горутину, пока нет сообщений.
			// Передаем ctx, чтобы чтение прервалось, если приложение завершает работу.
			msg, err := w.consumer.FetchMessage(ctx)
			if err != nil {
				if errors.Is(ctx.Err(), context.Canceled) {
					return
				}
				log.Printf("[Worker #%d] Ошибка вычитывания сообщения: %v", workerID, err)
				continue
			}

			orderNumber := string(msg.Key)
			log.Printf("[Worker #%d] Взял в обработку заказ: %s", workerID, orderNumber)

			err = w.service.ProcessOrderAsync(ctx, orderNumber)
			if err != nil {
				log.Printf("[Worker #%d] КРИТИЧЕСКАЯ ОШИБКА бизнес-логики для заказа %s: %v", workerID, orderNumber, err)
				continue
			}

			// Если сервис отработал успешно — коммитим сообщение в Kafka
			if err := w.consumer.CommitMessage(ctx, msg); err != nil {
				log.Printf("[Worker #%d] Ошибка коммита офсета для заказа %s: %v", workerID, orderNumber, err)
			} else {
				log.Printf("[Worker #%d] Заказ %s успешно обработан и закоммичен", workerID, orderNumber)
			}
		}
	}
}
