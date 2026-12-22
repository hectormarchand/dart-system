package hitsender

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"dart-detection/internal/config"
	"dart-detection/internal/types"
)

func newSenderTo(url string) *Sender {
	return New(config.Config{BackendURL: url})
}

func TestSend_PostsBoardPositionToDartHitEndpoint(t *testing.T) {
	var gotPath, gotMethod string
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotMethod = r.URL.Path, r.Method
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decoding request body: %v", err)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	err := newSenderTo(srv.URL).Send(context.Background(), types.DartHitEvent{
		Position:  types.BoardPoint{X: 12.5, Y: -3},
		Timestamp: time.Now(),
	})
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if gotMethod != http.MethodPost || gotPath != "/api/dart-hit" {
		t.Errorf("request = %s %s, want POST /api/dart-hit", gotMethod, gotPath)
	}
	// Only the position: the score is computed by the backend.
	if len(got) != 2 || got["x"] != 12.5 || got["y"] != -3.0 {
		t.Errorf("body = %v, want {x: 12.5, y: -3}", got)
	}
}

func TestSend_RetriesTransientFailures(t *testing.T) {
	var attempts int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&attempts, 1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	s := newSenderTo(srv.URL)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := s.Send(ctx, types.DartHitEvent{Position: types.BoardPoint{X: 1, Y: 1}, Timestamp: time.Now()})
	if err != nil {
		t.Fatalf("Send() error = %v, want nil after retrying the transient failure", err)
	}
	if got := atomic.LoadInt32(&attempts); got < 2 {
		t.Errorf("server received %d attempt(s), want at least 2 (a retry after the first 503)", got)
	}
}

func TestSend_DoesNotRetryClientErrors(t *testing.T) {
	var attempts int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&attempts, 1)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer srv.Close()

	s := newSenderTo(srv.URL)
	err := s.Send(context.Background(), types.DartHitEvent{Position: types.BoardPoint{X: 1, Y: 1}, Timestamp: time.Now()})
	if err == nil {
		t.Fatalf("expected Send() to report an error for a persistent 400 response")
	}
	if got := atomic.LoadInt32(&attempts); got != 1 {
		t.Errorf("server received %d attempt(s), want exactly 1 (client errors should not be retried)", got)
	}
}

func TestSend_ContextCancellationAborts(t *testing.T) {
	block := make(chan struct{})
	defer close(block)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-block
	}))
	defer srv.Close()

	s := newSenderTo(srv.URL)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := s.Send(ctx, types.DartHitEvent{Position: types.BoardPoint{X: 1, Y: 1}, Timestamp: time.Now()})
	if err == nil {
		t.Fatalf("expected Send() to return an error for an already-cancelled context")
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
