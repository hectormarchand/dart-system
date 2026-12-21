package triangulation

import (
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
	s.Set(calibration.Homography{Camera: config.CameraFront, Matrix: identity()})
	s.Set(calibration.Homography{Camera: config.CameraRight, Matrix: identity()})
	return s
}

func windowCfg(ms int) config.HitDetectorConfig {
	return config.HitDetectorConfig{AggregationWindowMs: ms}
}

func TestCombine_AveragesProjectedPoints(t *testing.T) {
	store := &calibration.Store{}
	store.Set(calibration.Homography{Camera: config.CameraLeft, Matrix: identity()})
	store.Set(calibration.Homography{Camera: config.CameraFront, Matrix: [3][3]float64{
		{1, 0, 10},
		{0, 1, 0},
		{0, 0, 1},
	}})

	candidates := []types.CandidateHit{
		{Camera: config.CameraLeft, Point: types.Point2D{X: 0, Y: 0}},
		{Camera: config.CameraFront, Point: types.Point2D{X: 0, Y: 0}}, // projects to (10, 0)
	}

	got, err := Combine(store, candidates)
	if err != nil {
		t.Fatalf("Combine() error = %v", err)
	}
	want := types.BoardPoint{X: 5, Y: 0}
	if got != want {
		t.Errorf("Combine() = %+v, want %+v", got, want)
	}
}

func TestCombine_EmptyCandidatesReturnsError(t *testing.T) {
	if _, err := Combine(&calibration.Store{}, nil); err == nil {
		t.Fatalf("expected an error when combining zero candidates")
	}
}

func TestCombine_UncalibratedCameraReturnsError(t *testing.T) {
	candidates := []types.CandidateHit{
		{Camera: config.CameraLeft, Point: types.Point2D{X: 1, Y: 1}},
	}
	if _, err := Combine(&calibration.Store{}, candidates); err == nil {
		t.Fatalf("expected an error when a candidate's camera has no stored homography")
	}
}

// NewAggregator's doc says a finalized event requires "enough
// corroborating cameras" (plural) within the window, so a lone report
// from a single camera should not be enough on its own.
func TestAggregator_SingleCameraDoesNotFinalize(t *testing.T) {
	agg := NewAggregator(calibratedStore(), windowCfg(200))

	_, ok := agg.Add(types.CandidateHit{
		Camera:    config.CameraLeft,
		Point:     types.Point2D{X: 1, Y: 1},
		Timestamp: time.Now(),
	})
	if ok {
		t.Fatalf("expected a lone camera report not to finalize an event")
	}
}

func TestAggregator_CorroboratingCamerasWithinWindowFinalize(t *testing.T) {
	agg := NewAggregator(calibratedStore(), windowCfg(200))
	now := time.Now()

	if _, ok := agg.Add(types.CandidateHit{Camera: config.CameraLeft, Point: types.Point2D{X: 1, Y: 1}, Timestamp: now}); ok {
		t.Fatalf("first candidate should not finalize alone")
	}

	event, ok := agg.Add(types.CandidateHit{
		Camera:    config.CameraFront,
		Point:     types.Point2D{X: 3, Y: 3},
		Timestamp: now.Add(50 * time.Millisecond),
	})
	if !ok {
		t.Fatalf("expected a second camera's corroborating report within the window to finalize an event")
	}
	want := types.BoardPoint{X: 2, Y: 2}
	if event.Position != want {
		t.Errorf("Position = %+v, want %+v", event.Position, want)
	}
}

func TestAggregator_ReportsOutsideWindowDoNotCombine(t *testing.T) {
	agg := NewAggregator(calibratedStore(), windowCfg(100))
	now := time.Now()

	agg.Add(types.CandidateHit{Camera: config.CameraLeft, Point: types.Point2D{X: 1, Y: 1}, Timestamp: now})

	_, ok := agg.Add(types.CandidateHit{
		Camera:    config.CameraFront,
		Point:     types.Point2D{X: 9, Y: 9},
		Timestamp: now.Add(500 * time.Millisecond),
	})
	if ok {
		t.Fatalf("expected reports further apart than the aggregation window not to be combined into one event")
	}
}

func TestAggregator_SameCameraReportingTwiceDoesNotSelfCorroborate(t *testing.T) {
	agg := NewAggregator(calibratedStore(), windowCfg(200))
	now := time.Now()

	agg.Add(types.CandidateHit{Camera: config.CameraLeft, Point: types.Point2D{X: 1, Y: 1}, Timestamp: now})
	_, ok := agg.Add(types.CandidateHit{
		Camera:    config.CameraLeft,
		Point:     types.Point2D{X: 2, Y: 2},
		Timestamp: now.Add(10 * time.Millisecond),
	})
	if ok {
		t.Fatalf("expected a second report from the same camera not to corroborate itself into a finalized event")
	}
}
