# PulseWatch

An uptime monitoring backend service written in Go.

## Project Structure

- `cmd/api/` — HTTP API entrypoint, routes, and middleware
- `internal/auth/` — JWT authentication, user store, and auth handlers
- `internal/httpx/` — Shared JSON response and error helpers
- `internal/monitor/` — Endpoint monitoring logic
- `internal/scheduler/` — Check scheduling engine
- `internal/alert/` — Alerting notifications

## Getting Started

1. Copy `.env.example` to `.env` and fill in your values:
   ```bash
   cp .env.example .env
   ```
2. Build the project:
   ```bash
   go build ./...
   ```
