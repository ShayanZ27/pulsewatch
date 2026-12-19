package scheduler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ShayanZ27/pulsewatch/internal/alert"
	"github.com/ShayanZ27/pulsewatch/internal/monitor"
)

func TestProberCheck(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("healthy"))
		case "/fail":
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))
		case "/slow":
			select {
			case <-time.After(500 * time.Millisecond):
				w.WriteHeader(http.StatusOK)
			case <-r.Context().Done():
			}
		}
	}))
	defer srv.Close()

	prober := NewProber()

	t.Run("200 OK is UP", func(t *testing.T) {
		res := prober.Check(context.Background(), monitor.Monitor{
			ID:        1,
			URL:       srv.URL + "/ok",
			TimeoutMs: 2000,
		})
		if !res.IsUp || res.StatusCode != http.StatusOK || res.ErrorMessage != "" {
			t.Fatalf("unexpected result: %+v", res)
		}
	})

	t.Run("500 Internal Server Error is DOWN", func(t *testing.T) {
		res := prober.Check(context.Background(), monitor.Monitor{
			ID:        2,
			URL:       srv.URL + "/fail",
			TimeoutMs: 2000,
		})
		if res.IsUp || res.StatusCode != http.StatusInternalServerError || res.ErrorMessage == "" {
			t.Fatalf("unexpected result: %+v", res)
		}
	})

	t.Run("slow endpoint times out cleanly", func(t *testing.T) {
		res := prober.Check(context.Background(), monitor.Monitor{
			ID:        3,
			URL:       srv.URL + "/slow",
			TimeoutMs: 100,
		})
		if res.IsUp || res.StatusCode != 0 || res.ErrorMessage == "" {
			t.Fatalf("expected timeout failure, got: %+v", res)
		}
	})

	t.Run("cancelled parent context aborts immediately", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		res := prober.Check(ctx, monitor.Monitor{
			ID:        4,
			URL:       srv.URL + "/ok",
			TimeoutMs: 2000,
		})
		if res.IsUp || res.ErrorMessage == "" {
			t.Fatalf("expected cancelled error, got: %+v", res)
		}
	})
}

type mockCheckStore struct {
	mu      sync.Mutex
	active  []monitor.Monitor
	results []monitor.CheckResult
}

func (m *mockCheckStore) ListActive(ctx context.Context) ([]monitor.Monitor, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]monitor.Monitor, len(m.active))
	copy(out, m.active)
	return out, nil
}

func (m *mockCheckStore) RecordCheck(ctx context.Context, result monitor.CheckResult) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.results = append(m.results, result)
	return nil
}

func (m *mockCheckStore) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.results)
}

type mockNotifier struct {
	mu     sync.Mutex
	alerts []alert.AlertPayload
	notify chan struct{}
}

func (n *mockNotifier) Send(ctx context.Context, webhookURL string, payload alert.AlertPayload) error {
	n.mu.Lock()
	n.alerts = append(n.alerts, payload)
	n.mu.Unlock()
	select {
	case n.notify <- struct{}{}:
	default:
	}
	return nil
}

func TestSchedulerLifecycle_Race(t *testing.T) {
	var fail atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	store := &mockCheckStore{}
	notifier := &mockNotifier{notify: make(chan struct{}, 4)}
	sched := NewScheduler(store, NewProber(), notifier)

	m := monitor.Monitor{
		ID:          10,
		Name:        "Flapping Service",
		URL:         srv.URL,
		IntervalSec: 1,
		TimeoutMs:   1000,
		IsActive:    true,
		WebhookURL:  "https://example.com/webhook",
	}

	sched.Add(m)
	if got := sched.ActiveCount(); got != 1 {
		t.Fatalf("expected ActiveCount=1, got %d", got)
	}

	// Wait for the immediate UP check to be recorded.
	deadline := time.Now().Add(2 * time.Second)
	for store.count() < 1 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if store.count() < 1 {
		t.Fatal("expected initial check to be recorded")
	}

	// Flip target to 500 -> next 1s tick should trigger an UP -> DOWN alert.
	fail.Store(true)
	select {
	case <-notifier.notify:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for UP -> DOWN alert")
	}

	notifier.mu.Lock()
	if len(notifier.alerts) != 1 || notifier.alerts[0].Previous != "UP" || notifier.alerts[0].Status != "DOWN" {
		t.Fatalf("unexpected alerts: %+v", notifier.alerts)
	}
	notifier.mu.Unlock()

	// Exercise Restart, Remove, and Stop under -race.
	sched.Restart(m)
	sched.Remove(m.ID)
	if got := sched.ActiveCount(); got != 0 {
		t.Fatalf("expected ActiveCount=0 after Remove, got %d", got)
	}
	sched.Stop()
}
