package monitor

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var _ MonitorStore = (*PostgresStore)(nil)

type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{
		pool: pool,
	}
}

func (s *PostgresStore) InitSchema(ctx context.Context) error {
	query := `
	CREATE TABLE IF NOT EXISTS monitors (
		id           SERIAL PRIMARY KEY,
		user_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		name         TEXT NOT NULL,
		url          TEXT NOT NULL,
		interval_sec INTEGER NOT NULL DEFAULT 30 CHECK (interval_sec >= 10),
		timeout_ms   INTEGER NOT NULL DEFAULT 5000 CHECK (timeout_ms BETWEEN 500 AND 10000),
		is_active    BOOLEAN NOT NULL DEFAULT TRUE,
		webhook_url  TEXT NOT NULL DEFAULT '',
		created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
	);

	CREATE TABLE IF NOT EXISTS check_results (
		id            BIGSERIAL PRIMARY KEY,
		monitor_id    INTEGER NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
		status_code   INTEGER NOT NULL DEFAULT 0,
		is_up         BOOLEAN NOT NULL,
		latency_ms    INTEGER NOT NULL,
		error_message TEXT NOT NULL DEFAULT '',
		checked_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
	);

	CREATE INDEX IF NOT EXISTS idx_check_results_monitor_time
		ON check_results (monitor_id, checked_at DESC);
	`

	_, err := s.pool.Exec(ctx, query)
	if err != nil {
		return fmt.Errorf("Monitors InitSchema: %w", err)
	}
	return nil
}

func (s *PostgresStore) Create(ctx context.Context, m Monitor) (Monitor, error) {
	query := `
	INSERT INTO monitors (user_id, name, url, interval_sec, timeout_ms, is_active, webhook_url)
	VALUES ($1, $2, $3, $4, $5, $6, $7)
	RETURNING id, user_id, name, url, interval_sec, timeout_ms, is_active, webhook_url, created_at`

	var created Monitor
	err := s.pool.QueryRow(
		ctx,
		query,
		m.UserID,
		m.Name,
		m.URL,
		m.IntervalSec,
		m.TimeoutMs,
		m.IsActive,
		m.WebhookURL,
	).Scan(
		&created.ID,
		&created.UserID,
		&created.Name,
		&created.URL,
		&created.IntervalSec,
		&created.TimeoutMs,
		&created.IsActive,
		&created.WebhookURL,
		&created.CreatedAt,
	)
	if err != nil {
		return Monitor{}, fmt.Errorf("Create monitor: %w", err)
	}
	return created, nil
}

func (s *PostgresStore) ListByUser(ctx context.Context, userID int) ([]MonitorSummary, error) {
	query := `
	SELECT m.id, m.user_id, m.name, m.url, m.interval_sec, m.timeout_ms, m.is_active, m.webhook_url, m.created_at,
	       cr.is_up, cr.latency_ms, cr.checked_at
	FROM monitors m
	LEFT JOIN LATERAL (
		SELECT is_up, latency_ms, checked_at
		FROM check_results
		WHERE monitor_id = m.id
		ORDER BY checked_at DESC
		LIMIT 1
	) cr ON TRUE
	WHERE m.user_id = $1
	ORDER BY m.created_at DESC`

	rows, err := s.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("ListByUser monitors: %w", err)
	}
	defer rows.Close()

	summaries := make([]MonitorSummary, 0)
	for rows.Next() {
		var ms MonitorSummary
		if err := rows.Scan(
			&ms.ID,
			&ms.UserID,
			&ms.Name,
			&ms.URL,
			&ms.IntervalSec,
			&ms.TimeoutMs,
			&ms.IsActive,
			&ms.WebhookURL,
			&ms.CreatedAt,
			&ms.LatestIsUp,
			&ms.LatestLatencyMs,
			&ms.LatestCheckedAt,
		); err != nil {
			return nil, fmt.Errorf("ListByUser scan: %w", err)
		}
		summaries = append(summaries, ms)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ListByUser rows: %w", err)
	}
	return summaries, nil
}

func (s *PostgresStore) GetByID(ctx context.Context, id int) (Monitor, error) {
	query := `
	SELECT id, user_id, name, url, interval_sec, timeout_ms, is_active, webhook_url, created_at
	FROM monitors
	WHERE id = $1`

	var m Monitor
	err := s.pool.QueryRow(ctx, query, id).Scan(
		&m.ID,
		&m.UserID,
		&m.Name,
		&m.URL,
		&m.IntervalSec,
		&m.TimeoutMs,
		&m.IsActive,
		&m.WebhookURL,
		&m.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Monitor{}, fmt.Errorf("GetByID monitor: %w", ErrNotFound)
	}
	if err != nil {
		return Monitor{}, fmt.Errorf("GetByID monitor: %w", err)
	}
	return m, nil
}

func (s *PostgresStore) Update(ctx context.Context, m Monitor) (Monitor, error) {
	query := `
	UPDATE monitors
	SET name = $1, url = $2, interval_sec = $3, timeout_ms = $4, is_active = $5, webhook_url = $6
	WHERE id = $7
	RETURNING id, user_id, name, url, interval_sec, timeout_ms, is_active, webhook_url, created_at`

	var updated Monitor
	err := s.pool.QueryRow(
		ctx,
		query,
		m.Name,
		m.URL,
		m.IntervalSec,
		m.TimeoutMs,
		m.IsActive,
		m.WebhookURL,
		m.ID,
	).Scan(
		&updated.ID,
		&updated.UserID,
		&updated.Name,
		&updated.URL,
		&updated.IntervalSec,
		&updated.TimeoutMs,
		&updated.IsActive,
		&updated.WebhookURL,
		&updated.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Monitor{}, fmt.Errorf("Update monitor: %w", ErrNotFound)
	}
	if err != nil {
		return Monitor{}, fmt.Errorf("Update monitor: %w", err)
	}
	return updated, nil
}

func (s *PostgresStore) Delete(ctx context.Context, id int) error {
	query := `DELETE FROM monitors WHERE id = $1`

	cmdTag, err := s.pool.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("Delete monitor: %w", err)
	}
	if cmdTag.RowsAffected() == 0 {
		return fmt.Errorf("Delete monitor: %w", ErrNotFound)
	}
	return nil
}

func (s *PostgresStore) ListActive(ctx context.Context) ([]Monitor, error) {
	query := `
	SELECT id, user_id, name, url, interval_sec, timeout_ms, is_active, webhook_url, created_at
	FROM monitors
	WHERE is_active = TRUE
	ORDER BY id ASC`

	rows, err := s.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("ListActive monitors: %w", err)
	}
	defer rows.Close()

	monitors := make([]Monitor, 0)
	for rows.Next() {
		var m Monitor
		if err := rows.Scan(
			&m.ID,
			&m.UserID,
			&m.Name,
			&m.URL,
			&m.IntervalSec,
			&m.TimeoutMs,
			&m.IsActive,
			&m.WebhookURL,
			&m.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("ListActive scan: %w", err)
		}
		monitors = append(monitors, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ListActive rows: %w", err)
	}
	return monitors, nil
}

func (s *PostgresStore) RecordCheck(ctx context.Context, result CheckResult) error {
	query := `
	INSERT INTO check_results (monitor_id, status_code, is_up, latency_ms, error_message, checked_at)
	VALUES ($1, $2, $3, $4, $5, $6)`

	_, err := s.pool.Exec(
		ctx,
		query,
		result.MonitorID,
		result.StatusCode,
		result.IsUp,
		result.LatencyMs,
		result.ErrorMessage,
		result.CheckedAt,
	)
	if err != nil {
		return fmt.Errorf("RecordCheck: %w", err)
	}
	return nil
}

func (s *PostgresStore) GetStats(ctx context.Context, monitorID int) (MonitorStats, error) {
	aggQuery := `
	SELECT
		COUNT(*),
		COUNT(*) FILTER (WHERE is_up),
		COALESCE(ROUND(AVG(latency_ms))::INT, 0)
	FROM check_results
	WHERE monitor_id = $1
	  AND checked_at >= NOW() - INTERVAL '24 hours'`

	var totalChecks, upChecks, avgLatencyMs int
	if err := s.pool.QueryRow(ctx, aggQuery, monitorID).Scan(&totalChecks, &upChecks, &avgLatencyMs); err != nil {
		return MonitorStats{}, fmt.Errorf("GetStats aggregate: %w", err)
	}

	var uptimePct float64
	if totalChecks > 0 {
		uptimePct = math.Round((float64(upChecks)/float64(totalChecks))*10000) / 100
	}

	recentQuery := `
	SELECT id, status_code, is_up, latency_ms, error_message, checked_at
	FROM check_results
	WHERE monitor_id = $1
	ORDER BY checked_at DESC
	LIMIT 20`

	rows, err := s.pool.Query(ctx, recentQuery, monitorID)
	if err != nil {
		return MonitorStats{}, fmt.Errorf("GetStats recent: %w", err)
	}
	defer rows.Close()

	recent := make([]CheckResult, 0)
	for rows.Next() {
		var cr CheckResult
		if err := rows.Scan(
			&cr.ID,
			&cr.StatusCode,
			&cr.IsUp,
			&cr.LatencyMs,
			&cr.ErrorMessage,
			&cr.CheckedAt,
		); err != nil {
			return MonitorStats{}, fmt.Errorf("GetStats recent scan: %w", err)
		}
		recent = append(recent, cr)
	}
	if err := rows.Err(); err != nil {
		return MonitorStats{}, fmt.Errorf("GetStats recent rows: %w", err)
	}

	currentStatus := "PENDING"
	if len(recent) > 0 {
		if recent[0].IsUp {
			currentStatus = "UP"
		} else {
			currentStatus = "DOWN"
		}
	}

	return MonitorStats{
		MonitorID:        monitorID,
		CurrentStatus:    currentStatus,
		Uptime24hPercent: uptimePct,
		AvgLatencyMs:     avgLatencyMs,
		TotalChecks24h:   totalChecks,
		RecentChecks:     recent,
	}, nil
}
