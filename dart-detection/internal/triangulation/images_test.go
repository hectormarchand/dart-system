package triangulation

import (
	"encoding/json"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"dart-detection/internal/calibration"
	"dart-detection/internal/config"
	"dart-detection/internal/hitdetection"
	"dart-detection/internal/types"
	"gocv.io/x/gocv"
)

var allCameras = []config.CameraID{config.CameraLeft, config.CameraTop, config.CameraRight}

var red = color.RGBA{R: 255, A: 255}

// expectedHit is dart-detection/<case>/expected.json, see testdata/README.md.
type expectedHit struct {
	X           float64 `json:"x"`
	Y           float64 `json:"y"`
	ToleranceMm float64 `json:"toleranceMm"`
	NoDart      bool    `json:"noDart"`
}

// TestImageCases runs calibration, dart detection and triangulation on every
// case folder of testdata/ and writes debug images into <case>/debug/.
func TestImageCases(t *testing.T) {
	cases, _ := filepath.Glob("../../testdata/dart-detection/*/expected.json")
	if len(cases) == 0 {
		t.Skip("no case in testdata/, see testdata/README.md")
	}
	cfg := config.Load()

	for _, expectedPath := range cases {
		dir := filepath.Dir(expectedPath)
		t.Run(filepath.Base(dir), func(t *testing.T) {
			var want expectedHit
			readJSON(t, expectedPath, &want)
			if err := os.MkdirAll(filepath.Join(dir, "debug"), 0o755); err != nil {
				t.Fatal(err)
			}

			store := &calibration.Store{}
			var candidates []types.CandidateHit
			for _, camera := range allCameras {
				currentPath := filepath.Join(dir, string(camera)+".png")
				if _, err := os.Stat(currentPath); err != nil {
					continue
				}
				current := readCaptureImage(t, currentPath, cfg.Capture.Width)
				defer current.Close()
				reference := readCaptureImage(t, filepath.Join(dir, string(camera)+"-reference.png"), cfg.Capture.Width)
				defer reference.Close()

				h, err := calibration.CalibrateFromImage(camera, reference, cfg.TwentyDirection[camera])
				if err != nil {
					t.Fatal(err)
				}
				store.Set(h)

				writeBoardDebug(t, filepath.Join(dir, "debug", string(camera)+"-board.png"), reference, h, false)
				aligned := hitdetection.Align(reference, current) // the calibration is the reference's
				writeBoardDebug(t, filepath.Join(dir, "debug", string(camera)+"-current-board.png"), aligned, h, true)
				aligned.Close()
				axis, area := hitdetection.DetectDart(reference, current, cfg.HitDetector)
				writeDartDebug(t, filepath.Join(dir, "debug", string(camera)+"-dart.png"), reference, current, axis)
				t.Logf("camera %s: calibration %.2f mm RMS, changed area %.0f px (dart if within [%.0f, %.0f]), axis passes %.1f mm from the expected point",
					camera, h.ErrorMm, area, cfg.HitDetector.MinBlobArea, cfg.HitDetector.MaxBlobArea, axisDistance(t, store, camera, axis, want))
				if area >= cfg.HitDetector.MinBlobArea && area <= cfg.HitDetector.MaxBlobArea {
					candidates = append(candidates, types.CandidateHit{Camera: camera, Axis: axis})
				}
			}

			if want.NoDart {
				if len(candidates) >= 2 {
					t.Errorf("%d cameras saw a dart, want none", len(candidates))
				}
				return
			}
			got, err := Combine(store, candidates)
			if err != nil {
				t.Fatalf("Combine() error = %v", err)
			}
			t.Logf("hit at (%.1f, %.1f) mm, %.1f mm from the expected point", got.X, got.Y, math.Hypot(got.X-want.X, got.Y-want.Y))
			if d := math.Hypot(got.X-want.X, got.Y-want.Y); d > want.ToleranceMm {
				t.Errorf("hit at (%.1f, %.1f) mm, want (%.1f, %.1f) ± %.1f mm (off by %.1f mm)", got.X, got.Y, want.X, want.Y, want.ToleranceMm, d)
			}
		})
	}
}

// The same chain on synthetic images, so CI covers it without real ones: each
// camera sees the board through its own homography and the dart as a line
// leaving the impact point in a different direction.
func TestSyntheticDartIsLocated(t *testing.T) {
	impact := types.BoardPoint{X: 23, Y: 97}
	cfg := config.Load().HitDetector
	views := map[config.CameraID]struct {
		scale, offsetX, offsetY float64
		dir                     types.Point2D
	}{
		config.CameraLeft:  {2, 320, 240, types.Point2D{X: 1, Y: 0.3}},
		config.CameraTop:   {1.5, 300, 260, types.Point2D{X: -0.2, Y: 1}},
		config.CameraRight: {1.8, 340, 230, types.Point2D{X: -1, Y: 0.5}},
	}

	store := &calibration.Store{}
	var candidates []types.CandidateHit
	for camera, v := range views {
		toPixel := func(p types.BoardPoint) types.Point2D {
			return types.Point2D{X: v.offsetX + v.scale*p.X, Y: v.offsetY - v.scale*p.Y}
		}
		var pixels []types.Point2D
		for _, p := range calibration.WireBoardPoints {
			pixels = append(pixels, toPixel(p))
		}
		h, err := calibration.Calibrate(camera, pixels, calibration.WireBoardPoints)
		if err != nil {
			t.Fatal(err)
		}
		store.Set(h)

		reference := gocv.NewMatWithSize(480, 640, gocv.MatTypeCV8UC3)
		defer reference.Close()
		current := reference.Clone()
		defer current.Close()
		start := toPixel(impact)
		end := types.Point2D{X: start.X + 80*v.dir.X, Y: start.Y + 80*v.dir.Y}
		gocv.Line(&current, image.Pt(int(start.X), int(start.Y)), image.Pt(int(end.X), int(end.Y)), color.RGBA{R: 200, G: 200, B: 200, A: 255}, 4)

		axis, area := hitdetection.DetectDart(reference, current, cfg)
		if area < cfg.MinBlobArea || area > cfg.MaxBlobArea {
			t.Fatalf("camera %s: area %.0f outside the dart bounds", camera, area)
		}
		candidates = append(candidates, types.CandidateHit{Camera: camera, Axis: axis})
	}

	got, err := Combine(store, candidates)
	if err != nil {
		t.Fatalf("Combine() error = %v", err)
	}
	if d := math.Hypot(got.X-impact.X, got.Y-impact.Y); d > 1.5 {
		t.Errorf("hit at %+v, want %+v (off by %.2f mm)", got, impact, d)
	}
}

// TestCalibrateOnBoardPhotos calibrates each camera from its empty-board photo:
// the 41 points found (wires across the double and treble rings, bull) must
// agree with one homography.
func TestCalibrateOnBoardPhotos(t *testing.T) {
	const dir = "../../testdata/target-detection"
	cfg := config.Load()
	if err := os.MkdirAll(filepath.Join(dir, "debug"), 0o755); err != nil {
		t.Fatal(err)
	}

	for _, camera := range allCameras {
		t.Run(string(camera), func(t *testing.T) {
			img := readImage(t, filepath.Join(dir, string(camera)+".png"))
			defer img.Close()

			h, err := calibration.CalibrateFromImage(camera, img, cfg.TwentyDirection[camera])
			if err != nil {
				t.Fatal(err)
			}
			writeBoardDebug(t, filepath.Join(dir, "debug", string(camera)+"-board.png"), img, h, false)
			t.Logf("calibration error %.2f mm RMS", h.ErrorMm)
			if h.ErrorMm > 1 {
				t.Errorf("calibration error %.2f mm RMS, want <= 1 mm", h.ErrorMm)
			}
		})
	}
}

// axisDistance is how far, on the board, the camera's projected axis passes
// from the expected hit: tells which camera is off when the intersection is.
func axisDistance(t *testing.T, store *calibration.Store, camera config.CameraID, axis types.Line, want expectedHit) float64 {
	a, errA := store.Project(camera, axis.Point)
	b, errB := store.Project(camera, types.Point2D{X: axis.Point.X + 50*axis.Dir.X, Y: axis.Point.Y + 50*axis.Dir.Y})
	if errA != nil || errB != nil || (a == b) {
		return math.NaN()
	}
	dx, dy := b.X-a.X, b.Y-a.Y
	return math.Abs(dx*(want.Y-a.Y)-dy*(want.X-a.X)) / math.Hypot(dx, dy)
}

func readJSON(t *testing.T, path string, v any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

// readCaptureImage reads a photo scaled to the cameras' capture width, so pixel
// thresholds (dart size, windows) mean what they mean on live frames.
func readCaptureImage(t *testing.T, path string, width int) gocv.Mat {
	t.Helper()
	m := readImage(t, path)
	if m.Cols() == width {
		return m
	}
	defer m.Close()
	scaled := gocv.NewMat()
	gocv.Resize(m, &scaled, image.Pt(width, m.Rows()*width/m.Cols()), 0, 0, gocv.InterpolationArea)
	return scaled
}

func readImage(t *testing.T, path string) gocv.Mat {
	t.Helper()
	m := gocv.IMRead(path, gocv.IMReadColor)
	if m.Empty() {
		t.Fatalf("cannot read image %s", path)
	}
	return m
}

// writeBoardDebug warps img to a top-down view (2 px = 1 mm, board centre in
// the middle) with the board's rings and wires drawn on top: they must line up
// with the real ones if the calibration is right. grid adds lines every 10 mm,
// labelled every 50 mm, to read a dart tip's {x, y} (it lies on the board plane,
// so the warp puts it at its true position).
func writeBoardDebug(t *testing.T, path string, img gocv.Mat, h calibration.Homography, grid bool) {
	const scale, half = 2, 200 // px per mm, mm shown on each side of the centre
	const c = scale * half
	toDebug := [3][3]float64{{scale, 0, c}, {0, -scale, c}, {0, 0, 1}} // board mm, y up → image px, y down
	m := gocv.NewMatWithSize(3, 3, gocv.MatTypeCV64F)
	defer m.Close()
	for r := 0; r < 3; r++ {
		for col := 0; col < 3; col++ {
			var v float64
			for k := 0; k < 3; k++ {
				v += toDebug[r][k] * h.Matrix[k][col]
			}
			m.SetDoubleAt(r, col, v)
		}
	}
	toPx := func(mm float64) int { return int(math.Round(mm * scale)) }

	out := gocv.NewMat()
	defer out.Close()
	gocv.WarpPerspective(img, &out, m, image.Pt(2*c, 2*c))
	if grid {
		for mm := -half; mm <= half; mm += 10 {
			col := color.RGBA{R: 90, G: 90, B: 90, A: 255}
			if mm%50 == 0 {
				col = color.RGBA{G: 200, B: 255, A: 255}
				label := strconv.Itoa(mm)
				gocv.PutText(&out, label, image.Pt(c+toPx(float64(mm))+3, c-4), gocv.FontHersheySimplex, 0.45, col, 1)
				gocv.PutText(&out, label, image.Pt(c+4, c-toPx(float64(mm))-3), gocv.FontHersheySimplex, 0.45, col, 1)
			}
			gocv.Line(&out, image.Pt(c+toPx(float64(mm)), 0), image.Pt(c+toPx(float64(mm)), 2*c), col, 1)
			gocv.Line(&out, image.Pt(0, c-toPx(float64(mm))), image.Pt(2*c, c-toPx(float64(mm))), col, 1)
		}
	}
	for _, r := range []float64{6.35, 15.9, 99, 107, 162, 170} {
		gocv.Circle(&out, image.Pt(c, c), toPx(r), red, 1)
	}
	for k := 0; k < 20; k++ {
		a := (9 + 18*float64(k)) * math.Pi / 180
		gocv.Line(&out, image.Pt(c+toPx(15.9*math.Cos(a)), c-toPx(15.9*math.Sin(a))), image.Pt(c+toPx(170*math.Cos(a)), c-toPx(170*math.Sin(a))), red, 1)
	}
	writeImage(t, path, out)
}

// writeDartDebug paints the changed pixels and the fitted axis in red on the
// current image, aligned onto the reference.
func writeDartDebug(t *testing.T, path string, reference, current gocv.Mat, axis types.Line) {
	out := hitdetection.Align(reference, current) // the axis is in reference's pixels
	defer out.Close()
	mask := hitdetection.DiffMask(reference, out)
	defer mask.Close()
	fill := gocv.NewMatWithSizeFromScalar(gocv.NewScalar(0, 0, 255, 0), out.Rows(), out.Cols(), gocv.MatTypeCV8UC3)
	defer fill.Close()
	fill.CopyToWithMask(&out, mask)

	p, d := axis.Point, axis.Dir
	gocv.Line(&out, image.Pt(int(p.X-2000*d.X), int(p.Y-2000*d.Y)), image.Pt(int(p.X+2000*d.X), int(p.Y+2000*d.Y)), red, 1)
	writeImage(t, path, out)
}

func writeImage(t *testing.T, path string, m gocv.Mat) {
	t.Helper()
	if !gocv.IMWrite(path, m) {
		t.Errorf("cannot write %s", path)
	}
}
