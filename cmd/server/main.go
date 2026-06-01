// Точка входа сервера. Реализуйте самостоятельно.
//
// Порядок инициализации:
//  1. Загрузить конфигурацию (пакет config)
//  2. Создать хранилище (пакет store)
//  3. Создать сервис (пакет service)
//  4. Запустить воркер начислений в горутине (svc.StartAccrualWorker)
//  5. Создать обработчик и роутер (пакеты handler, router)
//  6. Запустить HTTP-сервер
//  7. Реализовать graceful shutdown по сигналам SIGINT и SIGTERM
package main

import (
	"context"
	"errors"
	"gopherledger/internal/auth"
	"gopherledger/internal/config"
	"gopherledger/internal/database"
	"gopherledger/internal/handler"
	"gopherledger/internal/router"
	"gopherledger/internal/service"
	"gopherledger/internal/store"
	"gopherledger/internal/store/kafka"
	"gopherledger/internal/worker"
	"log"
	"net"
	"net/http"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err.Error())
	}

	db, err := database.New(cfg.DSN)
	if db != nil {
		defer func() {
			log.Printf("Закрываем подключение к базе данных")
			if closeErr := db.Close(); closeErr != nil {
				log.Println(err.Error())
			}
		}()
	}

	if err != nil {
		log.Fatalf("ошибка подключения к базе данных: %v", err)
	}

	if err = database.RunMigrations(db); err != nil {
		log.Fatal(err)
	}

	providers := map[string]auth.OAuthProvider{
		"google": auth.NewGoogleProvider(cfg.GoogleClientID, cfg.GoogleSecret, cfg.GoogleRedirectURL),
		"yandex": auth.NewYandexProvider(cfg.YandexClientID, cfg.YandexSecret, cfg.YandexRedirectURL),
	}

	kafkaConfig := kafka.Config{
		Brokers:    cfg.KafkaBrokers,
		OrderTopic: cfg.KafkaTopic,
		GroupID:    cfg.KafkaGroupID,
	}
	orderProducer := kafka.NewOrderProducer(kafkaConfig)
	orderConsumer := kafka.NewOrderConsumer(kafkaConfig)

	defer orderProducer.Close()
	defer orderConsumer.Close()

	tm := auth.New(15*time.Minute, cfg.JWTSecret)
	st := store.New(db)
	svc := service.New(st, tm, providers, orderProducer)

	orderWorker := worker.NewOrderWorker(orderConsumer, svc)

	var wg sync.WaitGroup

	wg.Add(1)
	go func() {
		defer wg.Done()
		orderWorker.Run(ctx, cfg.WorkerConcurrency)
	}()

	h := handler.New(svc)
	r := router.New(h, tm, cfg.Log)
	s := &http.Server{
		Addr:           net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)),
		Handler:        r,
		ReadTimeout:    10 * time.Second,
		WriteTimeout:   10 * time.Second,
		MaxHeaderBytes: 1 << 20,
	}
	idleConnsClosed := make(chan struct{})
	var once sync.Once

	shutdown := func(reason string) {
		once.Do(func() {
			log.Printf("Завершаем работу: %s", reason)

			stop()

			shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer shutdownCancel()

			if err := s.Shutdown(shutdownCtx); err != nil {
				log.Printf("Ошибка остановки сервера: %v", err)
			}
			close(idleConnsClosed)
		})
	}
	go func() {
		<-ctx.Done()
		shutdown("получен сигнал остановки")
	}()

	log.Printf("Сервер запущен на %s", s.Addr)
	if err = s.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		shutdown(err.Error())
	}

	<-idleConnsClosed

	wg.Wait()
	log.Println("Воркеры завершили работу")
	log.Println("Сервер завершил работу")
}
