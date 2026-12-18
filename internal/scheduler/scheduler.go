package scheduler

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/ShayanZ27/pulsewatch/internal/monitor"
)

type CheckStore interface {
	ListActive(ctx context.Context) ([]monitor.Monitor, error)
	RecordCheck(ctx context.Context, result monitor.CheckResult) error
}

type Scheduler struct {
	mu         sync.RWMutex
	cancels    map[int]context.CancelFunc
	wg         sync.WaitGroup
	baseCtx    context.Context
	baseCancel context.CancelFunc
	store      CheckStore
	prober     *Prober
}

func NewScheduler(store CheckStore, prober *Prober) *Scheduler {
	baseCtx, baseCancel := context.WithCancel(context.Background())
	return &Scheduler{
		cancels:    make(map[int]context.CancelFunc),
		baseCtx:    baseCtx,
		baseCancel: baseCancel,
		store:      store,
		prober:     prober,
	}
}

func (s *Scheduler) StartAll(ctx context.Context) error {
	monitors, err := s.store.ListActive(ctx)
	if err != nil {
		return err
	}

	for _, m := range monitors {
		s.Add(m)
	}

	log.Printf("[SCHEDULER] Started %d active monitor(s)", len(monitors))
	return nil
}

func (s *Scheduler) Add(m monitor.Monitor) {
	if !m.IsActive {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.baseCtx.Err() != nil {
		return
	}

	if prevCancel, exists := s.cancels[m.ID]; exists {
		prevCancel()
	}

	workerCtx, cancel := context.WithCancel(s.baseCtx)
	s.cancels[m.ID] = cancel
	s.wg.Add(1)

	go s.runWorker(workerCtx, m)
}

func (s *Scheduler) Remove(monitorID int) {
	s.mu.Lock()
	cancel, exists := s.cancels[monitorID]
	if exists {
		cancel()
		delete(s.cancels, monitorID)
	}
	s.mu.Unlock()

	if exists {
		log.Printf("[SCHEDULER] Stopped monitor id=%d", monitorID)
	}
}

func (s *Scheduler) Restart(m monitor.Monitor) {
	s.Remove(m.ID)
	if m.IsActive {
		s.Add(m)
	}
}

func (s *Scheduler) Stop() {
	s.mu.Lock()
	s.baseCancel()
	clear(s.cancels)
	s.mu.Unlock()

	s.wg.Wait()
	log.Println("[SCHEDULER] All monitor workers stopped")
}

func (s *Scheduler) ActiveCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.cancels)
}

func (s *Scheduler) runWorker(ctx context.Context, m monitor.Monitor) {
	defer s.wg.Done()

	interval := time.Duration(m.IntervalSec) * time.Second
	if interval <= 0 {
		interval = monitor.DefaultIntervalSec * time.Second
	}

	log.Printf("[SCHEDULER] Worker started for monitor id=%d name=%q url=%s interval=%s", m.ID, m.Name, m.URL, interval)

	// Run an immediate probe so new monitors have data right away.
	s.executeCheck(ctx, m)

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			log.Printf("[SCHEDULER] Worker exited for monitor id=%d name=%q", m.ID, m.Name)
			return
		case <-ticker.C:
			s.executeCheck(ctx, m)
		}
	}
}

func (s *Scheduler) executeCheck(ctx context.Context, m monitor.Monitor) {
	if ctx.Err() != nil {
		return
	}

	result := s.prober.Check(ctx, m)

	// Don't record a cancelled probe as a real outage when the monitor is stopped or shutting down.
	if ctx.Err() != nil {
		return
	}

	saveCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if err := s.store.RecordCheck(saveCtx, result); err != nil {
		log.Printf("[SCHEDULER] Failed to record check for monitor id=%d: %v", m.ID, err)
		return
	}

	status := "UP"
	if !result.IsUp {
		status = "DOWN"
	}
	log.Printf("[SCHEDULER] monitor id=%d name=%q status=%s code=%d latency=%dms", m.ID, m.Name, status, result.StatusCode, result.LatencyMs)
}
