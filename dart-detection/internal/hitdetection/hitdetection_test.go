package hitdetection

import (
	"image"
	"image/color"
	"math"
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

	// The first frame with the blob is motion, then SettleFrames still frames.
	var lastOK bool
	var lastHit types.CandidateHit
	for i := 0; i <= cfg.SettleFrames; i++ {
		f := frameWithBlob(config.CameraLeft)
		hit, ok := d.Feed(f)
		f.Mat.Close()

		if i < cfg.SettleFrames {
			if ok {
				t.Fatalf("hit reported after only %d/%d still frames", i, cfg.SettleFrames)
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

	for i := 0; i <= cfg.SettleFrames; i++ {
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

// A dart drawn as a thick diagonal line: the detected axis must follow it.
func TestDetectDart_AxisFollowsDrawnDart(t *testing.T) {
	reference := gocv.NewMatWithSize(200, 200, gocv.MatTypeCV8UC3)
	defer reference.Close()
	current := reference.Clone()
	defer current.Close()
	gocv.Line(&current, image.Pt(50, 150), image.Pt(150, 50), color.RGBA{R: 255, G: 255, B: 255, A: 255}, 5)

	axis, area := DetectDart(reference, current, detectorCfg())
	if area < detectorCfg().MinBlobArea || area > detectorCfg().MaxBlobArea {
		t.Fatalf("area = %v, want within the blob bounds", area)
	}
	if d := distanceToLine(types.Point2D{X: 100, Y: 100}, axis); d > 1 {
		t.Errorf("axis %+v passes %.2f px from the dart centre, want < 1", axis, d)
	}
	if d := distanceToLine(types.Point2D{X: 50, Y: 150}, axis); d > 1 {
		t.Errorf("axis %+v passes %.2f px from the dart end, want < 1", axis, d)
	}
}

func TestDetectDart_NoChangeHasNoArea(t *testing.T) {
	reference := gocv.NewMatWithSize(200, 200, gocv.MatTypeCV8UC3)
	defer reference.Close()
	if _, area := DetectDart(reference, reference, detectorCfg()); area != 0 {
		t.Errorf("area = %v, want 0 for identical images", area)
	}
}

func distanceToLine(p types.Point2D, l types.Line) float64 {
	return math.Abs((p.X-l.Point.X)*l.Dir.Y-(p.Y-l.Point.Y)*l.Dir.X) / math.Hypot(l.Dir.X, l.Dir.Y)
}
