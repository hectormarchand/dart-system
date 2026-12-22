// Package calibration computes, from one image of the board, the homography
// that maps a camera's pixels onto the board plane.
package calibration

import (
	"fmt"
	"image"
	"math"

	"dart-detection/internal/config"
	"dart-detection/internal/targetdetection"
	"dart-detection/internal/types"
	"gocv.io/x/gocv"
)

const doubleOuterRadius = 170 // mm

// WireBoardPoints are where the 20 wires meet the outer edge of the double
// ring, in the order targetdetection.Wires returns them: 20|1 first, then
// clockwise.
var WireBoardPoints = wireBoardPoints(doubleOuterRadius)

// wireBoardPoints are the 20 wires at radius r mm, 20|1 first, then clockwise.
func wireBoardPoints(r float64) []types.BoardPoint {
	points := make([]types.BoardPoint, 20)
	for k := range points {
		rad := (81 - 18*float64(k)) * math.Pi / 180
		points[k] = types.BoardPoint{X: r * math.Cos(rad), Y: r * math.Sin(rad)}
	}
	return points
}

// Homography represents the planar transform from one camera's pixel
// space to board space.
type Homography struct {
	Camera config.CameraID
	Matrix [3][3]float64
	// ErrorMm is the RMS distance, on the board, between the points the
	// homography was computed from and where it maps their pixels.
	ErrorMm float64
}

// maxErrorMm rejects a calibration whose points don't agree (a dart or a hand
// hiding part of the board, a wrong 20).
const maxErrorMm = 3

// Store holds the homography of every calibrated camera.
type Store struct {
	homographies map[config.CameraID]Homography
}

// CalibrateFromImage finds the board and its wires in img (BGR) and returns
// the camera's homography. twenty is the image direction of the 20 segment
// (see config.TwentyDirection).
func CalibrateFromImage(camera config.CameraID, img gocv.Mat, twenty image.Point) (Homography, error) {
	ellipse, err := targetdetection.Detect(img)
	if err != nil {
		return Homography{}, fmt.Errorf("camera %s: %w", camera, err)
	}
	wires, err := targetdetection.Wires(img, ellipse, twenty)
	if err != nil {
		return Homography{}, fmt.Errorf("camera %s: %w", camera, err)
	}
	h, err := Calibrate(camera, wires, WireBoardPoints)
	if err != nil {
		return Homography{}, err
	}

	// Points on one circle pin the edge but not the inside, and the outer edge is
	// blurry: refine with the wires across the middle of the double and treble
	// rings, plus the bull, found in board space through the current guess.
	for range 2 {
		toImage := h.toImage()
		var pixels []types.Point2D
		var board []types.BoardPoint
		for _, ring := range [][2]float64{{162, 170}, {99, 107}} {
			w, err := targetdetection.RingWires(img, toImage, ring[0], ring[1])
			if err != nil {
				return Homography{}, fmt.Errorf("camera %s: ring %v mm: %w", camera, ring, err)
			}
			pixels = append(pixels, w...)
			board = append(board, wireBoardPoints((ring[0]+ring[1])/2)...)
		}
		bull, err := targetdetection.Bull(img, toImage)
		if err != nil {
			return Homography{}, fmt.Errorf("camera %s: %w", camera, err)
		}
		pixels, board = append(pixels, bull), append(board, types.BoardPoint{})

		if h, err = Calibrate(camera, pixels, board); err != nil {
			return Homography{}, err
		}
	}
	if h.ErrorMm > maxErrorMm {
		return Homography{}, fmt.Errorf("camera %s: calibration points disagree by %.1f mm RMS (max %d)", camera, h.ErrorMm, maxErrorMm)
	}
	return h, nil
}

// toImage returns the inverse mapping, board mm → pixel.
func (h Homography) toImage() func(types.BoardPoint) types.Point2D {
	m := h.Matrix
	// Adjugate of m: the inverse up to scale, which the homogeneous division cancels.
	inv := [3][3]float64{
		{m[1][1]*m[2][2] - m[1][2]*m[2][1], m[0][2]*m[2][1] - m[0][1]*m[2][2], m[0][1]*m[1][2] - m[0][2]*m[1][1]},
		{m[1][2]*m[2][0] - m[1][0]*m[2][2], m[0][0]*m[2][2] - m[0][2]*m[2][0], m[0][2]*m[1][0] - m[0][0]*m[1][2]},
		{m[1][0]*m[2][1] - m[1][1]*m[2][0], m[0][1]*m[2][0] - m[0][0]*m[2][1], m[0][0]*m[1][1] - m[0][1]*m[1][0]},
	}
	return func(p types.BoardPoint) types.Point2D {
		w := inv[2][0]*p.X + inv[2][1]*p.Y + inv[2][2]
		return types.Point2D{
			X: (inv[0][0]*p.X + inv[0][1]*p.Y + inv[0][2]) / w,
			Y: (inv[1][0]*p.X + inv[1][1]*p.Y + inv[1][2]) / w,
		}
	}
}

// Set stores (or replaces) the homography for its camera.
func (s *Store) Set(h Homography) {
	if s.homographies == nil {
		s.homographies = make(map[config.CameraID]Homography)
	}
	s.homographies[h.Camera] = h
}

// Has reports whether the camera is calibrated.
func (s *Store) Has(camera config.CameraID) bool {
	_, ok := s.homographies[camera]
	return ok
}

// Project maps a pixel-space point from the given camera onto board space.
func (s *Store) Project(camera config.CameraID, p types.Point2D) (types.BoardPoint, error) {
	h, ok := s.homographies[camera]
	if !ok {
		return types.BoardPoint{}, fmt.Errorf("camera %s is not calibrated", camera)
	}
	m := h.Matrix
	w := m[2][0]*p.X + m[2][1]*p.Y + m[2][2]
	if math.Abs(w) < 1e-12 {
		return types.BoardPoint{}, fmt.Errorf("point %+v projects to infinity for camera %s", p, camera)
	}
	return types.BoardPoint{
		X: (m[0][0]*p.X + m[0][1]*p.Y + m[0][2]) / w,
		Y: (m[1][0]*p.X + m[1][1]*p.Y + m[1][2]) / w,
	}, nil
}

// Calibrate computes the least-squares homography mapping each pixel to the
// board point of the same index (at least 4).
func Calibrate(camera config.CameraID, pixels []types.Point2D, board []types.BoardPoint) (Homography, error) {
	if len(pixels) < 4 || len(pixels) != len(board) {
		return Homography{}, fmt.Errorf("camera %s: need the same number (>= 4) of pixels and board points, got %d and %d", camera, len(pixels), len(board))
	}
	src := gocv.NewMatWithSize(len(pixels), 2, gocv.MatTypeCV32F)
	defer src.Close()
	dst := gocv.NewMatWithSize(len(board), 2, gocv.MatTypeCV32F)
	defer dst.Close()
	for i := range pixels {
		src.SetFloatAt(i, 0, float32(pixels[i].X))
		src.SetFloatAt(i, 1, float32(pixels[i].Y))
		dst.SetFloatAt(i, 0, float32(board[i].X))
		dst.SetFloatAt(i, 1, float32(board[i].Y))
	}
	mask := gocv.NewMat()
	defer mask.Close()

	m := gocv.FindHomography(src, &dst, gocv.HomographyMethodAllPoints, 3, &mask, 2000, 0.995)
	defer m.Close()
	if m.Empty() {
		return Homography{}, fmt.Errorf("camera %s: cannot compute homography from %v", camera, pixels)
	}

	h := Homography{Camera: camera}
	for r := 0; r < 3; r++ {
		for c := 0; c < 3; c++ {
			h.Matrix[r][c] = m.GetDoubleAt(r, c)
		}
	}
	if det := determinant(h.Matrix); math.IsNaN(det) || math.Abs(det) < 1e-12 {
		return Homography{}, fmt.Errorf("camera %s: points %v are degenerate (collinear or duplicated)", camera, pixels)
	}

	s := &Store{}
	s.Set(h)
	var sum float64
	for i := range pixels {
		p, err := s.Project(camera, pixels[i])
		if err != nil {
			return Homography{}, err
		}
		sum += (p.X-board[i].X)*(p.X-board[i].X) + (p.Y-board[i].Y)*(p.Y-board[i].Y)
	}
	h.ErrorMm = math.Sqrt(sum / float64(len(pixels)))
	return h, nil
}

func determinant(m [3][3]float64) float64 {
	return m[0][0]*(m[1][1]*m[2][2]-m[1][2]*m[2][1]) -
		m[0][1]*(m[1][0]*m[2][2]-m[1][2]*m[2][0]) +
		m[0][2]*(m[1][0]*m[2][1]-m[1][1]*m[2][0])
}
