package hitdetection

import (
	"image"
	"image/color"
	"testing"

	"dart-detection/internal/config"
	"dart-detection/internal/types"
	"gocv.io/x/gocv"
)

func blankFrame(camera config.CameraID) types.Frame {
	return types.Frame{Camera: camera, Mat: gocv.NewMatWithSize(200, 200, gocv.MatTypeCV8UC3)}
}

// frameWithBlob simulates a settled dart impact: a filled square large
// enough to fall within detectorCfg's blob-area bounds.
func frameWithBlob(camera config.CameraID) types.Frame {
	mat := gocv.NewMatWithSize(200, 200, gocv.MatTypeCV8UC3)
	gocv.Rectangle(&mat, image.Rect(80, 80, 120, 120), color.RGBA{R: 255, G: 255, B: 255, A: 255}, -1)
	return types.Frame{Camera: camera, Mat: mat}
}

func detectorCfg() config.HitDetectorConfig {
	return config.HitDetectorConfig{
		MinBlobArea:  100,
		MaxBlobArea:  5000,
		SettleFrames: 3,
	}
}

func TestNewCameraDetector_StartsIdle(t *testing.T) {
	d := NewCameraDetector(config.CameraLeft, detectorCfg())
	if d.State() != StateIdle {
		t.Errorf("new detector state = %v, want StateIdle", d.State())
	}
}

func TestCameraDetector_NoChangeStaysIdle(t *testing.T) {
	d := NewCameraDetector(config.CameraLeft, detectorCfg())
	bg := blankFrame(config.CameraLeft)
	defer bg.Mat.Close()
	d.ResetBackground(bg)

	same := blankFrame(config.CameraLeft)
	defer same.Mat.Close()

	if _, ok := d.Feed(same); ok {
		t.Fatalf("expected no hit for a frame identical to the background")
	}
	if d.State() != StateIdle {
		t.Errorf("state = %v, want StateIdle", d.State())
	}
}

func TestCameraDetector_SettlesAfterConfiguredFrames(t *testing.T) {
	cfg := detectorCfg()
	d := NewCameraDetector(config.CameraLeft, cfg)
	bg := blankFrame(config.CameraLeft)
	defer bg.Mat.Close()
	d.ResetBackground(bg)

	var lastOK bool
	var lastHit types.CandidateHit
	for i := 0; i < cfg.SettleFrames; i++ {
		f := frameWithBlob(config.CameraLeft)
		hit, ok := d.Feed(f)
		f.Mat.Close()

		if i < cfg.SettleFrames-1 {
			if ok {
				t.Fatalf("hit reported after only %d/%d settle frames", i+1, cfg.SettleFrames)
			}
			continue
		}
		lastOK, lastHit = ok, hit
	}

	if !lastOK {
		t.Fatalf("expected a confirmed hit after %d consecutive stable frames", cfg.SettleFrames)
	}
	if lastHit.Camera != config.CameraLeft {
		t.Errorf("CandidateHit.Camera = %v, want %v", lastHit.Camera, config.CameraLeft)
	}
	if d.State() != StateSettled {
		t.Errorf("state = %v, want StateSettled", d.State())
	}
}

func TestCameraDetector_ResetBackgroundReturnsToIdle(t *testing.T) {
	cfg := detectorCfg()
	d := NewCameraDetector(config.CameraLeft, cfg)
	bg := blankFrame(config.CameraLeft)
	defer bg.Mat.Close()
	d.ResetBackground(bg)

	for i := 0; i < cfg.SettleFrames; i++ {
		f := frameWithBlob(config.CameraLeft)
		d.Feed(f)
		f.Mat.Close()
	}
	if d.State() != StateSettled {
		t.Fatalf("precondition failed: expected StateSettled before reset, got %v", d.State())
	}

	newBg := frameWithBlob(config.CameraLeft)
	defer newBg.Mat.Close()
	d.ResetBackground(newBg)

	if d.State() != StateIdle {
		t.Errorf("state after ResetBackground = %v, want StateIdle", d.State())
	}
}
