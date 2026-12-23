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

`TestImageCases` does not run them: they are not dart cases.

## Test cases

`go test ./internal/triangulation/ -run TestImageCases -v` runs automatic calibration (on the reference
image), dart detection and triangulation on every `dart-detection/<case>/` folder that has an `expected.json`.

One folder per case (any name), with for each camera you have (`left`, `top`, `right`, 2 minimum):

| File | Content |
|------|---------|
| `<camera>-reference.png` | the board before the throw, also used to calibrate the camera (the whole double ring must be visible) |
| `<camera>.png` | the same view, still, with the new dart in |
| `expected.json` | `{"x": 0, "y": 103, "toleranceMm": 5}` — where the dart is, in mm from the bull centre, x to the right, y up (`{"noDart": true}` for a bounce-out or no change) |

The test writes into `<case>/debug/` (git-ignored):

- `<camera>-board.png`: the reference warped to a top view (2 px = 1 mm), rings and wires drawn in red. If they don't
  line up with the real board, the calibration is wrong.
- `<camera>-current-board.png`: the image with the dart, warped the same way, with a grid every 10 mm
  (labelled every 50 mm, x right, y up from the bull). The tip lies on the board plane, so it is drawn at its
  true position: read its `{x, y}` there for `expected.json`. Use the camera that sees the tip best. For a new
  case, start with a placeholder `expected.json` (the test only runs folders that have one), run the test once,
  then write the position you read.
- `<camera>-dart.png`: the changed pixels and the fitted dart axis in red. The axis must go through the
  impact point.

The test scales case photos to the capture width (800 px) so pixel thresholds mean what they do on live
frames. It also logs, per camera, how far its axis passes from the expected point on the board: when the hit is
off, that tells which camera is wrong.

Reference and dart images should line up pixel for pixel: same camera position, same lighting, same size
(detection re-aligns small camera moves, not lighting changes). Grab
them straight from the camera rather than with screenshots (a screenshot's crop changes every time), e.g.
`ffmpeg -f v4l2 -input_format mjpeg -video_size 800x600 -i /dev/video-dart-top -frames:v 1 top-reference.png`,
with exposure locked first as detection does, so both shots get the same exposure:
`v4l2-ctl -d /dev/video-dart-top -c auto_exposure=1,white_balance_automatic=0,exposure_dynamic_framerate=0`.
