package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/class-nonetype/gopure/internal/config"
	"github.com/class-nonetype/gopure/internal/feature/authentication"
	"github.com/class-nonetype/gopure/internal/store"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	// ctx se cancela cuando apretas ctrl+c (o docker manda SIGTERM)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}

	authService := authentication.NewService(store.New(pool), cfg.SessionTTL)
	go authService.CleanupSessions(ctx, time.Hour)

	handler, err := routes(cfg, pool, authService)
	if err != nil {
		return err
	}

	// los timeouts cortan a los clientes lentos o colgados, para que no acaparen el servidor
	srv := &http.Server{
		Addr:              cfg.Addr(),
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// el servidor corre en segundo plano; acá esperamos a que falle o a que llegue ctrl+c
	serverErr := make(chan error, 1)
	go func() { serverErr <- srv.ListenAndServe() }()
	slog.Info("server started", "addr", "http://"+srv.Addr)

	select {
	case err := <-serverErr:
		return err
	case <-ctx.Done():
	}

	// le damos hasta 10 segundos a las peticiones que van a medias para terminar
	slog.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
