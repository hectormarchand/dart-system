package triangulation

import (
	"math"
	"testing"
	"time"

	"dart-detection/internal/calibration"
	"dart-detection/internal/config"
	"dart-detection/internal/types"
)

func identity() [3][3]float64 {
	return [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
}

func calibratedStore() *calibration.Store {
	s := &calibration.Store{}
	s.Set(calibration.Homography{Camera: config.CameraLeft, Matrix: identity()})
	s.Set(calibration.Homography{Camera: config.CameraTop, Matrix: identity()})
	s.Set(calibration.Homography{Camera: config.CameraRight, Matrix: identity()})
	return s
}

func windowCfg(ms int) config.HitDetectorConfig {
	return config.HitDetectorConfig{AggregationWindowMs: ms}
}

// axisThrough returns a candidate whose axis goes through p with the given
// direction (identity homography: pixels are board mm).
func axisThrough(camera config.CameraID, p, dir types.Point2D, at time.Time) types.CandidateHit {
	return types.CandidateHit{Camera: camera, Axis: types.Line{Point: p, Dir: dir}, Timestamp: at}
}

func near(a, b types.BoardPoint) bool {
	return math.Hypot(a.X-b.X, a.Y-b.Y) < 1e-6
}

func TestCombine_IntersectsTwoAxes(t *testing.T) {
	impact := types.Point2D{X: 30, Y: -40}
	candidates := []types.CandidateHit{
		axisThrough(config.CameraLeft, types.Point2D{X: 0, Y: -40}, types.Point2D{X: 1, Y: 0}, time.Time{}),
		axisThrough(config.CameraTop, types.Point2D{X: 30, Y: 0}, types.Point2D{X: 0, Y: 1}, time.Time{}),
	}
	got, err := Combine(calibratedStore(), candidates)
	if err != nil {
		t.Fatalf("Combine() error = %v", err)
	}
	if want := (types.BoardPoint{X: impact.X, Y: impact.Y}); !near(got, want) {
		t.Errorf("Combine() = %+v, want %+v", got, want)
	}
}

func TestCombine_ThreeAxesThroughTheSamePoint(t *testing.T) {
	candidates := []types.CandidateHit{
		axisThrough(config.CameraLeft, types.Point2D{X: -20, Y: 10}, types.Point2D{X: 1, Y: 0}, time.Time{}),
		axisThrough(config.CameraTop, types.Point2D{X: -20, Y: 10}, types.Point2D{X: 1, Y: 1}, time.Time{}),
		axisThrough(config.CameraRight, types.Point2D{X: -20, Y: 10}, types.Point2D{X: -1, Y: 3}, time.Time{}),
	}
	got, err := Combine(calibratedStore(), candidates)
	if err != nil {
		t.Fatalf("Combine() error = %v", err)
	}
	if !near(got, types.BoardPoint{X: -20, Y: 10}) {
		t.Errorf("Combine() = %+v, want (-20, 10)", got)
	}
}

func TestCombine_ParallelAxesReturnError(t *testing.T) {
	candidates := []types.CandidateHit{
		axisThrough(config.CameraLeft, types.Point2D{X: 0, Y: 0}, types.Point2D{X: 1, Y: 0}, time.Time{}),
		axisThrough(config.CameraTop, types.Point2D{X: 0, Y: 10}, types.Point2D{X: 1, Y: 0}, time.Time{}),
	}
	if _, err := Combine(calibratedStore(), candidates); err == nil {
		t.Fatalf("expected an error for parallel axes")
	}
}

func TestCombine_SingleCandidateReturnsError(t *testing.T) {
	candidates := []types.CandidateHit{axisThrough(config.CameraLeft, types.Point2D{}, types.Point2D{X: 1}, time.Time{})}
	if _, err := Combine(calibratedStore(), candidates); err == nil {
		t.Fatalf("expected an error with a single axis")
	}
}

func TestCombine_UncalibratedCameraReturnsError(t *testing.T) {
	candidates := []types.CandidateHit{
		axisThrough(config.CameraLeft, types.Point2D{}, types.Point2D{X: 1}, time.Time{}),
		axisThrough(config.CameraTop, types.Point2D{}, types.Point2D{Y: 1}, time.Time{}),
	}
	if _, err := Combine(&calibration.Store{}, candidates); err == nil {
		t.Fatalf("expected an error when a candidate's camera has no stored homography")
	}
}

func TestAggregator_FinalizesWhenAllCamerasReported(t *testing.T) {
	agg := NewAggregator(calibratedStore(), windowCfg(200), 2)
	now := time.Now()

	if _, ok := agg.Add(axisThrough(config.CameraLeft, types.Point2D{Y: 5}, types.Point2D{X: 1}, now)); ok {
		t.Fatalf("first candidate should not finalize alone")
	}
	event, ok := agg.Add(axisThrough(config.CameraTop, types.Point2D{X: 7}, types.Point2D{Y: 1}, now.Add(50*time.Millisecond)))
	if !ok {
		t.Fatalf("expected the last camera's report within the window to finalize an event")
	}
	if !near(event.Position, types.BoardPoint{X: 7, Y: 5}) {
		t.Errorf("Position = %+v, want (7, 5)", event.Position)
	}
}

func TestAggregator_SameCameraDoesNotSelfCorroborate(t *testing.T) {
	agg := NewAggregator(calibratedStore(), windowCfg(200), 2)
	now := time.Now()

	agg.Add(axisThrough(config.CameraLeft, types.Point2D{}, types.Point2D{X: 1}, now))
	if _, ok := agg.Add(axisThrough(config.CameraLeft, types.Point2D{}, types.Point2D{Y: 1}, now.Add(10*time.Millisecond))); ok {
		t.Fatalf("expected a second report from the same camera not to finalize an event")
	}
}

func TestAggregator_ReportsOutsideWindowDoNotCombine(t *testing.T) {
	agg := NewAggregator(calibratedStore(), windowCfg(100), 2)
	now := time.Now()

	agg.Add(axisThrough(config.CameraLeft, types.Point2D{}, types.Point2D{X: 1}, now))
	if _, ok := agg.Add(axisThrough(config.CameraTop, types.Point2D{}, types.Point2D{Y: 1}, now.Add(500*time.Millisecond))); ok {
		t.Fatalf("expected reports further apart than the window not to be combined")
	}
}

func TestAggregator_FlushUsesTwoOfThreeCamerasAfterWindow(t *testing.T) {
	agg := NewAggregator(calibratedStore(), windowCfg(100), 3)
	now := time.Now()

	agg.Add(axisThrough(config.CameraLeft, types.Point2D{Y: 5}, types.Point2D{X: 1}, now))
	agg.Add(axisThrough(config.CameraTop, types.Point2D{X: 7}, types.Point2D{Y: 1}, now))
	if _, ok := agg.Flush(now.Add(50 * time.Millisecond)); ok {
		t.Fatalf("Flush() finalized before the window passed")
	}
	event, ok := agg.Flush(now.Add(150 * time.Millisecond))
	if !ok || !near(event.Position, types.BoardPoint{X: 7, Y: 5}) {
		t.Fatalf("Flush() = %+v, %v, want (7, 5), true", event.Position, ok)
	}
}

func TestAggregator_FlushDropsLoneReport(t *testing.T) {
	agg := NewAggregator(calibratedStore(), windowCfg(100), 3)
	now := time.Now()

	agg.Add(axisThrough(config.CameraLeft, types.Point2D{}, types.Point2D{X: 1}, now))
	if _, ok := agg.Flush(now.Add(150 * time.Millisecond)); ok {
		t.Fatalf("expected a lone report not to finalize")
	}
	if _, ok := agg.Add(axisThrough(config.CameraTop, types.Point2D{}, types.Point2D{Y: 1}, now.Add(160*time.Millisecond))); ok {
		t.Fatalf("expected the dropped lone report not to combine with a later one")
	}
}
