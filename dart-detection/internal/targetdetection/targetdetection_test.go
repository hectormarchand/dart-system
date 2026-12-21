package targetdetection

import (
	"fmt"
	"image"
	"testing"

	"dart-detection/internal/config"
	"dart-detection/internal/types"
	"gocv.io/x/gocv"
)

const (
	markerSidePixels = 80
	canvasMargin     = 40
)

// frameWithMarkers builds a frame containing `count` distinct ArUco
// markers on a white canvas, spaced well apart so Detect can find each of
// them. This exercises the real (already implemented) cgo detection call
// instead of mocking it.
func frameWithMarkers(count int) types.Frame {
	side := canvasMargin + count*(markerSidePixels+canvasMargin)
	if side < canvasMargin {
		side = canvasMargin
	}
	canvas := gocv.NewMatWithSize(side, side, gocv.MatTypeCV8UC1)
	canvas.SetTo(gocv.NewScalar(255, 0, 0, 0))

	for i := 0; i < count; i++ {
		marker := generateMarkerMat(i, markerSidePixels)
		x := canvasMargin + i*(markerSidePixels+canvasMargin)
		roi := canvas.Region(image.Rect(x, canvasMargin, x+markerSidePixels, canvasMargin+markerSidePixels))
		marker.CopyTo(&roi)
		roi.Close()
		marker.Close()
	}

	return types.Frame{Camera: config.CameraLeft, Mat: canvas}
}

func TestDetector_Detect_TooFewMarkersReturnsNotOK(t *testing.T) {
	d := NewDetector(config.CameraLeft)

	for _, count := range []int{0, 1, minMarkers - 1} {
		t.Run(fmt.Sprintf("%d_markers", count), func(t *testing.T) {
			frame := frameWithMarkers(count)
			defer frame.Mat.Close()

			if _, ok := d.Detect(frame); ok {
				t.Errorf("Detect() with %d markers = ok, want not ok (minMarkers = %d)", count, minMarkers)
			}
		})
	}
}

func TestDetector_Detect_LocatesMarkersAndTheirCorners(t *testing.T) {
	d := NewDetector(config.CameraLeft)
	frame := frameWithMarkers(minMarkers)
	defer frame.Mat.Close()

	landmarks, ok := d.Detect(frame)
	if !ok {
		t.Fatalf("Detect() ok = false, want true for a frame with %d markers", minMarkers)
	}

	wantCorners := minMarkers * 4
	if len(landmarks) != wantCorners {
		t.Fatalf("got %d landmarks, want %d (%d markers x 4 corners)", len(landmarks), wantCorners, minMarkers)
	}

	seenIDs := map[string]bool{}
	for _, lm := range landmarks {
		if lm.ID == "" {
			t.Errorf("landmark has an empty ID: %+v", lm)
		}
		seenIDs[lm.ID] = true
	}
	if len(seenIDs) != wantCorners {
		t.Errorf("expected %d distinct landmark IDs (one per corner), got %d", wantCorners, len(seenIDs))
	}
}

func TestDetector_Detect_MoreThanMinMarkersSucceeds(t *testing.T) {
	d := NewDetector(config.CameraRight)
	frame := frameWithMarkers(minMarkers + 2)
	defer frame.Mat.Close()

	landmarks, ok := d.Detect(frame)
	if !ok {
		t.Fatalf("Detect() ok = false, want true for a frame with more than minMarkers markers")
	}
	if want := (minMarkers + 2) * 4; len(landmarks) != want {
		t.Errorf("got %d landmarks, want %d", len(landmarks), want)
	}
}
