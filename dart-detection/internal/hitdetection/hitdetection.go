// Package hitdetection implements per-camera dart detection: differencing
// against a reference frame to find the new dart and its axis, and a state
// machine that only reports it once the scene is still again (filtering out
// hands and the dart in flight).
package hitdetection

import (
	"image"

	"dart-detection/internal/config"
	"dart-detection/internal/types"
	"gocv.io/x/gocv"
)

// diffThreshold is the grey-level change for a pixel to count as changed.
// shortcut: fixed value, make it configurable once tuned on more real images.
const diffThreshold = 30

// CameraDetector tracks hit-detection state for a single camera's frame
// stream.
type CameraDetector struct {
	camera      config.CameraID
	cfg         config.HitDetectorConfig
	state       State
	reference   gocv.Mat
	previous    gocv.Mat
	stillFrames int
}

// NewCameraDetector builds a hit detector for one camera.
func NewCameraDetector(camera config.CameraID, cfg config.HitDetectorConfig) *CameraDetector {
	return &CameraDetector{camera: camera, cfg: cfg, reference: gocv.NewMat(), previous: gocv.NewMat()}
}

// Feed processes the next frame from this camera. After motion, once the
// scene has been still for cfg.SettleFrames frames, the change against the
// reference is classified: dart-sized → CandidateHit (ok == true), too small
// → ignored (bounce-out, noise), too big → new reference (darts removed).
func (d *CameraDetector) Feed(frame types.Frame) (hit types.CandidateHit, ok bool) {
	if d.reference.Empty() {
		d.ResetBackground(frame)
		return hit, false
	}

	gray := toGray(frame.Mat)
	moving := changedArea(d.previous, gray) >= d.cfg.MinBlobArea
	d.previous.Close()
	d.previous = gray

	if moving {
		d.state, d.stillFrames = StateMotion, 0
		return hit, false
	}
	if d.state != StateMotion {
		return hit, false
	}
	d.stillFrames++
	if d.stillFrames < d.cfg.SettleFrames {
		return hit, false
	}

	axis, area := DetectDart(d.reference, gray, d.cfg)
	switch {
	case area < d.cfg.MinBlobArea:
		d.state = StateIdle
	case area > d.cfg.MaxBlobArea:
		d.ResetBackground(frame)
	default:
		d.state = StateSettled
		return types.CandidateHit{Camera: d.camera, Axis: axis, Timestamp: frame.Timestamp}, true
	}
	return hit, false
}

// ResetBackground makes frame the new reference, e.g. after a confirmed hit
// so the dart now in the board is not detected again.
func (d *CameraDetector) ResetBackground(frame types.Frame) {
	d.reference.Close()
	d.previous.Close()
	d.reference = toGray(frame.Mat)
	d.previous = d.reference.Clone()
	d.state, d.stillFrames = StateIdle, 0
}

// State returns the detector's current state, mainly for debugging/UI.
func (d *CameraDetector) State() State {
	return d.state
}

// DetectDart returns the axis of what changed between reference and current
// (BGR or grayscale images of the same size, current aligned onto reference
// first) and the changed area in pixels. The axis is in reference's pixels.
// The axis is only meaningful when the area is within cfg's blob bounds.
func DetectDart(reference, current gocv.Mat, cfg config.HitDetectorConfig) (axis types.Line, area float64) {
	aligned := Align(reference, current)
	defer aligned.Close()
	mask := DiffMask(reference, aligned)
	defer mask.Close()
	area = float64(gocv.CountNonZero(mask))
	if area < cfg.MinBlobArea || area > cfg.MaxBlobArea {
		return axis, area
	}

	nonZero := gocv.NewMat()
	defer nonZero.Close()
	gocv.FindNonZero(mask, &nonZero)
	points := gocv.NewPointVectorFromMat(nonZero)
	defer points.Close()

	// shortcut: fits the whole changed area (flight and the dart's shadow included),
	// isolate the barrel once real images show a biased axis.
	line := gocv.NewMat()
	defer line.Close()
	gocv.FitLine(points, &line, gocv.DistL2, 0, 0.01, 0.01)
	axis = types.Line{
		Dir:   types.Point2D{X: float64(line.GetFloatAt(0, 0)), Y: float64(line.GetFloatAt(1, 0))},
		Point: types.Point2D{X: float64(line.GetFloatAt(2, 0)), Y: float64(line.GetFloatAt(3, 0))},
	}
	return axis, area
}

// DiffMask returns the binary mask of pixels that differ between two aligned
// images, with isolated noisy pixels removed.
// Exported for debug output.
func DiffMask(reference, current gocv.Mat) gocv.Mat {
	ref, cur := toGray(reference), toGray(current)
	defer ref.Close()
	defer cur.Close()

	// A pixel only counts as changed if it is outside the range of the reference
	// within ±alignSlack px: an alignment off by a pixel or two then doesn't
	// outline every wire and number, while the much wider dart still shows.
	kernel := gocv.GetStructuringElement(gocv.MorphRect, image.Pt(2*alignSlack+1, 2*alignSlack+1))
	defer kernel.Close()
	low, high := gocv.NewMat(), gocv.NewMat()
	defer low.Close()
	defer high.Close()
	gocv.Erode(ref, &low, kernel)
	gocv.Dilate(ref, &high, kernel)

	brighter, darker := gocv.NewMat(), gocv.NewMat()
	defer brighter.Close()
	defer darker.Close()
	gocv.Subtract(cur, high, &brighter) // saturates at 0
	gocv.Subtract(low, cur, &darker)
	mask := gocv.NewMat()
	gocv.Add(brighter, darker, &mask) // at most one of them is non-zero
	return cleanMask(mask, diffThreshold)
}

// alignSlack is how far, in pixels, Align may be off.
const alignSlack = 2

func diffMask(refGray, curGray gocv.Mat) gocv.Mat {
	mask := gocv.NewMat()
	gocv.AbsDiff(refGray, curGray, &mask)
	return cleanMask(mask, diffThreshold)
}

// cleanMask thresholds a grey-level difference and removes isolated pixels.
func cleanMask(mask gocv.Mat, threshold float32) gocv.Mat {
	gocv.Threshold(mask, &mask, threshold, 255, gocv.ThresholdBinary)
	kernel := gocv.GetStructuringElement(gocv.MorphRect, image.Pt(3, 3))
	defer kernel.Close()
	gocv.MorphologyEx(mask, &mask, gocv.MorphOpen, kernel)
	return mask
}

func changedArea(a, b gocv.Mat) float64 {
	mask := diffMask(a, b)
	defer mask.Close()
	return float64(gocv.CountNonZero(mask))
}

func toGray(m gocv.Mat) gocv.Mat {
	if m.Channels() == 1 {
		return m.Clone()
	}
	gray := gocv.NewMat()
	gocv.CvtColor(m, &gray, gocv.ColorBGRToGray)
	return gray
}
