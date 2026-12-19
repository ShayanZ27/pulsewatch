package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/ShayanZ27/pulsewatch/internal/alert"
	"github.com/ShayanZ27/pulsewatch/internal/auth"
	"github.com/ShayanZ27/pulsewatch/internal/monitor"
	"github.com/ShayanZ27/pulsewatch/internal/scheduler"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

func main() {
	// Soft-load .env for local development; ignore if absent (e.g., Docker/production).
	_ = godotenv.Load()

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Fatal("DATABASE_URL environment variable is required")
	}

	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		log.Fatal("JWT_SECRET environment variable is required")
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		log.Fatalf("unable to create connection pool: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		log.Fatalf("unable to ping database: %v", err)
	}
	log.Println("Connected to PostgreSQL")

	authStore := auth.NewStore(pool)
	if err := authStore.InitSchema(ctx); err != nil {
		log.Fatalf("auth schema init failed: %v", err)
	}

	monitorStore := monitor.NewPostgresStore(pool)
	if err := monitorStore.InitSchema(ctx); err != nil {
		log.Fatalf("monitor schema init failed: %v", err)
	}
	log.Println("Database schema initialized")

	prober := scheduler.NewProber()
	notifier := alert.NewWebhookNotifier()
	sched := scheduler.NewScheduler(monitorStore, prober, notifier)
	if err := sched.StartAll(ctx); err != nil {
		log.Fatalf("scheduler startup failed: %v", err)
	}
	defer sched.Stop()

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

	log.Printf("PulseWatch API listening on http://localhost:%s", port)
	if err := srv.ListenAndServe(); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}
