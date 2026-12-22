// Package hitsender delivers confirmed DartHitEvents and the cameras'
// calibration status to dart-backend over HTTP, retrying transient failures
// so a backend restart doesn't lose a hit.
package hitsender

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"dart-detection/internal/config"
	"dart-detection/internal/types"
)

const (
	attempts       = 3
	retryDelay     = 200 * time.Millisecond
	requestTimeout = 2 * time.Second
)

// Sender posts to dart-backend's POST /api/dart-hit and POST /api/calibration.
type Sender struct {
	backendURL string
	client     *http.Client
}

// New builds a Sender targeting the configured backend URL.
func New(cfg config.Config) *Sender {
	return &Sender{backendURL: cfg.BackendURL, client: &http.Client{Timeout: requestTimeout}}
}

// Send posts the hit position ({x, y} mm, the backend computes the score),
// retrying network errors and 5xx responses.
func (s *Sender) Send(ctx context.Context, event types.DartHitEvent) error {
	return s.postWithRetries(ctx, "/api/dart-hit", event.Position)
}

// SendCalibration posts which cameras are calibrated, with the same retries.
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
