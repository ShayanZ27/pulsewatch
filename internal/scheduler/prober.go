package scheduler

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/ShayanZ27/pulsewatch/internal/monitor"
)

const (
	defaultProbeTimeout = 5 * time.Second
	maxDrainBodyBytes   = 4096
)

type Prober struct {
	client *http.Client
}

func NewProber() *Prober {
	transport := &http.Transport{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 10,
		IdleConnTimeout:     90 * time.Second,
		TLSHandshakeTimeout: 5 * time.Second,
	}

	return &Prober{
		client: &http.Client{
			Transport: transport,
		},
	}
}

func NewProberWithClient(client *http.Client) *Prober {
	return &Prober{client: client}
}

func (p *Prober) Check(ctx context.Context, m monitor.Monitor) monitor.CheckResult {
	timeout := time.Duration(m.TimeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = defaultProbeTimeout
	}

	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, m.URL, nil)
	if err != nil {
		return monitor.CheckResult{
			MonitorID:    m.ID,
			StatusCode:   0,
			IsUp:         false,
			LatencyMs:    0,
			ErrorMessage: err.Error(),
			CheckedAt:    time.Now().UTC(),
		}
	}
	req.Header.Set("User-Agent", "PulseWatch/1.0")

	start := time.Now()
	resp, err := p.client.Do(req)
	latencyMs := int(time.Since(start).Milliseconds())
	checkedAt := time.Now().UTC()

	if err != nil {
		return monitor.CheckResult{
			MonitorID:    m.ID,
			StatusCode:   0,
			IsUp:         false,
			LatencyMs:    latencyMs,
			ErrorMessage: err.Error(),
			CheckedAt:    checkedAt,
		}
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxDrainBodyBytes))
		_ = resp.Body.Close()
	}()

	isUp := resp.StatusCode >= http.StatusOK && resp.StatusCode < http.StatusBadRequest
	errMsg := ""
	if !isUp {
		errMsg = fmt.Sprintf("unexpected status code: %d", resp.StatusCode)
	}

	return monitor.CheckResult{
		MonitorID:    m.ID,
		StatusCode:   resp.StatusCode,
		IsUp:         isUp,
		LatencyMs:    latencyMs,
		ErrorMessage: errMsg,
		CheckedAt:    checkedAt,
	}
}
