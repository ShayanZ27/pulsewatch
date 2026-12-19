package monitor

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/ShayanZ27/pulsewatch/internal/auth"
)

type mockStore struct {
	mu       sync.Mutex
	nextID   int
	monitors map[int]Monitor
	stats    map[int]MonitorStats
}

func newMockStore() *mockStore {
	return &mockStore{
		nextID:   1,
		monitors: make(map[int]Monitor),
		stats:    make(map[int]MonitorStats),
	}
}

func (s *mockStore) InitSchema(ctx context.Context) error { return nil }

func (s *mockStore) Create(ctx context.Context, m Monitor) (Monitor, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m.ID = s.nextID
	s.nextID++
	m.CreatedAt = time.Now().UTC()
	s.monitors[m.ID] = m
	return m, nil
}

func (s *mockStore) ListByUser(ctx context.Context, userID int) ([]MonitorSummary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	res := make([]MonitorSummary, 0)
	for _, m := range s.monitors {
		if m.UserID == userID {
			res = append(res, MonitorSummary{Monitor: m})
		}
	}
	return res, nil
}

func (s *mockStore) ListActive(ctx context.Context) ([]Monitor, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	res := make([]Monitor, 0)
	for _, m := range s.monitors {
		if m.IsActive {
			res = append(res, m)
		}
	}
	return res, nil
}

func (s *mockStore) GetByID(ctx context.Context, id int) (Monitor, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.monitors[id]
	if !ok {
		return Monitor{}, ErrNotFound
	}
	return m, nil
}

func (s *mockStore) Update(ctx context.Context, m Monitor) (Monitor, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.monitors[m.ID]; !ok {
		return Monitor{}, ErrNotFound
	}
	s.monitors[m.ID] = m
	return m, nil
}

func (s *mockStore) Delete(ctx context.Context, id int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.monitors[id]; !ok {
		return ErrNotFound
	}
	delete(s.monitors, id)
	return nil
}

func (s *mockStore) RecordCheck(ctx context.Context, result CheckResult) error { return nil }

func (s *mockStore) GetStats(ctx context.Context, monitorID int) (MonitorStats, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st, ok := s.stats[monitorID]; ok {
		return st, nil
	}
	return MonitorStats{
		MonitorID:     monitorID,
		CurrentStatus: "PENDING",
		RecentChecks:  []CheckResult{},
	}, nil
}

type mockScheduler struct {
	mu        sync.Mutex
	added     []int
	restarted []int
	removed   []int
}

func (m *mockScheduler) Add(mon Monitor) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.added = append(m.added, mon.ID)
}

func (m *mockScheduler) Restart(mon Monitor) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.restarted = append(m.restarted, mon.ID)
}

func (m *mockScheduler) Remove(monitorID int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.removed = append(m.removed, monitorID)
}

func setupTestRouter(store MonitorStore, sched MonitorScheduler, secret string) http.Handler {
	h := NewHandler(store, sched)
	mux := http.NewServeMux()
	protect := auth.Authenticate(secret)

	mux.Handle("POST /monitors", protect(http.HandlerFunc(h.Create)))
	mux.Handle("GET /monitors", protect(http.HandlerFunc(h.List)))
	mux.Handle("GET /monitors/{id}", protect(http.HandlerFunc(h.Get)))
	mux.Handle("PATCH /monitors/{id}", protect(http.HandlerFunc(h.Update)))
	mux.Handle("DELETE /monitors/{id}", protect(http.HandlerFunc(h.Delete)))
	mux.Handle("GET /monitors/{id}/stats", protect(http.HandlerFunc(h.Stats)))

	return mux
}

func mustToken(t *testing.T, secret string, userID int) string {
	t.Helper()
	tok, err := auth.GenerateToken(secret, auth.User{ID: userID, Role: "user"})
	if err != nil {
		t.Fatalf("GenerateToken failed: %v", err)
	}
	return tok
}

func TestMonitorHandlers_AuthAndValidation(t *testing.T) {
	const secret = "handler-test-secret"
	store := newMockStore()
	sched := &mockScheduler{}
	router := setupTestRouter(store, sched, secret)
	aliceToken := mustToken(t, secret, 1)

	t.Run("unauthenticated request returns 401", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/monitors", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("got %d, want 401", rec.Code)
		}
	})

	validationCases := []struct {
		name string
		body string
	}{
		{"invalid scheme", `{"name":"FTP","url":"ftp://example.com"}`},
		{"interval too low", `{"name":"Fast","url":"https://example.com","interval_sec":5}`},
		{"timeout too high", `{"name":"Slow","url":"https://example.com","timeout_ms":99999}`},
		{"missing name", `{"name":"   ","url":"https://example.com"}`},
		{"unknown field", `{"name":"Bad","url":"https://example.com","extra":123}`},
	}

	for _, tc := range validationCases {
		t.Run("validation "+tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/monitors", bytes.NewBufferString(tc.body))
			req.Header.Set("Authorization", "Bearer "+aliceToken)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("got %d, want 400 (body=%s)", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestMonitorHandlers_CRUDAndOwnership(t *testing.T) {
	const secret = "handler-crud-secret"
	store := newMockStore()
	sched := &mockScheduler{}
	router := setupTestRouter(store, sched, secret)

	aliceToken := mustToken(t, secret, 1)
	bobToken := mustToken(t, secret, 2)

	// 1. Alice creates a monitor
	createBody := `{"name":"Google","url":"https://google.com","interval_sec":15,"timeout_ms":3000}`
	req := httptest.NewRequest(http.MethodPost, "/monitors", bytes.NewBufferString(createBody))
	req.Header.Set("Authorization", "Bearer "+aliceToken)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("Create: got %d, want 201 (body=%s)", rec.Code, rec.Body.String())
	}
	if len(sched.added) != 1 || sched.added[0] != 1 {
		t.Fatalf("expected scheduler.Add(1), got %v", sched.added)
	}

	// 2. Bob's list is empty (user isolation)
	req = httptest.NewRequest(http.MethodGet, "/monitors", nil)
	req.Header.Set("Authorization", "Bearer "+bobToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("Bob List: got %d, want 200", rec.Code)
	}
	var listResp struct {
		Success bool             `json:"success"`
		Data    []MonitorSummary `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode listResp: %v", err)
	}
	if len(listResp.Data) != 0 {
		t.Fatalf("expected 0 monitors for Bob, got %d", len(listResp.Data))
	}

	// 3. Bob cannot GET, PATCH, DELETE, or view stats of Alice's monitor (403 Forbidden)
	for _, tc := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/monitors/1", ""},
		{http.MethodPatch, "/monitors/1", `{"name":"Hijacked"}`},
		{http.MethodDelete, "/monitors/1", ""},
		{http.MethodGet, "/monitors/1/stats", ""},
	} {
		req = httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(tc.body))
		req.Header.Set("Authorization", "Bearer "+bobToken)
		rec = httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("Bob %s %s: got %d, want 403", tc.method, tc.path, rec.Code)
		}
	}

	// 4. Alice pauses her monitor via partial PATCH
	req = httptest.NewRequest(http.MethodPatch, "/monitors/1", bytes.NewBufferString(`{"is_active":false}`))
	req.Header.Set("Authorization", "Bearer "+aliceToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("Alice PATCH: got %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}
	var patchResp struct {
		Data Monitor `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &patchResp); err != nil {
		t.Fatalf("decode patchResp: %v", err)
	}
	if patchResp.Data.IsActive != false || patchResp.Data.Name != "Google" {
		t.Fatalf("unexpected patched monitor: %+v", patchResp.Data)
	}
	if len(sched.restarted) != 1 || sched.restarted[0] != 1 {
		t.Fatalf("expected scheduler.Restart(1), got %v", sched.restarted)
	}

	// 5. Alice fetches stats
	req = httptest.NewRequest(http.MethodGet, "/monitors/1/stats", nil)
	req.Header.Set("Authorization", "Bearer "+aliceToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("Alice Stats: got %d, want 200", rec.Code)
	}

	// 6. Alice deletes monitor -> 204, then GET -> 404
	req = httptest.NewRequest(http.MethodDelete, "/monitors/1", nil)
	req.Header.Set("Authorization", "Bearer "+aliceToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("Alice DELETE: got %d, want 204", rec.Code)
	}
	if len(sched.removed) != 1 || sched.removed[0] != 1 {
		t.Fatalf("expected scheduler.Remove(1), got %v", sched.removed)
	}

	req = httptest.NewRequest(http.MethodGet, "/monitors/1", nil)
	req.Header.Set("Authorization", "Bearer "+aliceToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET after DELETE: got %d, want 404", rec.Code)
	}
}
