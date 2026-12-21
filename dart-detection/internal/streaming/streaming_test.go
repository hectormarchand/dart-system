package streaming

import (
	"testing"

	"dart-detection/internal/config"
	"dart-detection/internal/types"
)

// The streaming wire protocol (HTTP MJPEG? WebSocket? something else) is
// not yet decided anywhere in the codebase, so these only pin down the
// lifecycle contract already implied by the Server doc comments, not any
// specific transport.

func TestServer_StartStop_Lifecycle(t *testing.T) {
	s := New(config.Config{})

	if err := s.Start(); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if err := s.Stop(); err != nil {
		t.Errorf("Stop() error = %v", err)
	}
}

func TestServer_Publish_BeforeStartDoesNotPanic(t *testing.T) {
	s := New(config.Config{})
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("Publish() before Start() panicked: %v", r)
		}
	}()
	s.Publish(types.Frame{Camera: config.CameraLeft})
}

func TestServer_Stop_WithoutStartDoesNotPanic(t *testing.T) {
	s := New(config.Config{})
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("Stop() without Start() panicked: %v", r)
		}
	}()
	_ = s.Stop()
}
