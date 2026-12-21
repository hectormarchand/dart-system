package camera

import (
	"context"
	"errors"
	"testing"
	"time"

	"dart-detection/internal/config"
	"dart-detection/internal/types"
)

// fakeCamera is a test double for Camera. NewManager's own device-opening
// strategy (real v4l2 device vs. dev-mode test image) isn't specified
// anywhere, so these tests build a Manager directly around fakes instead
// of going through NewManager.
type fakeCamera struct {
	id       config.CameraID
	frames   []types.Frame
	closeErr error
	closed   bool
}

func (f *fakeCamera) ID() config.CameraID { return f.id }
func (f *fakeCamera) Open() error         { return nil }
func (f *fakeCamera) Close() error        { f.closed = true; return f.closeErr }

func (f *fakeCamera) Read(ctx context.Context) (types.Frame, error) {
	if len(f.frames) == 0 {
		<-ctx.Done()
		return types.Frame{}, ctx.Err()
	}
	frame := f.frames[0]
	f.frames = f.frames[1:]
	return frame, nil
}

func TestManager_Frames_MergesAllCameras(t *testing.T) {
	left := &fakeCamera{id: config.CameraLeft, frames: []types.Frame{{Camera: config.CameraLeft}}}
	right := &fakeCamera{id: config.CameraRight, frames: []types.Frame{{Camera: config.CameraRight}}}

	m := &Manager{cameras: map[config.CameraID]Camera{
		config.CameraLeft:  left,
		config.CameraRight: right,
	}}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	ch := m.Frames(ctx)

	got := map[config.CameraID]bool{}
	timeout := time.After(2 * time.Second)
	for len(got) < 2 {
		select {
		case f, ok := <-ch:
			if !ok {
				t.Fatalf("channel closed early, only got frames from %v", got)
			}
			got[f.Camera] = true
		case <-timeout:
			t.Fatalf("timed out waiting for frames from all cameras, got %v", got)
		}
	}
}

func TestManager_Close_ClosesEveryCamera(t *testing.T) {
	left := &fakeCamera{id: config.CameraLeft}
	right := &fakeCamera{id: config.CameraRight}

	m := &Manager{cameras: map[config.CameraID]Camera{
		config.CameraLeft:  left,
		config.CameraRight: right,
	}}

	if err := m.Close(); err != nil {
		t.Fatalf("Close() error = %v, want nil", err)
	}
	if !left.closed || !right.closed {
		t.Errorf("expected Close() to close every managed camera, got left.closed=%v right.closed=%v", left.closed, right.closed)
	}
}

func TestManager_Close_AggregatesErrorsButClosesAll(t *testing.T) {
	boom := errors.New("boom")
	left := &fakeCamera{id: config.CameraLeft, closeErr: boom}
	right := &fakeCamera{id: config.CameraRight}

	m := &Manager{cameras: map[config.CameraID]Camera{
		config.CameraLeft:  left,
		config.CameraRight: right,
	}}

	if err := m.Close(); err == nil {
		t.Fatalf("expected Close() to report the underlying camera's error")
	}
	if !right.closed {
		t.Errorf("expected Close() to still close every camera even if one fails")
	}
}
