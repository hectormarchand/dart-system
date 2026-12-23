// Package targetdetection finds the dartboard in a camera image from its
// red/green double ring, without markers.
package targetdetection

import (
	"errors"
	"fmt"
	"image"
	"math"

	"dart-detection/internal/types"
	"gocv.io/x/gocv"
)

// chromaThreshold is how far from neutral (Lab a*, 8-bit units) a pixel must be
// to count as red or green.
const chromaThreshold = 15

// minRingLength rejects images whose longest red/green contour is too short to
// be the board (relative to width + height).
const minRingLength = 0.5

// Detect returns the ellipse fitted on the outer edge of the double ring
// (radius 170 mm on the board) in a BGR image.
func Detect(img gocv.Mat) (gocv.RotatedRect, error) {
	mask := RingMask(img)
	defer mask.Close()

	contours := gocv.FindContours(mask, gocv.RetrievalExternal, gocv.ChainApproxNone)
	defer contours.Close()

	// The longest contour, not the biggest area: on washed-out photos the rings
	// break into open arcs that enclose nothing, and half the double is still
	// longer than the whole treble.
	best, bestLength := -1, 0.0
	for i := 0; i < contours.Size(); i++ {
		if length := gocv.ArcLength(contours.At(i), true); length > bestLength {
			best, bestLength = i, length
		}
	}
	if best < 0 || bestLength < minRingLength*float64(img.Rows()+img.Cols()) {
		return gocv.RotatedRect{}, errors.New("no dartboard found")
	}

	// The double ring is broken by wires and thins out with perspective, so the
	// biggest blob is only an arc and its contour mixes both edges: use it as a
	// first guess, then fit on the outer edge found along rays.
	ellipse := gocv.FitEllipse(contours.At(best))
	// On washed-out photos the double falls apart and the treble is the biggest
	// blob: if a coloured ring circles it where the double would be, scale up.
	if ringCoverage(mask, scaled(ellipse, 166.0/107)) > 0.4 {
		ellipse = scaled(ellipse, 170.0/107)
	}
	for range 3 {
		points := outerEdge(mask, ellipse)
		if len(points) < 20 {
			return gocv.RotatedRect{}, errors.New("dartboard edge not found")
		}
		ellipse = fit(points)
		ellipse = fit(inliers(points, ellipse))
	}
	return ellipse, nil
}

// outerEdge walks rays from the ellipse centre and keeps, on each ray, the
// outer end of the first ring run met past 80% of the ellipse radius (the
// treble ring is at ~60%).
func outerEdge(mask gocv.Mat, e gocv.RotatedRect) []image.Point {
	var points []image.Point
	for deg := 0; deg < 360; deg++ {
		dx, dy := math.Cos(float64(deg)*math.Pi/180), math.Sin(float64(deg)*math.Pi/180)
		r := radius(e, dx, dy)
		found, cut := false, false
		var last image.Point
		for t := 0.8 * r; t < 1.3*r; t++ {
			x, y := e.Center.X+int(t*dx), e.Center.Y+int(t*dy)
			if x < 0 || y < 0 || x >= mask.Cols() || y >= mask.Rows() {
				cut = found // the run reaches the image border: not the real edge
				break
			}
			if mask.GetUCharAt(y, x) > 0 {
				found, last = true, image.Pt(x, y)
			} else if found {
				break
			}
		}
		if found && !cut {
			points = append(points, last)
		}
	}
	return points
}

// ringCoverage is the share of rays from the ellipse centre whose point on e
// is in mask.
func ringCoverage(mask gocv.Mat, e gocv.RotatedRect) float64 {
	hits := 0
	for deg := 0; deg < 360; deg++ {
		dx, dy := math.Cos(float64(deg)*math.Pi/180), math.Sin(float64(deg)*math.Pi/180)
		r := radius(e, dx, dy)
		x, y := e.Center.X+int(r*dx), e.Center.Y+int(r*dy)
		if x >= 0 && y >= 0 && x < mask.Cols() && y < mask.Rows() && mask.GetUCharAt(y, x) > 0 {
			hits++
		}
	}
	return float64(hits) / 360
}

func scaled(e gocv.RotatedRect, k float64) gocv.RotatedRect {
	e.Width, e.Height = int(float64(e.Width)*k), int(float64(e.Height)*k)
	return e
}

// inliers drops edge points more than 3% off the ellipse (logo letters touching
// the ring, wire hooks).
func inliers(points []image.Point, e gocv.RotatedRect) []image.Point {
	var kept []image.Point
	for _, p := range points {
		dx, dy := float64(p.X-e.Center.X), float64(p.Y-e.Center.Y)
		d := math.Hypot(dx, dy)
		if d > 0 && math.Abs(d/radius(e, dx/d, dy/d)-1) < 0.03 {
			kept = append(kept, p)
		}
	}
	if len(kept) < 20 {
		return points
	}
	return kept
}

// radius is the distance from the ellipse centre to its edge along the unit direction (dx, dy).
func radius(e gocv.RotatedRect, dx, dy float64) float64 {
	a, b := float64(e.Width)/2, float64(e.Height)/2
	cos, sin := math.Cos(e.Angle*math.Pi/180), math.Sin(e.Angle*math.Pi/180)
	u, v := dx*cos+dy*sin, -dx*sin+dy*cos
	return 1 / math.Sqrt(u*u/(a*a)+v*v/(b*b))
}

func fit(points []image.Point) gocv.RotatedRect {
	pv := gocv.NewPointVectorFromPoints(points)
	defer pv.Close()
	return gocv.FitEllipse(pv)
}

// RingMask keeps the saturated red and green pixels (rings, bull) and closes
// the gaps left by the wires, so the double ring becomes one blob.
func RingMask(img gocv.Mat) gocv.Mat {
	redMask, greenMask := colorMasks(img)
	defer greenMask.Close()
	gocv.BitwiseOr(redMask, greenMask, &redMask)

	kernel := gocv.GetStructuringElement(gocv.MorphEllipse, image.Pt(15, 15))
	defer kernel.Close()
	gocv.MorphologyEx(redMask, &redMask, gocv.MorphClose, kernel)
	return redMask
}

const (
	none = iota
	red
	green
)

// raySamples is the angular resolution used to walk around the double ring.
const raySamples = 1440

type run struct {
	color      int
	start, end int // sample indices, end >= start, may exceed raySamples
}

// Wires returns the 20 points where the wires meet the outer edge of the
// double ring, starting with the 20|1 wire and going clockwise on the board.
// twenty is the image direction of the 20 segment from the board centre: it
// depends only on how the camera is mounted (e.g. (0, -1) when 20 is at the
// top of the image).
func Wires(img gocv.Mat, e gocv.RotatedRect, twenty image.Point) ([]types.Point2D, error) {
	labels := doubleRingColors(img, e)
	runs, err := doubleSegments(labels)
	if err != nil {
		return nil, err
	}

	// Pick the red segment furthest in the twenty direction.
	best, bestScore := -1, math.Inf(-1)
	for i, r := range runs {
		if r.color != red {
			continue
		}
		dx, dy := sampleDir((r.start + r.end) / 2)
		if s := dx*float64(twenty.X) + dy*float64(twenty.Y); s > bestScore {
			best, bestScore = i, s
		}
	}

	// Samples go clockwise on screen, so the 20|1 wire ends the 20 segment.
	// shortcut: assumes a non-mirrored image, add a per-camera flag if a camera mirrors.
	wires := make([]types.Point2D, 0, 20)
	for k := range 20 {
		a, b := runs[(best+k)%20], runs[(best+k+1)%20]
		next := b.start
		if next < a.end {
			next += raySamples
		}
		dx, dy := sampleDir((a.end + next) / 2)
		r := radius(e, dx, dy)
		wires = append(wires, types.Point2D{X: float64(e.Center.X) + r*dx, Y: float64(e.Center.Y) + r*dy})
	}
	return wires, nil
}

// doubleRingColors labels each ray around the ellipse with the colour of the
// double ring it crosses at the outer edge (the double is 8 of 170 mm).
func doubleRingColors(img gocv.Mat, e gocv.RotatedRect) []int {
	return rayColors(img, func(i int) []image.Point {
		dx, dy := sampleDir(i)
		r := radius(e, dx, dy)
		// Every pixel from 7% inside to 1% outside the edge: the double is only a few px
		// thick where perspective squeezes the board.
		var ray []image.Point
		for t := 0.93 * r; t <= 1.01*r; t++ {
			ray = append(ray, image.Pt(e.Center.X+int(t*dx), e.Center.Y+int(t*dy)))
		}
		return ray
	})
}

// rayColors labels each of the raySamples rays (lists of pixels) red, green
// or none, by majority over its pixels (2 at least).
func rayColors(img gocv.Mat, ray func(i int) []image.Point) []int {
	redMask, greenMask := colorMasks(img)
	defer redMask.Close()
	defer greenMask.Close()

	labels := make([]int, raySamples)
	for i := range labels {
		var reds, greens int
		for _, p := range ray(i) {
			if p.X < 0 || p.Y < 0 || p.X >= img.Cols() || p.Y >= img.Rows() {
				continue
			}
			if redMask.GetUCharAt(p.Y, p.X) > 0 {
				reds++
			} else if greenMask.GetUCharAt(p.Y, p.X) > 0 {
				greens++
			}
		}
		switch {
		case reds >= 1 && reds >= greens:
			labels[i] = red
		case greens >= 1:
			labels[i] = green
		}
	}
	return labels
}

// colorMasks splits the red and green rings on Lab's a* (green-red) axis:
// black, white, cream and wires stay near neutral whatever the lighting, while
// hue/saturation thresholds broke on dim or washed-out photos.
func colorMasks(img gocv.Mat) (redMask, greenMask gocv.Mat) {
	lab := gocv.NewMat()
	defer lab.Close()
	gocv.CvtColor(img, &lab, gocv.ColorBGRToLab)
	channels := gocv.Split(lab)
	defer func() {
		for _, c := range channels {
			c.Close()
		}
	}()
	a := channels[1] // 128 = neutral

	redMask, greenMask = gocv.NewMat(), gocv.NewMat()
	gocv.Threshold(a, &redMask, 128+chromaThreshold, 255, gocv.ThresholdBinary)
	gocv.Threshold(a, &greenMask, 128-chromaThreshold, 255, gocv.ThresholdBinaryInv)
	return redMask, greenMask
}

// RingWires finds the 20 wires across a coloured ring (double: 162-170 mm,
// treble: 99-107 mm) by sampling it in board space through toImage, a
// first-guess board mm → pixel mapping. It returns where the wires cross the
// ring's middle circle, 20|1 first, then clockwise.
func RingWires(img gocv.Mat, toImage func(types.BoardPoint) types.Point2D, rInner, rOuter float64) ([]types.Point2D, error) {
	// Sample i is at board angle 90° - i·360/raySamples: clockwise from the top of the 20.
	at := func(i int, r float64) types.Point2D {
		a := math.Pi/2 - 2*math.Pi*float64(i)/raySamples
		return toImage(types.BoardPoint{X: r * math.Cos(a), Y: r * math.Sin(a)})
	}
	labels := rayColors(img, func(i int) []image.Point {
		var ray []image.Point
		for k := 0; k <= 8; k++ {
			p := at(i, rInner+(rOuter-rInner)*float64(k)/8)
			ray = append(ray, image.Pt(int(p.X), int(p.Y)))
		}
		return ray
	})
	runs, err := doubleSegments(labels)
	if err != nil {
		return nil, err
	}

	// The 20 segment is the run around sample 0 (top of the board).
	twenty := 0
	for i, r := range runs {
		if mod(0-r.start, raySamples) <= r.end-r.start {
			twenty = i
		}
	}
	mid := (rInner + rOuter) / 2
	wires := make([]types.Point2D, 0, 20)
	for k := range 20 {
		a, b := runs[(twenty+k)%20], runs[(twenty+k+1)%20]
		next := b.start
		if next < a.end {
			next += raySamples
		}
		wires = append(wires, at((a.end+next)/2, mid))
	}
	return wires, nil
}

// Bull returns the centroid of the red inner bull, looked for within 10 mm of
// where toImage puts the board centre.
func Bull(img gocv.Mat, toImage func(types.BoardPoint) types.Point2D) (types.Point2D, error) {
	redMask, greenMask := colorMasks(img)
	defer redMask.Close()
	defer greenMask.Close()

	c := toImage(types.BoardPoint{})
	var reach float64
	for _, p := range []types.BoardPoint{{X: 10}, {X: -10}, {Y: 10}, {Y: -10}} {
		q := toImage(p)
		reach = max(reach, math.Hypot(q.X-c.X, q.Y-c.Y))
	}

	var sx, sy, n float64
	for y := int(c.Y - reach); y <= int(c.Y+reach); y++ {
		for x := int(c.X - reach); x <= int(c.X+reach); x++ {
			if x < 0 || y < 0 || x >= img.Cols() || y >= img.Rows() || math.Hypot(float64(x)-c.X, float64(y)-c.Y) > reach {
				continue
			}
			if redMask.GetUCharAt(y, x) > 0 {
				sx, sy, n = sx+float64(x), sy+float64(y), n+1
			}
		}
	}
	if n < 10 {
		return types.Point2D{}, errors.New("bull not found")
	}
	return types.Point2D{X: sx / n, Y: sy / n}, nil
}

func mod(a, n int) int { return (a%n + n) % n }

// doubleSegments turns the circular labels into the 20 alternating red/green
// double segments, ignoring wires (gaps) and specks.
func doubleSegments(labels []int) ([]run, error) {
	n := len(labels)
	offset := -1
	for i, l := range labels {
		if l == none {
			offset = i
			break
		}
	}
	if offset < 0 {
		return nil, errors.New("no wire found on the double ring")
	}

	var runs []run
	for i := offset; i < offset+n; i++ {
		l := labels[i%n]
		if l == none {
			continue
		}
		if len(runs) > 0 && runs[len(runs)-1].color == l && runs[len(runs)-1].end == i-1 {
			runs[len(runs)-1].end = i
		} else {
			runs = append(runs, run{color: l, start: i, end: i})
		}
	}

	// Drop specks (wire glints, a dart's shadow), then merge what they split.
	var merged []run
	for _, r := range runs {
		if r.end-r.start < 3 {
			continue
		}
		if len(merged) > 0 && merged[len(merged)-1].color == r.color {
			merged[len(merged)-1].end = r.end
			continue
		}
		merged = append(merged, r)
	}
	if len(merged) > 1 && merged[0].color == merged[len(merged)-1].color {
		merged[0].start = merged[len(merged)-1].start - n
		merged = merged[:len(merged)-1]
	}
	if len(merged) != 20 {
		return nil, fmt.Errorf("found %d double segments, want 20", len(merged))
	}
	return merged, nil
}

// sampleDir is the unit direction of sample i; angles grow clockwise on screen (y down).
func sampleDir(i int) (float64, float64) {
	a := 2 * math.Pi * float64(i) / raySamples
	return math.Cos(a), math.Sin(a)
}
