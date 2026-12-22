// Package triangulation groups the CandidateHit reports of the cameras for
// one physical dart and intersects their axes on the board plane.
package triangulation

import (
	"errors"
	"fmt"
	"math"
	"time"

	"dart-detection/internal/calibration"
	"dart-detection/internal/config"
	"dart-detection/internal/types"
)

// Aggregator buffers CandidateHit reports and groups the ones that belong
// to the same physical dart based on config.HitDetectorConfig.AggregationWindowMs.
type Aggregator struct {
	calibration *calibration.Store
	window      time.Duration
	cameras     int

	pending []types.CandidateHit
}

// NewAggregator builds an Aggregator expecting one report per camera, out of
// cameras cameras.
func NewAggregator(store *calibration.Store, cfg config.HitDetectorConfig, cameras int) *Aggregator {
	return &Aggregator{
		calibration: store,
		window:      time.Duration(cfg.AggregationWindowMs) * time.Millisecond,
		cameras:     cameras,
	}
}

// Add registers a new candidate. It returns the event (ok == true) as soon as
// every camera has reported within the window.
func (a *Aggregator) Add(candidate types.CandidateHit) (event types.DartHitEvent, ok bool) {
	if len(a.pending) > 0 && candidate.Timestamp.Sub(a.pending[0].Timestamp) > a.window {
		a.pending = nil
	}
	for i, c := range a.pending {
		if c.Camera == candidate.Camera {
			a.pending = append(a.pending[:i], a.pending[i+1:]...)
			break
		}
	}
	a.pending = append(a.pending, candidate)

	if len(a.pending) < a.cameras {
		return event, false
	}
	return a.finalize()
}

// Flush returns the event of the pending reports once the window has passed
// with at least 2 cameras (the others did not see the dart), and drops a lone
// report. The pipeline calls it on every frame.
func (a *Aggregator) Flush(now time.Time) (event types.DartHitEvent, ok bool) {
	if len(a.pending) == 0 || now.Sub(a.pending[0].Timestamp) <= a.window {
		return event, false
	}
	if len(a.pending) < 2 {
		a.pending = nil
		return event, false
	}
	return a.finalize()
}

func (a *Aggregator) finalize() (types.DartHitEvent, bool) {
	candidates := a.pending
	a.pending = nil

	position, err := Combine(a.calibration, candidates)
	if err != nil {
		return types.DartHitEvent{}, false
	}
	return types.DartHitEvent{Position: position, Timestamp: candidates[len(candidates)-1].Timestamp}, true
}

// boardLine is a candidate axis projected on the board plane, with a unit
// normal so distances are in mm.
type boardLine struct {
	point  types.BoardPoint
	normal types.BoardPoint
}

// Combine projects each candidate's axis onto the board plane and returns
// their least-squares intersection.
// shortcut: a wrong axis (occlusion) skews the result; with 3 lines nothing says
// which one is wrong, so rejecting needs a quality score per axis (blob shape).
func Combine(store *calibration.Store, candidates []types.CandidateHit) (types.BoardPoint, error) {
	lines := make([]boardLine, 0, len(candidates))
	for _, c := range candidates {
		l, err := project(store, c)
		if err != nil {
			return types.BoardPoint{}, err
		}
		lines = append(lines, l)
	}

	if len(lines) < 2 {
		return types.BoardPoint{}, errors.New("need the axes of at least 2 cameras")
	}
	return intersect(lines)
}

func project(store *calibration.Store, c types.CandidateHit) (boardLine, error) {
	// Any two points of the pixel axis: their projections span the board-plane axis.
	a, err := store.Project(c.Camera, c.Axis.Point)
	if err != nil {
		return boardLine{}, err
	}
	b, err := store.Project(c.Camera, types.Point2D{X: c.Axis.Point.X + 50*c.Axis.Dir.X, Y: c.Axis.Point.Y + 50*c.Axis.Dir.Y})
	if err != nil {
		return boardLine{}, err
	}
	length := math.Hypot(b.X-a.X, b.Y-a.Y)
	if length < 1e-9 {
		return boardLine{}, fmt.Errorf("camera %s: axis collapses to a point on the board", c.Camera)
	}
	return boardLine{point: a, normal: types.BoardPoint{X: -(b.Y - a.Y) / length, Y: (b.X - a.X) / length}}, nil
}

// intersect solves min Σ (n·(x - p))² over all lines (2x2 normal equations).
func intersect(lines []boardLine) (types.BoardPoint, error) {
	var a11, a12, a22, b1, b2 float64
	for _, l := range lines {
		n := l.normal
		d := n.X*l.point.X + n.Y*l.point.Y
		a11 += n.X * n.X
		a12 += n.X * n.Y
		a22 += n.Y * n.Y
		b1 += n.X * d
		b2 += n.Y * d
	}
	det := a11*a22 - a12*a12
	if math.Abs(det) < 1e-6 {
		return types.BoardPoint{}, errors.New("camera axes are parallel")
	}
	return types.BoardPoint{X: (b1*a22 - b2*a12) / det, Y: (a11*b2 - a12*b1) / det}, nil
}
