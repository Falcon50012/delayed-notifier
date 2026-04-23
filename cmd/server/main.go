package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	wbrabbitmq "github.com/wb-go/wbf/rabbitmq"
	"github.com/wb-go/wbf/zlog"

	"github.com/Falcon50012/delayed-notifier/internal/api"
	"github.com/Falcon50012/delayed-notifier/internal/cache"
	"github.com/Falcon50012/delayed-notifier/internal/config"
	"github.com/Falcon50012/delayed-notifier/internal/notifier"
	"github.com/Falcon50012/delayed-notifier/internal/queue"
	"github.com/Falcon50012/delayed-notifier/internal/scheduler"
	"github.com/Falcon50012/delayed-notifier/internal/storage"
	"github.com/Falcon50012/delayed-notifier/internal/worker"
)

func main() {
	zlog.InitConsole()

	cfg, err := config.Load()
	if err != nil {
		zlog.Logger.Fatal().Err(err).Msg("load config")
	}

	store, err := waitForPostgres(cfg.DatabaseURL, 30*time.Second)
	if err != nil {
		zlog.Logger.Fatal().Err(err).Msg("postgres connect")
	}
	defer store.Close()

	if err := store.Migrate(); err != nil {
		zlog.Logger.Fatal().Err(err).Msg("migrate")
	}
	zlog.Logger.Info().Msg("[main] postgres ready")

	redisCache, err := cache.NewRedis(cfg.RedisAddr)
	if err != nil {
		zlog.Logger.Fatal().Err(err).Msg("redis connect")
	}
	zlog.Logger.Info().Msg("[main] redis ready")

	mqClient, err := waitForRabbitMQ(cfg.RabbitMQURL, 30*time.Second)
	if err != nil {
		zlog.Logger.Fatal().Err(err).Msg("rabbitmq connect")
	}
	defer mqClient.Close()
	zlog.Logger.Info().Msg("[main] rabbitmq ready")

	notifiers := notifier.NewRegistry()
	notifiers.Register("log", notifier.NewLogNotifier())

	if cfg.TelegramToken != "" {
		notifiers.Register("telegram", notifier.NewTelegramNotifier(cfg.TelegramToken))
		zlog.Logger.Info().Msg("[main] telegram notifier enabled")
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sched := scheduler.New(store, mqClient, 5*time.Second)
	go sched.Run(ctx)

	w := worker.New(store, redisCache, mqClient, notifiers)
	go w.Run(ctx)

	h := api.NewHandler(store, redisCache)
	srv := &http.Server{
		Addr:         cfg.HTTPAddr,
		Handler:      h.Router(),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	go func() {
		zlog.Logger.Info().Str("addr", cfg.HTTPAddr).Msg("[main] HTTP server listening")
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			zlog.Logger.Fatal().Err(err).Msg("http server")
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	zlog.Logger.Info().Msg("[main] shutting down...")
	cancel()

	shutCtx, shutCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutCancel()
	if err := srv.Shutdown(shutCtx); err != nil {
		zlog.Logger.Error().Err(err).Msg("[main] http shutdown")
	}
	zlog.Logger.Info().Msg("[main] done")
}

func waitForPostgres(dsn string, timeout time.Duration) (*storage.Postgres, error) {
	deadline := time.Now().Add(timeout)
	for {
		store, err := storage.NewPostgres(dsn)
		if err == nil {
			return store, nil
		}
		if time.Now().After(deadline) {
			return nil, err
		}
		zlog.Logger.Warn().Err(err).Msg("[main] waiting for postgres")
		time.Sleep(2 * time.Second)
	}
}

func waitForRabbitMQ(url string, timeout time.Duration) (*wbrabbitmq.RabbitClient, error) {
	deadline := time.Now().Add(timeout)
	for {
		client, err := queue.NewClient(url)
		if err == nil {
			return client, nil
		}
		if time.Now().After(deadline) {
			return nil, err
		}
		zlog.Logger.Warn().Err(err).Msg("[main] waiting for rabbitmq")
		time.Sleep(2 * time.Second)
	}
}
