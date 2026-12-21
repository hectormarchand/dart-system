package calibration

import (
	"math"
	"path/filepath"
	"testing"

	"dart-detection/internal/config"
	"dart-detection/internal/targetdetection"
	"dart-detection/internal/types"
)

func identity() [3][3]float64 {
	return [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
}

func TestStore_Project_UsesStoredHomography(t *testing.T) {
	s := &Store{}
	s.Set(Homography{
		Camera: config.CameraLeft,
		Matrix: [3][3]float64{
			{2, 0, 10},
			{0, 2, 5},
			{0, 0, 1},
		},
	})

	got, err := s.Project(config.CameraLeft, types.Point2D{X: 3, Y: 4})
	if err != nil {
		t.Fatalf("Project() error = %v", err)
	}
	want := types.BoardPoint{X: 16, Y: 13}
	if got != want {
		t.Errorf("Project() = %+v, want %+v", got, want)
	}
}

func TestStore_Project_IdentityHomographyIsNoOp(t *testing.T) {
	s := &Store{}
	s.Set(Homography{Camera: config.CameraFront, Matrix: identity()})

	p := types.Point2D{X: 42, Y: -7}
	got, err := s.Project(config.CameraFront, p)
	if err != nil {
		t.Fatalf("Project() error = %v", err)
	}
	want := types.BoardPoint{X: p.X, Y: p.Y}
	if got != want {
		t.Errorf("Project() = %+v, want %+v", got, want)
	}
}

func TestStore_Project_DividesByHomogeneousWeight(t *testing.T) {
	s := &Store{}
	s.Set(Homography{
		Camera: config.CameraLeft,
		Matrix: [3][3]float64{
			{1, 0, 0},
			{0, 1, 0},
			{0, 0, 2},
		},
	})

	got, err := s.Project(config.CameraLeft, types.Point2D{X: 4, Y: 6})
	if err != nil {
		t.Fatalf("Project() error = %v", err)
	}
	want := types.BoardPoint{X: 2, Y: 3}
	if math.Abs(got.X-want.X) > 1e-9 || math.Abs(got.Y-want.Y) > 1e-9 {
		t.Errorf("Project() = %+v, want %+v", got, want)
	}
}

func TestStore_Project_UnknownCameraReturnsError(t *testing.T) {
	s := &Store{}
	if _, err := s.Project(config.CameraRight, types.Point2D{}); err == nil {
		t.Fatalf("expected an error when projecting for a camera with no stored homography")
	}
}

func TestStore_Set_OverwritesPreviousHomography(t *testing.T) {
	s := &Store{}
	s.Set(Homography{Camera: config.CameraLeft, Matrix: identity()})
	s.Set(Homography{Camera: config.CameraLeft, Matrix: [3][3]float64{
		{1, 0, 100},
		{0, 1, 0},
		{0, 0, 1},
	}})

	got, err := s.Project(config.CameraLeft, types.Point2D{X: 0, Y: 0})
	if err != nil {
		t.Fatalf("Project() error = %v", err)
	}
	want := types.BoardPoint{X: 100, Y: 0}
	if got != want {
		t.Errorf("Project() = %+v, want %+v (Set should replace the prior homography)", got, want)
	}
}

func TestReferencePoint_UnknownLandmarkIsNotFound(t *testing.T) {
	if _, ok := ReferencePoint("not-a-real-landmark-id"); ok {
		t.Errorf("expected an unrecognized landmark id to not resolve to a reference point")
	}
}

// A planar homography needs at least 4 point correspondences; fewer than
// that is mathematically under-determined regardless of how ReferencePoint
// resolves the IDs, so this isn't a guess about Calibrate's design.
func TestCalibrate_TooFewLandmarksReturnsError(t *testing.T) {
	landmarks := []targetdetection.Landmark{
		{ID: "marker-1-corner-0", Point: types.Point2D{X: 10, Y: 10}},
		{ID: "marker-1-corner-1", Point: types.Point2D{X: 20, Y: 10}},
		{ID: "marker-1-corner-2", Point: types.Point2D{X: 20, Y: 20}},
	}
	if _, err := Calibrate(config.CameraLeft, landmarks); err == nil {
		t.Fatalf("expected an error when calibrating from fewer than 4 landmarks")
	}
}

func TestCalibrate_UnresolvableLandmarksReturnError(t *testing.T) {
	landmarks := []targetdetection.Landmark{
		{ID: "bogus-1", Point: types.Point2D{X: 0, Y: 0}},
		{ID: "bogus-2", Point: types.Point2D{X: 1, Y: 0}},
		{ID: "bogus-3", Point: types.Point2D{X: 1, Y: 1}},
		{ID: "bogus-4", Point: types.Point2D{X: 0, Y: 1}},
	}
	if _, err := Calibrate(config.CameraLeft, landmarks); err == nil {
		t.Fatalf("expected an error when no landmark id resolves via ReferencePoint")
	}
}

func TestLoad_MissingCalibrationDirReturnsError(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "does-not-exist")
	if _, err := Load(config.Config{CalibrationDir: dir}); err == nil {
		t.Fatalf("expected an error when CalibrationDir does not exist")
	}
}

func TestLoad_EmptyCalibrationDirYieldsUncalibratedStore(t *testing.T) {
	dir := t.TempDir()
	store, err := Load(config.Config{CalibrationDir: dir})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if _, err := store.Project(config.CameraLeft, types.Point2D{}); err == nil {
		t.Errorf("expected a freshly loaded store with no saved files to have no homography for any camera")
	}
}
