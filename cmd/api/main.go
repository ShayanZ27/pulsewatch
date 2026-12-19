package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ShayanZ27/pulsewatch/internal/alert"
	"github.com/ShayanZ27/pulsewatch/internal/auth"
	"github.com/ShayanZ27/pulsewatch/internal/monitor"
	"github.com/ShayanZ27/pulsewatch/internal/scheduler"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	// Soft-load .env for local development; ignore if absent (e.g., Docker/production).
	_ = godotenv.Load()

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return errors.New("DATABASE_URL environment variable is required")
	}

	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		return errors.New("JWT_SECRET environment variable is required")
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	startupCtx, cancelStartup := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelStartup()

	pool, err := pgxpool.New(startupCtx, dbURL)
	if err != nil {
		return fmt.Errorf("unable to create connection pool: %w", err)
	}
	defer func() {
		pool.Close()
		log.Println("[SHUTDOWN] PostgreSQL connection pool closed")
	}()

	if err := pool.Ping(startupCtx); err != nil {
		return fmt.Errorf("unable to ping database: %w", err)
	}
	log.Println("Connected to PostgreSQL")

	authStore := auth.NewStore(pool)
	if err := authStore.InitSchema(startupCtx); err != nil {
		return fmt.Errorf("auth schema init failed: %w", err)
	}

	monitorStore := monitor.NewPostgresStore(pool)
	if err := monitorStore.InitSchema(startupCtx); err != nil {
		return fmt.Errorf("monitor schema init failed: %w", err)
	}
	log.Println("Database schema initialized")

	prober := scheduler.NewProber()
	notifier := alert.NewWebhookNotifier()
	sched := scheduler.NewScheduler(monitorStore, prober, notifier)
	if err := sched.StartAll(startupCtx); err != nil {
		return fmt.Errorf("scheduler startup failed: %w", err)
	}

	app := &application{
		pool:           pool,
		jwtSecret:      jwtSecret,
		authHandler:    auth.NewHandler(authStore, jwtSecret),
		monitorHandler: monitor.NewHandler(monitorStore, sched),
	}

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           app.routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	signalCtx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()

	serverErr := make(chan error, 1)
	go func() {
		log.Printf("PulseWatch API listening on http://localhost:%s", port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
		close(serverErr)
	}()

	select {
	case err := <-serverErr:
		sched.Stop()
		if err != nil {
			return fmt.Errorf("server failed: %w", err)
		}
		return nil
	case <-signalCtx.Done():
		log.Println("[SHUTDOWN] Signal received, shutting down gracefully...")
	}

	// 1. Stop accepting new HTTP requests and drain in-flight requests.
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("[SHUTDOWN] HTTP server forced shutdown: %v", err)
	} else {
		log.Println("[SHUTDOWN] HTTP server stopped")
	}

	// 2. Stop all monitor worker goroutines and wait for them to exit.
	sched.Stop()

	// 3. Deferred pool.Close() runs now after all HTTP handlers and workers have exited.
	log.Println("[SHUTDOWN] PulseWatch exited cleanly")
	return nil
}
