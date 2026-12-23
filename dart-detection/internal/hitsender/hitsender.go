// Package hitsender delivers confirmed DartHitEvents and the cameras'
// calibration status to dart-backend over HTTP, retrying transient failures
// so a backend restart doesn't lose a hit.
package hitsender

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"dart-detection/internal/config"
	"dart-detection/internal/types"
)

const (
	attempts       = 3
	retryDelay     = 200 * time.Millisecond
	maxRetryDelay  = 5 * time.Second
	requestTimeout = 2 * time.Second

	// maxHitAge drops a hit the backend couldn't take in time: once the turn
	// has moved on, scoring it would be wrong.
	maxHitAge = 30 * time.Second
	// queueSize holds hits while the backend is down (one every few seconds).
	queueSize = 64
)

// Sender posts to dart-backend's POST /api/dart-hit and POST /api/calibration.
type Sender struct {
	backendURL string
	client     *http.Client

	// session tells this run's hit IDs from a previous run's, whose counter
	// also started at 1.
	session string
	next    int // only used by Queue's caller, one goroutine
	hits    chan hit
}

// hit is the POST /api/dart-hit body: the backend computes the score from the
// position and ignores an ID it has already scored, so a retry can't count a
// dart twice.
type hit struct {
	ID string `json:"id"`
	types.BoardPoint
	timestamp time.Time
}

// New builds a Sender targeting the configured backend URL.
func New(cfg config.Config) *Sender {
	session := make([]byte, 4)
	_, _ = rand.Read(session) // never fails on Linux
	return &Sender{
		backendURL: cfg.BackendURL,
		client:     &http.Client{Timeout: requestTimeout},
		session:    hex.EncodeToString(session),
		hits:       make(chan hit, queueSize),
	}
}

// Queue hands a hit to Run without blocking the caller (the frame loop).
func (s *Sender) Queue(event types.DartHitEvent) {
	s.next++
	h := hit{ID: fmt.Sprintf("%s-%d", s.session, s.next), BoardPoint: event.Position, timestamp: event.Timestamp}
	select {
	case s.hits <- h:
	default:
		log.Printf("hitsender: queue full, hit %s at %+v dropped", h.ID, event.Position)
	}
}

// Run posts queued hits one at a time, in order, until ctx is cancelled.
func (s *Sender) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case h := <-s.hits:
			s.deliver(ctx, h)
		}
	}
}

// deliver retries h, with a growing delay, until the backend takes or refuses
// it (4xx), it gets older than maxHitAge, or ctx is cancelled.
func (s *Sender) deliver(ctx context.Context, h hit) {
	body, err := json.Marshal(h)
	if err != nil {
		log.Printf("hitsender: encoding hit %s: %v", h.ID, err)
		return
	}
	delay := retryDelay
	for {
		retry, err := s.post(ctx, "/api/dart-hit", body)
		switch {
		case err == nil:
			return
		case !retry:
			log.Printf("hitsender: hit %s at %+v dropped: %v", h.ID, h.BoardPoint, err)
			return
		case time.Since(h.timestamp)+delay > maxHitAge:
			log.Printf("hitsender: hit %s at %+v dropped after %s: %v", h.ID, h.BoardPoint, maxHitAge, err)
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		delay = min(2*delay, maxRetryDelay)
	}
}

// SendCalibration posts which cameras are calibrated, retrying network errors
// and 5xx a few times (a newer status replaces it anyway).
func (s *Sender) SendCalibration(ctx context.Context, status types.CalibrationStatus) error {
	return s.postWithRetries(ctx, "/api/calibration", status)
}

func (s *Sender) postWithRetries(ctx context.Context, path string, v any) error {
	body, err := json.Marshal(v)
	if err != nil {
		return err
	}
	for attempt := 1; ; attempt++ {
		retry, err := s.post(ctx, path, body)
		if !retry || attempt == attempts {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(retryDelay):
		}
	}
}

// post sends one request and reports whether a failure is worth retrying.
func (s *Sender) post(ctx context.Context, path string, body []byte) (retry bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.backendURL+path, bytes.NewReader(body))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return ctx.Err() == nil, err
	}
	resp.Body.Close()

	if resp.StatusCode >= 300 {
		return resp.StatusCode >= 500, fmt.Errorf("backend answered %s", resp.Status)
	}
	return false, nil
}
