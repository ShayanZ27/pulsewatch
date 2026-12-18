package monitor

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	DefaultIntervalSec = 30
	MinIntervalSec     = 10
	DefaultTimeoutMs   = 5000
	MinTimeoutMs       = 500
	MaxTimeoutMs       = 10000
)

var ErrNotFound = errors.New("monitor not found")

type Monitor struct {
	ID          int       `json:"id"`
	UserID      int       `json:"user_id"`
	Name        string    `json:"name"`
	URL         string    `json:"url"`
	IntervalSec int       `json:"interval_sec"`
	TimeoutMs   int       `json:"timeout_ms"`
	IsActive    bool      `json:"is_active"`
	WebhookURL  string    `json:"webhook_url"`
	CreatedAt   time.Time `json:"created_at"`
}

type CheckResult struct {
	ID           int64     `json:"id"`
	MonitorID    int       `json:"monitor_id,omitempty"`
	StatusCode   int       `json:"status_code"`
	IsUp         bool      `json:"is_up"`
	LatencyMs    int       `json:"latency_ms"`
	ErrorMessage string    `json:"error_message"`
	CheckedAt    time.Time `json:"checked_at"`
}

type MonitorSummary struct {
	Monitor
	LatestIsUp      *bool      `json:"latest_is_up"`
	LatestLatencyMs *int       `json:"latest_latency_ms"`
	LatestCheckedAt *time.Time `json:"latest_checked_at"`
}

type MonitorStats struct {
	MonitorID        int           `json:"monitor_id"`
	CurrentStatus    string        `json:"current_status"`
	Uptime24hPercent float64       `json:"uptime_24h_percent"`
	AvgLatencyMs     int           `json:"avg_latency_ms"`
	TotalChecks24h   int           `json:"total_checks_24h"`
	RecentChecks     []CheckResult `json:"recent_checks"`
}

type CreateMonitorReq struct {
	Name        string `json:"name"`
	URL         string `json:"url"`
	IntervalSec int    `json:"interval_sec"`
	TimeoutMs   int    `json:"timeout_ms"`
	WebhookURL  string `json:"webhook_url"`
}

func (r CreateMonitorReq) ToMonitor(userID int) (Monitor, error) {
	intervalSec := r.IntervalSec
	if intervalSec == 0 {
		intervalSec = DefaultIntervalSec
	}
	timeoutMs := r.TimeoutMs
	if timeoutMs == 0 {
		timeoutMs = DefaultTimeoutMs
	}

	m := Monitor{
		UserID:      userID,
		Name:        strings.TrimSpace(r.Name),
		URL:         strings.TrimSpace(r.URL),
		IntervalSec: intervalSec,
		TimeoutMs:   timeoutMs,
		IsActive:    true,
		WebhookURL:  strings.TrimSpace(r.WebhookURL),
	}

	if err := ValidateMonitor(m); err != nil {
		return Monitor{}, err
	}
	return m, nil
}

type UpdateMonitorReq struct {
	Name        *string `json:"name"`
	URL         *string `json:"url"`
	IntervalSec *int    `json:"interval_sec"`
	TimeoutMs   *int    `json:"timeout_ms"`
	IsActive    *bool   `json:"is_active"`
	WebhookURL  *string `json:"webhook_url"`
}

func (r UpdateMonitorReq) ApplyTo(m Monitor) (Monitor, error) {
	if r.Name != nil {
		m.Name = strings.TrimSpace(*r.Name)
	}
	if r.URL != nil {
		m.URL = strings.TrimSpace(*r.URL)
	}
	if r.IntervalSec != nil {
		m.IntervalSec = *r.IntervalSec
	}
	if r.TimeoutMs != nil {
		m.TimeoutMs = *r.TimeoutMs
	}
	if r.IsActive != nil {
		m.IsActive = *r.IsActive
	}
	if r.WebhookURL != nil {
		m.WebhookURL = strings.TrimSpace(*r.WebhookURL)
	}

	if err := ValidateMonitor(m); err != nil {
		return Monitor{}, err
	}
	return m, nil
}

func ValidateMonitor(m Monitor) error {
	if m.Name == "" {
		return errors.New("name is required")
	}
	if err := ValidateHTTPURL(m.URL); err != nil {
		return fmt.Errorf("invalid url: %w", err)
	}
	if m.IntervalSec < MinIntervalSec {
		return fmt.Errorf("interval_sec must be at least %d", MinIntervalSec)
	}
	if m.TimeoutMs < MinTimeoutMs || m.TimeoutMs > MaxTimeoutMs {
		return fmt.Errorf("timeout_ms must be between %d and %d", MinTimeoutMs, MaxTimeoutMs)
	}
	if m.WebhookURL != "" {
		if err := ValidateHTTPURL(m.WebhookURL); err != nil {
			return fmt.Errorf("invalid webhook_url: %w", err)
		}
	}
	return nil
}

func ValidateHTTPURL(raw string) error {
	parsed, err := url.ParseRequestURI(raw)
	if err != nil {
		return errors.New("must be a valid http or https URL")
	}
	if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return errors.New("must use http or https scheme with a host")
	}
	return nil
}

type MonitorStore interface {
	InitSchema(ctx context.Context) error
	Create(ctx context.Context, m Monitor) (Monitor, error)
	ListByUser(ctx context.Context, userID int) ([]MonitorSummary, error)
	ListActive(ctx context.Context) ([]Monitor, error)
	GetByID(ctx context.Context, id int) (Monitor, error)
	Update(ctx context.Context, m Monitor) (Monitor, error)
	Delete(ctx context.Context, id int) error
	RecordCheck(ctx context.Context, result CheckResult) error
	GetStats(ctx context.Context, monitorID int) (MonitorStats, error)
}

type MonitorScheduler interface {
	Add(m Monitor)
	Remove(monitorID int)
	Restart(m Monitor)
}
