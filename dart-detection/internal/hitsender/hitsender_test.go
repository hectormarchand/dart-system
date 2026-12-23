package hitsender

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"dart-detection/internal/config"
	"dart-detection/internal/types"
)

func newSenderTo(url string) *Sender {
	return New(config.Config{BackendURL: url})
}

// backend records the hits it receives and answers with status(n) for the
// n-th request (1-based).
type backend struct {
	mu     sync.Mutex
	bodies []map[string]any
	status func(n int) int
}

func (b *backend) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	b.mu.Lock()
	b.bodies = append(b.bodies, body)
	n := len(b.bodies)
	b.mu.Unlock()
	if b.status == nil {
		w.WriteHeader(http.StatusOK)
		return
	}
	w.WriteHeader(b.status(n))
}

func (b *backend) received() []map[string]any {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]map[string]any(nil), b.bodies...)
}

// runSender starts Run on a sender to url and returns it with a stop func.
func runSender(t *testing.T, url string) (*Sender, func()) {
	t.Helper()
	s := newSenderTo(url)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	return s, func() { cancel(); <-done }
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatal("timed out")
}

func TestQueue_PostsIDAndPositionInOrder(t *testing.T) {
	b := &backend{}
	srv := httptest.NewServer(b)
	defer srv.Close()
	s, stop := runSender(t, srv.URL)
	defer stop()

	s.Queue(types.DartHitEvent{Position: types.BoardPoint{X: 12.5, Y: -3}, Timestamp: time.Now()})
	s.Queue(types.DartHitEvent{Position: types.BoardPoint{X: 1, Y: 2}, Timestamp: time.Now()})
	waitFor(t, func() bool { return len(b.received()) == 2 })

	got := b.received()
	if got[0]["x"] != 12.5 || got[0]["y"] != -3.0 || got[1]["x"] != 1.0 {
		t.Errorf("bodies = %v, want the two positions in order", got)
	}
	id0, _ := got[0]["id"].(string)
	id1, _ := got[1]["id"].(string)
	if id0 == "" || id1 == "" || id0 == id1 {
		t.Errorf("ids = %q, %q, want two distinct non-empty ids", id0, id1)
	}
	if _, ok := got[0]["points"]; ok {
		t.Errorf("body %v has points: the backend computes the score", got[0])
	}
}

func TestQueue_RetriesUntilTheBackendTakesTheHit(t *testing.T) {
	// Down for 3 requests (backend restarting), then up.
	b := &backend{status: func(n int) int {
		if n <= 3 {
			return http.StatusServiceUnavailable
		}
		return http.StatusOK
	}}
	srv := httptest.NewServer(b)
	defer srv.Close()
	s, stop := runSender(t, srv.URL)
	defer stop()

	s.Queue(types.DartHitEvent{Position: types.BoardPoint{X: 1}, Timestamp: time.Now()})
	s.Queue(types.DartHitEvent{Position: types.BoardPoint{X: 2}, Timestamp: time.Now()})
	waitFor(t, func() bool { return len(b.received()) == 5 })

	got := b.received()
	for i := 0; i < 4; i++ {
		if got[i]["id"] != got[0]["id"] {
			t.Fatalf("request %d has id %v, want the first hit retried with the same id %v", i+1, got[i]["id"], got[0]["id"])
		}
	}
	if got[4]["x"] != 2.0 {
		t.Errorf("5th request = %v, want the second hit once the first went through", got[4])
	}
}

func TestQueue_ClientErrorDropsTheHitAndGoesOn(t *testing.T) {
	b := &backend{status: func(n int) int {
		if n == 1 {
			return http.StatusBadRequest
		}
		return http.StatusOK
	}}
	srv := httptest.NewServer(b)
	defer srv.Close()
	s, stop := runSender(t, srv.URL)
	defer stop()

	s.Queue(types.DartHitEvent{Position: types.BoardPoint{X: 1}, Timestamp: time.Now()})
	s.Queue(types.DartHitEvent{Position: types.BoardPoint{X: 2}, Timestamp: time.Now()})
	waitFor(t, func() bool { return len(b.received()) == 2 })
	time.Sleep(3 * retryDelay)

	if got := b.received(); len(got) != 2 || got[1]["x"] != 2.0 {
		t.Errorf("requests = %v, want the refused hit sent once, then the next one", got)
	}
}

func TestQueue_DropsAHitTooOldToScore(t *testing.T) {
	b := &backend{status: func(int) int { return http.StatusServiceUnavailable }}
	srv := httptest.NewServer(b)
	defer srv.Close()
	s, stop := runSender(t, srv.URL)
	defer stop()

	s.Queue(types.DartHitEvent{Position: types.BoardPoint{X: 1}, Timestamp: time.Now().Add(-maxHitAge)})
	waitFor(t, func() bool { return len(b.received()) == 1 })
	time.Sleep(3 * retryDelay)

	if got := len(b.received()); got != 1 {
		t.Errorf("%d requests, want 1: a hit older than %s is not retried", got, maxHitAge)
	}
}

func TestQueue_FullQueueDoesNotBlock(t *testing.T) {
	s := newSenderTo("http://127.0.0.1:0") // Run not started: nothing drains the queue
	done := make(chan struct{})
	go func() {
		for i := 0; i < queueSize+5; i++ {
			s.Queue(types.DartHitEvent{Timestamp: time.Now()})
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Queue blocked on a full queue")
	}
}

func TestSendCalibration_PostsStatusToCalibrationEndpoint(t *testing.T) {
	var gotPath string
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decoding request body: %v", err)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	err := newSenderTo(srv.URL).SendCalibration(context.Background(), types.CalibrationStatus{Left: true, Right: true})
	if err != nil {
		t.Fatalf("SendCalibration() error = %v", err)
	}
	if gotPath != "/api/calibration" {
		t.Errorf("path = %s, want /api/calibration", gotPath)
	}
	if got["left"] != true || got["top"] != false || got["right"] != true {
		t.Errorf("body = %v, want {left: true, top: false, right: true}", got)
	}
}
