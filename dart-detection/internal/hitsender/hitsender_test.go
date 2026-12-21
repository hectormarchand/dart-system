package hitsender

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"dart-detection/internal/config"
	"dart-detection/internal/types"
)

// wireDartHit mirrors dart-backend-golang's types.DartHitDto -- the actual
// wire contract of POST /api/dart-hit (see
// dart-backend-golang/internal/types and dart-hit-faker/main.go, which
// stands in for this very sender against the real backend). DartHitEvent
// only carries a board-space (x, y) Position, so Send is expected to
// convert it to this polar {r, theta, estimatedPoints} shape before
// sending.
type wireDartHit struct {
	R               float64 `json:"r"`
	Theta           float64 `json:"theta"`
	EstimatedPoints int     `json:"estimatedPoints"`
}

func newSenderTo(url string) *Sender {
	return New(config.Config{BackendURL: url})
}

func decodeBody(t *testing.T, r *http.Request) wireDartHit {
	t.Helper()
	var got wireDartHit
	if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
		t.Fatalf("decoding request body: %v", err)
	}
	return got
}

func TestSend_PostsToDartHitEndpoint(t *testing.T) {
	var gotPath, gotMethod string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotMethod = r.URL.Path, r.Method
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	s := newSenderTo(srv.URL)
	err := s.Send(context.Background(), types.DartHitEvent{
		Position:  types.BoardPoint{X: 10, Y: 0},
		Timestamp: time.Now(),
	})
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if gotMethod != http.MethodPost {
		t.Errorf("method = %q, want POST", gotMethod)
	}
	if gotPath != "/api/dart-hit" {
		t.Errorf("path = %q, want /api/dart-hit", gotPath)
	}
}

func TestSend_ConvertsPositionToPolar(t *testing.T) {
	tests := []struct {
		name      string
		pos       types.BoardPoint
		wantR     float64
		wantTheta float64
	}{
		{"on positive X axis", types.BoardPoint{X: 10, Y: 0}, 10, 0},
		{"on positive Y axis", types.BoardPoint{X: 0, Y: 10}, 10, math.Pi / 2},
		{"3-4-5 triangle", types.BoardPoint{X: 3, Y: 4}, 5, math.Atan2(4, 3)},
		{"board center", types.BoardPoint{X: 0, Y: 0}, 0, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got wireDartHit
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got = decodeBody(t, r)
				w.WriteHeader(http.StatusOK)
			}))
			defer srv.Close()

			s := newSenderTo(srv.URL)
			if err := s.Send(context.Background(), types.DartHitEvent{Position: tt.pos, Timestamp: time.Now()}); err != nil {
				t.Fatalf("Send() error = %v", err)
			}

			const eps = 1e-6
			if math.Abs(got.R-tt.wantR) > eps {
				t.Errorf("r = %v, want %v", got.R, tt.wantR)
			}
			if math.Abs(got.Theta-tt.wantTheta) > eps {
				t.Errorf("theta = %v, want %v", got.Theta, tt.wantTheta)
			}
		})
	}
}

// Official WDF steel-tip dartboard radii (mm from the board center) --
// standardized, physical constants, not a repo-specific design choice.
// Individual segment values (1-20) additionally depend on the board's
// rotational alignment in board space, a convention not yet established
// anywhere in calibration/targetdetection, so those are intentionally not
// asserted here.
const (
	bullseyeRadiusMm  = 6.35
	outerBullRadiusMm = 15.9
	boardRadiusMm     = 170.0
)

func TestSend_EstimatedPoints_OrientationIndependentCases(t *testing.T) {
	tests := []struct {
		name string
		pos  types.BoardPoint
		want int
	}{
		{"dead center is a bullseye", types.BoardPoint{X: 0, Y: 0}, 50},
		{"within the inner bull ring", types.BoardPoint{X: bullseyeRadiusMm - 1, Y: 0}, 50},
		{"within the outer bull ring", types.BoardPoint{X: outerBullRadiusMm - 1, Y: 0}, 25},
		{"beyond the board is a miss", types.BoardPoint{X: boardRadiusMm + 50, Y: 0}, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got wireDartHit
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got = decodeBody(t, r)
				w.WriteHeader(http.StatusOK)
			}))
			defer srv.Close()

			s := newSenderTo(srv.URL)
			if err := s.Send(context.Background(), types.DartHitEvent{Position: tt.pos, Timestamp: time.Now()}); err != nil {
				t.Fatalf("Send() error = %v", err)
			}
			if got.EstimatedPoints != tt.want {
				t.Errorf("estimatedPoints = %d, want %d", got.EstimatedPoints, tt.want)
			}
		})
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
