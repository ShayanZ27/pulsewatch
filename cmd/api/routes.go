package main

import (
	"context"
	"net/http"
	"time"

	"github.com/ShayanZ27/pulsewatch/internal/auth"
	"github.com/ShayanZ27/pulsewatch/internal/httpx"
	"github.com/ShayanZ27/pulsewatch/internal/monitor"
	"github.com/jackc/pgx/v5/pgxpool"
)

type application struct {
	pool           *pgxpool.Pool
	jwtSecret      string
	authHandler    *auth.Handler
	monitorHandler *monitor.Handler
}

func (app *application) healthHandler(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	if err := app.pool.Ping(ctx); err != nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]string{
		"status": "ok",
		"db":     "connected",
	})
}

func (app *application) routes() http.Handler {
	mux := http.NewServeMux()

	// Public endpoints
	mux.HandleFunc("GET /health", app.healthHandler)
	mux.HandleFunc("POST /auth/register", app.authHandler.Register)
	mux.HandleFunc("POST /auth/login", app.authHandler.Login)

	// Protected monitor endpoints
	protect := auth.Authenticate(app.jwtSecret)
	mux.Handle("POST /monitors", protect(http.HandlerFunc(app.monitorHandler.Create)))
	mux.Handle("GET /monitors", protect(http.HandlerFunc(app.monitorHandler.List)))
	mux.Handle("GET /monitors/{id}", protect(http.HandlerFunc(app.monitorHandler.Get)))
	mux.Handle("PATCH /monitors/{id}", protect(http.HandlerFunc(app.monitorHandler.Update)))
	mux.Handle("DELETE /monitors/{id}", protect(http.HandlerFunc(app.monitorHandler.Delete)))
	mux.Handle("GET /monitors/{id}/stats", protect(http.HandlerFunc(app.monitorHandler.Stats)))

	return corsMiddleware(loggingMiddleware(mux))
}
