// Package types holds domain types shared across the detection pipeline
// packages (camera, detector, triangulation, hitsender).
package types

import (
	"time"

	"dart-detection/internal/config"
	"gocv.io/x/gocv"
)

// Point2D is a pixel-space point in a single camera's frame.
type Point2D struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// BoardPoint is a point on the board plane in mm from the centre, x to the
// right and y up, matching dart-backend's POST /api/dart-hit {x, y}.
type BoardPoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Line is the pixel-space axis of a dart: it passes through Point with
// direction Dir.
type Line struct {
	Point Point2D
	Dir   Point2D
}

// CandidateHit is a single camera's report of a settled new dart, before
// cross-camera triangulation. Its axis, projected on the board plane, passes
// through the impact point.
type CandidateHit struct {
	Camera    config.CameraID
	Axis      Line
	Timestamp time.Time
}

// DartHitEvent is the final, triangulated event describing a confirmed dart
// impact, ready to be sent to dart-backend.
type DartHitEvent struct {
	Position  BoardPoint
	Timestamp time.Time
}

// CalibrationStatus tells dart-backend which cameras are calibrated.
type CalibrationStatus struct {
	Left  bool `json:"left"`
	Top   bool `json:"top"`
	Right bool `json:"right"`
}

// Frame wraps a single decoded camera frame with its source and capture
// time.
type Frame struct {
	Camera    config.CameraID
	Timestamp time.Time
	Mat       gocv.Mat
}
