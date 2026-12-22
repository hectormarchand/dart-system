// Command dart-hit-faker stands in for dart-detection when no camera
// is available: it POSTs a random dart hit to dart-backend's /api/dart-hit
// on a fixed interval, so the rest of the system (scoring, SSE, frontend)
// can be exercised without physical hardware.
package main

import (
	"bytes"
	"encoding/json"
	"log"
	"math"
	"math/rand"
	"net/http"
	"os"
	"time"
)

const (
	hitInterval    = 5 * time.Second
	requestTimeout = 3 * time.Second
)

// dartHitDto mirrors dart-backend's types.DartHitDto: the impact point in mm
// from the board centre (x right, y up). The backend computes the score.
type dartHitDto struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// randomHit lands anywhere on the board, slightly beyond the double ring so
// misses happen too.
func randomHit() dartHitDto {
	r := rand.Float64() * 180
	theta := rand.Float64() * 2 * math.Pi
	return dartHitDto{X: r * math.Cos(theta), Y: r * math.Sin(theta)}
}

func main() {
	backendURL := os.Getenv("BACKEND_URL")
	if backendURL == "" {
		backendURL = "http://localhost:3000"
	}

	client := &http.Client{Timeout: requestTimeout}
	endpoint := backendURL + "/api/dart-hit"

	log.Printf("🎯 dart-hit-faker started, sending a fake hit to %s every %s", endpoint, hitInterval)

	ticker := time.NewTicker(hitInterval)
	defer ticker.Stop()

	for range ticker.C {
		sendFakeHit(client, endpoint)
	}
}

func sendFakeHit(client *http.Client, endpoint string) {
	hit := randomHit()

	body, err := json.Marshal(hit)
	if err != nil {
		log.Printf("failed to marshal fake hit: %v", err)
		return
	}

	resp, err := client.Post(endpoint, "application/json", bytes.NewReader(body))
	if err != nil {
		log.Printf("failed to send fake hit: %v", err)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		log.Printf("backend rejected fake hit (status %d): x=%.1f y=%.1f", resp.StatusCode, hit.X, hit.Y)
		return
	}

	log.Printf("sent fake hit: x=%.1f y=%.1f", hit.X, hit.Y)
}
