package streaming

import (
	"bufio"
	"bytes"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"dart-detection/internal/config"
	"dart-detection/internal/types"
	"gocv.io/x/gocv"
)

func testConfig() config.Config {
	return config.Config{
		StreamAddr:    "127.0.0.1:0",
		CameraDevices: map[config.CameraID]string{config.CameraLeft: "", config.CameraTop: ""},
	}
}

func TestServer_StartStop_Lifecycle(t *testing.T) {
	s := New(testConfig())

	if err := s.Start(); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if err := s.Stop(); err != nil {
		t.Errorf("Stop() error = %v", err)
	}
}

func TestServer_Publish_BeforeStartDoesNotPanic(t *testing.T) {
	s := New(testConfig())
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("Publish() before Start() panicked: %v", r)
		}
	}()
	s.Publish(types.Frame{Camera: config.CameraLeft})
}

func TestServer_Stop_WithoutStartDoesNotPanic(t *testing.T) {
	s := New(testConfig())
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("Stop() without Start() panicked: %v", r)
		}
	}()
	_ = s.Stop()
}

func TestServer_StreamsPublishedFramesAsMJPEG(t *testing.T) {
	s := New(testConfig())
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	defer s.Stop()

	resp, err := http.Get("http://" + s.listener.Addr().String() + "/stream/top")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "multipart/x-mixed-replace") {
		t.Fatalf("Content-Type = %q, want multipart/x-mixed-replace", ct)
	}

	frame := gocv.NewMatWithSize(60, 80, gocv.MatTypeCV8UC3)
	defer frame.Close()
	// The handler subscribes once its headers are out: publish until a part arrives.
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		for {
			select {
			case <-stop:
				return
			case <-time.After(20 * time.Millisecond):
				s.Publish(types.Frame{Camera: config.CameraTop, Mat: frame})
			}
		}
	}()

	body := bufio.NewReader(resp.Body)
	part := make([]byte, 512)
	if _, err := io.ReadAtLeast(body, part, 100); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(part, []byte("--frame\r\nContent-Type: image/jpeg")) || !bytes.Contains(part, []byte{0xFF, 0xD8}) {
		t.Errorf("first part = %q, want a JPEG part", part[:60])
	}
}

func TestServer_UnknownCameraIs404(t *testing.T) {
	s := New(testConfig())
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	defer s.Stop()

	resp, err := http.Get("http://" + s.listener.Addr().String() + "/stream/front")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("status %d, want 404", resp.StatusCode)
	}
}
