package calibration

import (
	"math"
	"testing"

	"dart-detection/internal/config"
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
	s.Set(Homography{Camera: config.CameraTop, Matrix: identity()})

	p := types.Point2D{X: 42, Y: -7}
	got, err := s.Project(config.CameraTop, p)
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

// toPixel simulates a camera looking straight at the board: 2 px per mm,
// centre at (320, 240), image y pointing down.
func toPixel(p types.BoardPoint) types.Point2D {
	return types.Point2D{X: 320 + 2*p.X, Y: 240 - 2*p.Y}
}

func wirePixels() []types.Point2D {
	pixels := make([]types.Point2D, len(WireBoardPoints))
	for i, p := range WireBoardPoints {
		pixels[i] = toPixel(p)
	}
	return pixels
}

func TestCalibrate_MapsPixelsOntoBoardPlane(t *testing.T) {
	h, err := Calibrate(config.CameraLeft, wirePixels(), WireBoardPoints)
	if err != nil {
		t.Fatalf("Calibrate() error = %v", err)
	}
	s := &Store{}
	s.Set(h)

	for _, want := range []types.BoardPoint{{X: 0, Y: 0}, {X: 0, Y: 103}, {X: -50, Y: 20}} {
		got, err := s.Project(config.CameraLeft, toPixel(want))
		if err != nil {
			t.Fatalf("Project() error = %v", err)
		}
		if math.Hypot(got.X-want.X, got.Y-want.Y) > 1e-3 {
			t.Errorf("Project(%+v) = %+v, want %+v", toPixel(want), got, want)
		}
	}
}

func TestCalibrate_CollinearPointsReturnError(t *testing.T) {
	pixels := []types.Point2D{{X: 0, Y: 0}, {X: 10, Y: 10}, {X: 20, Y: 20}, {X: 30, Y: 30}}
	if _, err := Calibrate(config.CameraLeft, pixels, WireBoardPoints[:4]); err == nil {
		t.Fatalf("expected an error when the points are collinear")
	}
}

func TestCalibrate_MismatchedPointCountsReturnError(t *testing.T) {
	if _, err := Calibrate(config.CameraLeft, wirePixels()[:3], WireBoardPoints[:3]); err == nil {
		t.Fatalf("expected an error with fewer than 4 points")
	}
	if _, err := Calibrate(config.CameraLeft, wirePixels(), WireBoardPoints[:4]); err == nil {
		t.Fatalf("expected an error when pixel and board point counts differ")
	}
}

func TestHomography_ToImageInvertsProject(t *testing.T) {
	h, err := Calibrate(config.CameraLeft, wirePixels(), WireBoardPoints)
	if err != nil {
		t.Fatal(err)
	}
	want := types.BoardPoint{X: 37, Y: -81}
	if got := h.toImage()(want); math.Hypot(got.X-toPixel(want).X, got.Y-toPixel(want).Y) > 1e-3 {
		t.Errorf("toImage(%+v) = %+v, want %+v", want, got, toPixel(want))
	}
}
