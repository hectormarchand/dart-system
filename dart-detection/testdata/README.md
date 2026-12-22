# Image test cases

## `target-detection/`

Empty-board captures (1764×994, no dart), one per camera: `left.png`, `top.png`, `right.png`.

- `go test ./internal/targetdetection/ -v` finds the board on each one (ellipse of the outer edge of the
  double ring) and the 20 wires, and checks the ellipse against the `expected` table in
  `targetdetection_test.go`. `target-detection/debug/<camera>.png` shows the ellipse in blue and the wire
  points in yellow, numbered from 0 = the 20|1 wire, clockwise.
- `go test ./internal/triangulation/ -run TestCalibrateOnBoardPhotos -v` calibrates each camera from its
  photo (wires across the double and treble rings + bull, 41 points) and checks they agree with one
  homography within 1 mm RMS.
  `target-detection/debug/<camera>-board.png` is the photo warped to a top view, 20 at the top, with the
  rings and wires drawn in red: they must line up with the real ones.

A new photo needs its own entry in both tests. File names are the camera names (`left`, `top`, `right`):
the 20 is found from the camera's direction in `config.TwentyDirection`.

`TestImageCases` does not run them (no `expected.json`, no dart). To turn them into a case, copy a
camera's image to `<camera>-reference.png`, then add a `<camera>-current.png` with a dart and an
`expected.json`.

## Test cases

`go test ./internal/triangulation/ -run TestImageCases -v` runs automatic calibration (on the reference
image), dart detection and triangulation on every folder here that has an `expected.json`.

One folder per case (any name), with for each camera you have (`left`, `top`, `right`, 2 minimum):

| File | Content |
|------|---------|
| `<camera>-reference.png` | the board before the throw, also used to calibrate the camera (the whole double ring must be visible) |
| `<camera>-current.png` | the same view, still, with the new dart in |
| `expected.json` | `{"x": 0, "y": 103, "toleranceMm": 5}` — where the dart is, in mm from the bull centre, x to the right, y up (`{"noDart": true}` for a bounce-out or no change) |

The test writes into `<case>/debug/` (git-ignored):

- `<camera>-board.png`: the reference warped to a top view, rings and wires drawn in red. If they don't
  line up with the real board, the calibration is wrong.
- `<camera>-dart.png`: the changed pixels and the fitted dart axis in red. The axis must go through the
  impact point.

Images must not move between reference and current (fixed camera, locked exposure).
