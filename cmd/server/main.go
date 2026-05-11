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
	"gopherledger/internal/config"
	"gopherledger/internal/handler"
	"gopherledger/internal/router"
	"gopherledger/internal/service"
	"gopherledger/internal/store"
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
	st := store.New()
	svc := service.New(st)

	var wg sync.WaitGroup
	var once sync.Once

	for i := 0; i < cfg.WorkerConcurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			svc.StartAccrualWorker(ctx, cfg.AccrualInterval)
		}()
	}
	h := handler.New(svc)
	r := router.New(h, cfg.Log)
	s := &http.Server{
		Addr:           net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)),
		Handler:        r,
		ReadTimeout:    10 * time.Second,
		WriteTimeout:   10 * time.Second,
		MaxHeaderBytes: 1 << 20,
	}
	idleConnsClosed := make(chan struct{})

	shutdown := func(reason string) {
		once.Do(func() {
			log.Printf("Завершаем работу: %s", reason)

			stop()

			shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer shutdownCancel()

			if err := s.Shutdown(shutdownCtx); err != nil {
				log.Printf("Ошибка остановки сервера: %v", err)
			}

			wg.Wait()
			log.Println("Воркеры завершили работу")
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
	log.Println("Сервер завершил работу")
}
