package targetdetection

import (
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"dart-detection/internal/types"
	"gocv.io/x/gocv"
)

const testdataDir = "../../testdata/target-detection"

// Expected outer double-ring ellipses, checked by eye on debug/<camera>.png.
var expected = map[string]struct {
	center       image.Point
	minor, major float64
	twenty       image.Point
}{
	"left":  {image.Pt(792, 513), 797, 1252, image.Pt(1, 0)},
	"top":   {image.Pt(794, 493), 932, 1338, image.Pt(0, -1)},
	"right": {image.Pt(869, 458), 773, 1204, image.Pt(-1, 0)},
}

func TestDetectOnPhotos(t *testing.T) {
	for name, want := range expected {
		t.Run(name, func(t *testing.T) {
			img := gocv.IMRead(filepath.Join(testdataDir, name+".png"), gocv.IMReadColor)
			if img.Empty() {
				t.Fatalf("cannot read %s.png", name)
			}
			defer img.Close()

			e, err := Detect(img)
			if err != nil {
				t.Fatal(err)
			}
			wires, err := Wires(img, e, want.twenty)
			if err != nil {
				t.Fatal(err)
			}
			writeDebug(t, name, img, e, wires)

			minor, major := float64(min(e.Width, e.Height)), float64(max(e.Width, e.Height))
			if d := e.Center.Sub(want.center); math.Hypot(float64(d.X), float64(d.Y)) > 15 {
				t.Errorf("center %v, want %v ±15px", e.Center, want.center)
			}
			if math.Abs(minor/want.minor-1) > 0.03 || math.Abs(major/want.major-1) > 0.03 {
				t.Errorf("axes %.0fx%.0f, want %.0fx%.0f ±3%%", minor, major, want.minor, want.major)
			}
		})
	}
}

func TestDetectWithoutBoard(t *testing.T) {
	img := gocv.NewMatWithSizeFromScalar(gocv.NewScalar(40, 40, 40, 0), 480, 640, gocv.MatTypeCV8UC3)
	defer img.Close()
	if _, err := Detect(img); err == nil {
		t.Fatal("expected an error on an image without a board")
	}
}

// writeDebug draws the detected ellipse on the photo, in debug/<name>.png (git-ignored).
func writeDebug(t *testing.T, name string, img gocv.Mat, e gocv.RotatedRect, wires []types.Point2D) {
	dir := filepath.Join(testdataDir, "debug")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	out := img.Clone()
	defer out.Close()
	blue := color.RGBA{B: 255, A: 255}
	gocv.Ellipse(&out, e.Center, image.Pt(e.Width/2, e.Height/2), e.Angle, 0, 360, blue, 3)
	gocv.Circle(&out, e.Center, 6, blue, -1)
	for i, w := range wires {
		p := image.Pt(int(w.X), int(w.Y))
		gocv.Circle(&out, p, 8, color.RGBA{R: 255, G: 255, A: 255}, -1)
		gocv.PutText(&out, strconv.Itoa(i), p.Add(image.Pt(10, -10)), gocv.FontHersheySimplex, 1.2, color.RGBA{R: 255, G: 255, A: 255}, 3)
	}
	gocv.IMWrite(filepath.Join(dir, name+".png"), out)
}
