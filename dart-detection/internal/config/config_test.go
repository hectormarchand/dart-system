package config

import "testing"

// Env var names/conventions below (DEV, BACKEND_URL) mirror dart-detection-old
// (the C++ predecessor, see dart-detection-old/src/main.cpp and
// camera_streaming.cpp) and docker/rasp/docker-compose.yml. Anything not
// grounded in that existing convention (e.g. CalibrationDir, per-camera
// tuning) is intentionally left untested here.

func TestLoad_DevDefaultsFalse(t *testing.T) {
	cfg := Load()
	if cfg.Dev {
		t.Errorf("Dev = true, want false when DEV is unset")
	}
}

func TestLoad_DevEnvVar(t *testing.T) {
	tests := []struct {
		value string
		want  bool
	}{
		{"true", true},
		{"false", false},
		{"", false},
		{"garbage", false},
	}
	for _, tt := range tests {
		t.Run("DEV="+tt.value, func(t *testing.T) {
			t.Setenv("DEV", tt.value)
			cfg := Load()
			if cfg.Dev != tt.want {
				t.Errorf("Dev = %v, want %v for DEV=%q", cfg.Dev, tt.want, tt.value)
			}
		})
	}
}

func TestLoad_BackendURLEnvVar(t *testing.T) {
	t.Setenv("BACKEND_URL", "http://backend:3000")
	cfg := Load()
	if cfg.BackendURL != "http://backend:3000" {
		t.Errorf("BackendURL = %q, want %q", cfg.BackendURL, "http://backend:3000")
	}
}

// The pipeline (see pipeline.New) iterates cfg.CameraDevices to build a
// target/hit detector per entry, so for the system to detect anything out
// of the box, Load's defaults must cover all three fixed camera positions.
func TestLoad_CameraDevicesCoverAllThreeCameras(t *testing.T) {
	cfg := Load()
	for _, id := range []CameraID{CameraLeft, CameraFront, CameraRight} {
		if _, ok := cfg.CameraDevices[id]; !ok {
			t.Errorf("CameraDevices missing an entry for camera %q", id)
		}
	}
}
