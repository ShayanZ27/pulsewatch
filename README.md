# PulseWatch — Concurrent Uptime & SLA Monitor

> **Live Demo (1-Click Guest Access):** [https://pulsewatch-rho.vercel.app/?demo=1](https://pulsewatch-rho.vercel.app/?demo=1)  
> **Live API Health:** [https://pulsewatch-ruqt.onrender.com/health](https://pulsewatch-ruqt.onrender.com/health)

A production-style **Concurrent Uptime & SLA Monitoring Platform** built with **Go**, **PostgreSQL (`pgxpool`)**, and a **React + Vite + Tailwind CSS** status dashboard.

PulseWatch lets authenticated users register HTTP/HTTPS endpoints to monitor at configurable intervals (`>= 10s`). A dynamic Go scheduler manages a dedicated, cancellable goroutine per active monitor — probing endpoints with per-monitor `context.WithTimeout` deadlines, recording latencies and status codes in PostgreSQL, computing 24-hour SLA metrics, and firing edge-triggered webhook alerts only on `UP ↔ DOWN` state transitions.

---

## Architecture

```mermaid
flowchart TD
    Client["React Dashboard / API Client"] --> MW["Middleware (CORS + Status Logging)"]
    MW --> AuthMW["auth.Authenticate (HS256 JWT)"]
    MW --> AuthH["auth.Handler (Register / Login)"]
    AuthMW --> MonH["monitor.Handler (CRUD + SLA Stats)"]

    AuthH --> AuthDB["auth.Store (PostgreSQL users)"]
    MonH --> MonDB["monitor.PostgresStore (monitors & check_results)"]
    MonH -->|"Add / Restart / Remove"| Sched["scheduler.Scheduler (RWMutex + CancelFunc map + WaitGroup)"]

    Sched -->|"1 goroutine per monitor"| Prober["scheduler.Prober (http.Client + WithTimeout)"]
    Prober -->|"HTTP GET probe"| Target["External Target URLs"]
    Prober -->|"Save CheckResult"| MonDB
    Prober -->|"On UP <-> DOWN transition"| Alert["alert.WebhookNotifier (5s timeout)"]
    Alert -->|"Async HTTP POST JSON"| Webhook["Discord / Slack / Webhook.site"]
```

---

## Engineering Highlights

- **Dynamic Goroutine Lifecycle Management:** Each active monitor runs in its own goroutine with a child `context.WithCancel`, `time.NewTicker`, `sync.RWMutex`-protected cancel map, and `sync.WaitGroup` tracking — creating, pausing, editing, or deleting a monitor immediately starts, restarts, or cancels its worker with zero goroutine leaks.
- **Graceful Shutdown:** `signal.NotifyContext` (`SIGINT`/`SIGTERM`) coordinates reverse-dependency teardown: `srv.Shutdown(10s)` → `scheduler.Stop()` (`wg.Wait()`) → `pool.Close()`.
- **PostgreSQL Performance & Integrity:** Foreign keys with `ON DELETE CASCADE`, `CHECK` bounds, `BIGSERIAL` check IDs, composite index `(monitor_id, checked_at DESC)`, single-query `LEFT JOIN LATERAL` latest-status enrichment (zero N+1 queries), and SQL 24h aggregation (`COUNT(*) FILTER (WHERE is_up)`).
- **Edge-Triggered Webhook Alerting:** Tracks goroutine-local `lastStatus *bool` (lock-free) and dispatches async JSON alerts only on `UP → DOWN` or `DOWN → UP` flips to avoid alert fatigue.
- **Stateless Auth & Strict Isolation:** `HS256` JWT (with algorithm pinning) + `bcrypt` password hashing, `http.MaxBytesReader` body caps, and strict `403 Forbidden` resource ownership checks.
- **Race-Verified Test Suite:** Table-driven JWT tests, `httptest` handler tests with in-memory mocks, and `httptest.NewServer` prober + scheduler concurrency tests passing `go test -v -race ./...`.

---

## Quick Start

### Option 1: Docker Compose (Recommended — 1 Command)

Starts PostgreSQL 16 (with healthcheck) and the Go API container automatically:

```bash
docker compose up --build
```

The API will be live at `http://localhost:8080` (verify via `GET http://localhost:8080/health`).

To run the React dashboard alongside it:
```bash
npm --prefix web install
npm --prefix web run dev
```
Open `http://localhost:5173`.

### Option 2: Local Development (Without Docker)

1. Copy `.env.example` to `.env` and fill in your PostgreSQL URL and JWT secret:
   ```bash
   cp .env.example .env
   ```
2. Start the Go API (auto-creates all 3 PostgreSQL tables and indexes on boot):
   ```bash
   go run ./cmd/api
   ```
3. Start the React + Tailwind dashboard in a second terminal:
   ```bash
   npm --prefix web install
   npm --prefix web run dev
   ```

---

## API Reference

All responses use a consistent JSON envelope (`{"success": true, "data": ...}` or `{"success": false, "error": "..."}`).

### Public Endpoints
| Method | Path | Description |
| :--- | :--- | :--- |
| `GET` | `/health` | Readiness check (pings PostgreSQL with a 2s timeout) |
| `POST` | `/auth/register` | Register a new user (`email`, `password` 8–72 chars) |
| `POST` | `/auth/login` | Authenticate and receive a 24h `HS256` JWT |

### Protected Endpoints (`Authorization: Bearer <token>`)
| Method | Path | Description |
| :--- | :--- | :--- |
| `POST` | `/monitors` | Create a monitor and immediately start its worker goroutine |
| `GET` | `/monitors` | List authenticated user's monitors enriched with latest check status/latency |
| `GET` | `/monitors/{id}` | Fetch a single monitor (`403` if owned by another user) |
| `PATCH` | `/monitors/{id}` | Partial update (name, url, interval, timeout, `is_active`, webhook) + live worker sync |
| `DELETE` | `/monitors/{id}` | Stop worker goroutine and cascade-delete monitor & check history (`204`) |
| `GET` | `/monitors/{id}/stats` | 24h uptime %, average latency, check count, and last 20 checks |

#### Example `GET /monitors/1/stats` Response
```json
{
  "success": true,
  "data": {
    "monitor_id": 1,
    "current_status": "UP",
    "uptime_24h_percent": 99.42,
    "avg_latency_ms": 142,
    "total_checks_24h": 520,
    "recent_checks": [
      {
        "id": 1042,
        "status_code": 200,
        "is_up": true,
        "latency_ms": 135,
        "error_message": "",
        "checked_at": "2026-12-19T09:30:00Z"
      }
    ]
  }
}
```

---

## Running Tests

Run the full automated test suite with Go's race detector:

```bash
go test -v -race ./...
```

---

## Dashboard Screenshots

### Dark Mode (Obsidian Theme)
![PulseWatch Dashboard — Dark Mode](docs/dashboard-dark.png)

### Light Mode
![PulseWatch Dashboard — Light Mode](docs/dashboard-light.png)
