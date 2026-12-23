// Package config centralizes environment-driven configuration for the
// detection pipeline (backend URL, camera device paths, dev mode, tuning
// thresholds for the detector state machine).
package config

import (
	"image"
	"os"
)

// CameraID identifies one of the fixed camera positions around the board.
type CameraID string

const (
	CameraLeft  CameraID = "left"
	CameraTop   CameraID = "top"
	CameraRight CameraID = "right"
)

// Config holds all runtime configuration for the detection pipeline.
type Config struct {
	// Dev enables local dev mode (e.g. reading from a static test image
	// instead of live camera devices, debug windows, verbose logging).
	Dev bool

	// BackendURL is the dart-backend base URL hits are POSTed to.
	BackendURL string

	// CameraDevices maps each camera to its video device path.
	CameraDevices map[CameraID]string

	// Capture is the size and frame rate requested from every camera.
	Capture CaptureConfig

	// StreamAddr is where the MJPEG camera streams are served (GET /stream/{camera}).
	StreamAddr string

	// TwentyDirection is, per camera, the image direction of the 20 segment
	// from the board centre (fixed by how the camera is mounted).
	TwentyDirection map[CameraID]image.Point

	// Hit detector tuning.
	HitDetector HitDetectorConfig
}

// CaptureConfig is the video format requested from the cameras; a camera that
// can't do it delivers its closest mode, and FPS is also enforced in software.
type CaptureConfig struct {
	Width, Height int
	FPS           float64
}

// HitDetectorConfig holds the tunable thresholds for the per-camera
// motion/settle state machine used by hitdetection.
type HitDetectorConfig struct {
	// MinBlobArea / MaxBlobArea bound the plausible size of a dart impact.
	MinBlobArea float64
	MaxBlobArea float64

	// SettleFrames is how many consecutive stable frames are required
	// before a candidate blob is considered a confirmed hit.
	SettleFrames int

	// AggregationWindowMs is the max time window across cameras within
	// which candidate hits are considered the same physical event.
	AggregationWindowMs int
}

// Load reads configuration from environment variables, falling back to
// sane defaults.
func Load() Config {
	return Config{
		Dev:        os.Getenv("DEV") == "true",
		BackendURL: getEnv("BACKEND_URL", "http://localhost:3000"),
		CameraDevices: map[CameraID]string{
			CameraLeft:  "/dev/video-dart-left",
			CameraTop:   "/dev/video-dart-top",
			CameraRight: "/dev/video-dart-right",
		},
		// Lowest rate that still looks like video, to spare the Pi's CPU.
		Capture:    CaptureConfig{Width: 800, Height: 600, FPS: 23},
		StreamAddr: getEnv("STREAM_ADDR", ":8080"),
		TwentyDirection: map[CameraID]image.Point{
			// The side cameras see two red doubles almost symmetric about the horizontal;
			// the 20 is the one ~10-20° below it, so point there, not straight sideways.
			CameraLeft:  image.Pt(6, 1),  // right, ~10° down
			CameraTop:   image.Pt(0, -1), // straight up
			CameraRight: image.Pt(-3, 1), // left, ~18° down
		},
		// shortcut: thresholds guessed for 640x480 frames, tune them on real images.
		HitDetector: HitDetectorConfig{
			MinBlobArea:         150,
			MaxBlobArea:         20000,
			SettleFrames:        5,
			AggregationWindowMs: 300,
		},
	}
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
