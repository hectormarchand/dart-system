// Package camera reads frames from the three physical cameras and merges
// them into one stream, with one capture goroutine per camera.
package camera

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"dart-detection/internal/config"
	"dart-detection/internal/types"
	"gocv.io/x/gocv"
)

// warmup lets auto exposure, white balance and focus settle on the board
// before they get locked.
const warmup = 2 * time.Second

// Camera reads frames from a single video source.
type Camera interface {
	ID() config.CameraID
	Open() error
	Close() error
	// Read returns the next available frame, blocking until one is ready
	// or the context is cancelled. The caller owns (and closes) frame.Mat.
	Read(ctx context.Context) (types.Frame, error)
}

// Manager owns the set of opened cameras and fans their frames out to
// consumers (detector, streaming).
type Manager struct {
	cameras map[config.CameraID]Camera
}

// NewManager opens every configured camera. A camera that fails to open is
// skipped (it then shows as uncalibrated); at least 2 are needed to locate a dart.
func NewManager(cfg config.Config) (*Manager, error) {
	m := &Manager{cameras: make(map[config.CameraID]Camera, len(cfg.CameraDevices))}
	for id, device := range cfg.CameraDevices {
		cam := &v4l2Camera{id: id, device: device, capture: cfg.Capture}
		if err := cam.Open(); err != nil {
			log.Printf("camera %s: %v (camera skipped)", id, err)
			continue
		}
		m.cameras[id] = cam
	}
	if len(m.cameras) < 2 {
		err := fmt.Errorf("only %d camera(s) opened, at least 2 are needed to locate a dart", len(m.cameras))
		return nil, errors.Join(err, m.Close())
	}
	return m, nil
}

// Frames returns a channel of frames merged from all managed cameras. A
// camera that fails to read stops; the channel closes once all have stopped
// or ctx is cancelled.
func (m *Manager) Frames(ctx context.Context) <-chan types.Frame {
	out := make(chan types.Frame, len(m.cameras))
	var wg sync.WaitGroup
	for _, cam := range m.cameras {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				frame, err := cam.Read(ctx)
				if err != nil {
					if ctx.Err() == nil {
						log.Printf("camera %s: %v (camera stopped)", cam.ID(), err)
					}
					return
				}
				select {
				case out <- frame:
				case <-ctx.Done():
					if frame.Mat.Ptr() != nil {
						frame.Mat.Close()
					}
					return
				}
			}
		}()
	}
	go func() {
		wg.Wait()
		close(out)
	}()
	return out
}

// Close releases all underlying camera resources.
func (m *Manager) Close() error {
	var errs []error
	for _, cam := range m.cameras {
		if err := cam.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// v4l2Camera is a USB camera read through OpenCV's V4L2 backend.
type v4l2Camera struct {
	id      config.CameraID
	device  string
	capture config.CaptureConfig

	video *gocv.VideoCapture
	// due is when the next frame may be delivered, to cap the rate at capture.FPS.
	due time.Time
}

func (c *v4l2Camera) ID() config.CameraID { return c.id }

// Open starts the capture in MJPEG (decoded by OpenCV, light on USB
// bandwidth for 3 cameras), lets auto exposure/white balance/focus settle,
// then locks them: background differencing breaks if they drift.
func (c *v4l2Camera) Open() error {
	video, err := gocv.OpenVideoCaptureWithAPI(c.device, gocv.VideoCaptureV4L2)
	if err != nil {
		return fmt.Errorf("opening %s: %w", c.device, err)
	}
	video.Set(gocv.VideoCaptureFOURCC, video.ToCodec("MJPG"))
	video.Set(gocv.VideoCaptureFrameWidth, float64(c.capture.Width))
	video.Set(gocv.VideoCaptureFrameHeight, float64(c.capture.Height))
	video.Set(gocv.VideoCaptureFPS, c.capture.FPS)
	c.video = video

	width, height := int(video.Get(gocv.VideoCaptureFrameWidth)), int(video.Get(gocv.VideoCaptureFrameHeight))
	if width != c.capture.Width || height != c.capture.Height {
		log.Printf("camera %s: %dx%d not supported, using %dx%d", c.id, c.capture.Width, c.capture.Height, width, height)
	}

	// Keep a constant frame rate even when auto exposure wants longer exposures.
	if err := setControls(c.device, control{cidExposureAutoPriority, 0}); err != nil {
		log.Printf("camera %s: %v", c.id, err)
	}
	for start := time.Now(); time.Since(start) < warmup; {
		video.Grab(1)
	}
	// shortcut: assumes the camera keeps the exposure auto mode settled on when switched to manual (UVC usually does);
	// set exposure_time_absolute explicitly if real cameras reset to their default.
	if err := setControls(c.device,
		control{cidExposureAuto, exposureManual},
		control{cidAutoWhiteBalance, 0},
		control{cidFocusAuto, 0},
	); err != nil {
		log.Printf("camera %s: locking exposure: %v", c.id, err)
	}
	log.Printf("camera %s: %s opened at %dx%d", c.id, c.device, width, height)
	return nil
}

// Read decodes the next frame, skipping (without decoding) frames that
// arrive faster than capture.FPS.
func (c *v4l2Camera) Read(ctx context.Context) (types.Frame, error) {
	interval := time.Duration(float64(time.Second) / c.capture.FPS)
	for {
		if err := ctx.Err(); err != nil {
			return types.Frame{}, err
		}
		now := time.Now()
		if now.Before(c.due) {
			c.video.Grab(1)
			continue
		}

		mat := gocv.NewMat()
		if !c.video.Read(&mat) || mat.Empty() {
			mat.Close()
			return types.Frame{}, fmt.Errorf("reading %s failed", c.device)
		}
		// After a stall, restart the schedule instead of bursting to catch up.
		if c.due.Before(now.Add(-interval)) {
			c.due = now
		}
		c.due = c.due.Add(interval)
		return types.Frame{Camera: c.id, Timestamp: time.Now(), Mat: mat}, nil
	}
}

func (c *v4l2Camera) Close() error {
	if c.video == nil {
		return nil
	}
	return c.video.Close()
}
