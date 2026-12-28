# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Overview

Dart-system is a physical dartboard automation project:

- **dart-frontend** — Vue 3 + TypeScript + PrimeVue.
- **dart-backend** — Go (`net/http` + SQLite via `modernc.org/sqlite`).
- **dart-detection** — Go + gocv/OpenCV.

## Goals

Functional: create a dart game and follow it live.

Technical:

- Everything runs on one Raspberry Pi → performance first, no heavy dependency.
- Automatic dart-hit detection with the 3 cameras around the board, **without ArUco markers**.
- Detection sends only a board position; **all dart rules (score, segment, bust, win) live in the backend**.
- **501 only.**
- Lightweight database (SQLite).
- Live web UI (SSE).

### Design decisions

- **No stereo depth map.** Dense stereo needs rectified, near-parallel camera pairs; ours are wide-baseline
  and convergent, the dart is thin and textureless, and SGBM costs hundreds of ms per pair on a Pi. We don't
  need depth anyway: the impact point lies on the board plane, so a per-camera **homography** (image → board
  plane) is exact for it.
- **Impact = intersection of dart axes in board space.** Per camera: diff against the reference frame → mask
  of the new dart → `fitLine` → project two points of that line through the homography. The projected line
  passes through the true impact point whatever the dart's angle, so no fragile tip detection. Least-squares
  intersection of the 2–3 lines gives the point.
- **Calibration is automatic, at start-up, no clicks.** Cameras are fixed: on each camera's first usable frame,
  `targetdetection` finds the outer double-ring ellipse (red/green colours) and the 20 wires on it; the 20
  segment is the red double furthest in a per-camera image direction (`config.TwentyDirection`: top camera →
  straight up; side cameras → sideways and ~10-20° down, because they see two red doubles almost symmetric
  about the horizontal: re-check it if a camera is remounted). The 20 wire points → first homography; then, twice, the wires
  across the middle of the double and treble rings and the bull centre (41 points) are found in board space
  through it and refit the homography (points on a single circle don't pin the board's inside). Rejected above
  3 mm RMS. The board must be free of darts at start-up; no periodic recalibration.
- **HTTP/JSON, not gRPC.** One hit every few seconds, ~50 bytes, on the Docker bridge: < 1 ms. gRPC would add
  protoc/codegen to two modules for no measurable gain; the cost is image processing, not transport.
- **Camera streams only on demand**, served by detection itself (MJPEG encoded only while a client is
  connected), not relayed through the backend.
- Lock camera exposure/white balance/focus (`v4l2-ctl`): auto exposure breaks background differencing.

## Repository layout

```
dart-frontend/          Vue 3 SPA (game UI, camera views)
dart-backend/           Go REST API + SSE + MJPEG relay + SQLite
dart-detection/         Go detection (cameras, calibration, hit detection, MJPEG streams)
dart-detection/testdata/  image cases for the detection tests (see its README.md)
dart-hit-faker/         Go tool POSTing random hits every 5s, to test without cameras
docker/rasp/            compose + Dockerfiles for the Raspberry Pi deployment
deploy-to-rasp.sh       builds and deploys the rasp stack to a remote Docker host over TCP
```

## Common commands

### dart-backend

```bash
go run .            # env: databasePath (default ./dart.db, created on start), port (default 3000)
go vet ./... && go test ./...
```

### dart-detection

```bash
go vet ./...
go test ./...
go run .            # env: BACKEND_URL (default http://localhost:3000), STREAM_ADDR (default :8080)
CAMERA_DEVICE=/dev/video0 go test ./internal/camera/ -run RealDevice -v   # check a real camera
```

cgo + OpenCV 4.10 via pkg-config, `gocv` `v0.39.0` (the last release targeting 4.10; move both together).
`go run .` needs at least 2 of `/dev/video-dart-{left,top,right}` (udev symlinks), otherwise it exits. The
real-camera test leaves that camera's exposure locked: reset it with
`v4l2-ctl -d /dev/video0 -c auto_exposure=3,exposure_dynamic_framerate=1,white_balance_automatic=1`.

Board detection and calibration are tested on the photos of `testdata/target-detection/`:
`go test ./internal/targetdetection/ ./internal/triangulation/ -run 'TestDetect|TestCalibrateOnBoardPhotos' -v`.
Detection is tested on images: `go test ./internal/triangulation/ -run TestImageCases -v` runs calibration →
dart detection → intersection on each case folder of `testdata/dart-detection/` (format in `testdata/README.md`) and writes
debug images to `<case>/debug/`. `TestSyntheticDartIsLocated` runs the same chain on generated images.

### dart-frontend

```bash
npm run dev          # vite dev server
npm run build        # vue-tsc + vite build
npm run type-check
npm run lint         # eslint . --fix
npm run format       # prettier --write src/
```

### dart-hit-faker

```bash
BACKEND_URL=http://localhost:3000 go run .
```

### CI

`.github/workflows/dart-workflow.yml` (push to `main`/`develop`, PRs into `main`) builds the frontend
(`npm run build`), the backend and dart-detection (`go vet`, `go build`, `go test`; detection in a
`golang:1.27.2-trixie` container with `libopencv-dev`, Debian trixie having OpenCV 4.10).

## Architecture notes

Hits: detection → `POST /api/dart-hit` `{id, x, y}` (mm from the board centre, x right, y up; `id` =
`<detection session>-<n>`) → backend computes `points` (`gamebusiness.Score`) and applies them, once per `id` →
SSE `{id, x, y, points}` + game → frontend.
Calibration status: detection → `POST /api/calibration` `{left, top, right}` (booleans; at start-up, on change and
every 10 s) → backend keeps the last one (all false until detection reports) → SSE `GET /api/calibration/stream`
→ frontend banner (red while a camera isn't calibrated, green for 3 s once all are).
Camera streams: frontend `<img src="/stream/{left,top,right}">` → vite proxy (dev) / nginx (Pi) → detection's
MJPEG server on `:8080`. The backend `stream/` relay is now unused (see TODO).

### Backend (Go)

`main.go` opens SQLite (`internal/sqlite`: one `games` table, each game stored as its JSON document plus an
`active` column), builds services by hand (no DI) and registers routes on one `http.ServeMux`. Each
feature package has `service.go` (logic/DB) + `handler.go` (`RegisterRoutes(mux, service)`, Go 1.22 method
patterns like `"GET /api/games"`):

- `game/` — CRUD, current active game, `PATCH current-active` (`next-player`; `fix-score` is a TODO), SSE
  `stream-current-active`.
- `darthit/` — `POST /api/dart-hit`, scores via `gamebusiness.Score`, SSE `stream-hits`. Hits are serialised and
  an `id` already scored is ignored (last 1000 kept in memory), so detection can resend safely.
- `stream/` — receives camera frames and re-serves them as MJPEG.
- `calibration/` — last calibration status from detection, pushed over SSE when it changes.
- `gamebusiness/` — `Score(x, y)` from standard board geometry, turn order, 15-round limit, win at 0. No bust or
  double-out yet.
- `sse/` (broker), `httpx/` (JSON/error helpers), `sqlite/`, `types/` (domain types + DTOs, mirrored by
  `dart-frontend/src/types/dart.dtos.ts`).

New features follow the same `NewService` + `RegisterRoutes` shape.

### Detection (Go)

`main.go` → `config.Load()` → `pipeline.New(cfg).Run()`. `pipeline` loops on `camera.Manager.Frames(ctx)`;
a camera's frames are first used to calibrate it (until it succeeds), then go to hit detection:

- `targetdetection` — `Detect(img)`: red/green mask on Lab's a* axis (holds in dim or washed-out light,
  unlike hue/saturation) → first ellipse from the longest contour (rings break into arcs), scaled up if it was
  the treble → outer edge of the double ring sampled along rays → ellipse refit without outliers. `Wires(img, ellipse, twenty)`: colour
  of the double around the ellipse → 20 alternating segments → the 20 wire points, 20|1 first, clockwise.
  `RingWires`/`Bull` find the same in board space through a first-guess homography.
- `calibration` — `CalibrateFromImage` = `Detect` + `Wires` + `Calibrate` (least-squares homography,
  pixel → board mm, with its RMS `ErrorMm`), refined with `RingWires` on double and treble + `Bull`.
- `hitdetection` — `DetectDart(reference, current)`: `Align` (ORB + RANSAC homography, current onto reference:
  the cameras move a little between shots, 12-100 px on the test photos) → pixels outside the reference's
  ±2 px min/max by `diffThreshold` → changed area and dart axis (`fitLine`). Per-frame motion detection is a
  plain absdiff. A local lighting match was tried and dropped: it erased the grey barrel over the black board.
  `CameraDetector.Feed` runs it once the scene is still after motion: dart-sized → candidate,
  too small → ignored, too big → new reference (darts removed).
- `triangulation` — `Aggregator` groups one candidate per camera (all cameras, or ≥ 2 once the window passes
  via `Flush`); `Combine` projects each axis on the board plane and returns their least-squares intersection.
- `camera` — one goroutine per V4L2 camera (gocv), merged into `Manager.Frames`. Asks 800×600 MJPEG at 23 fps
  (`config.Capture`; a camera without that mode gives its closest one, logged), skips extra frames without
  decoding them, puts exposure/white balance/focus back to auto (a previous run left them locked), disables
  dynamic framerate, then after a 2 s warm-up locks them (`ioctl` `VIDIOC_S_CTRL`). Switched to manual, UVC
  cameras apply their stored exposure and can't report the auto one (a camera went black): `exposure_time_absolute`
  is binary-searched until the frame's mean grey matches the auto one (~1.5 s more). The Pi's cameras (`0bdc:8088`)
  add a hidden gain in auto: even 1 s of manual exposure stays darker, so they keep auto exposure (logged).
  A camera that fails to open is skipped; fewer than 2 → exit. A read failing for 2 s stops the camera.
- `streaming` — `GET /stream/{camera}` MJPEG; JPEG encoded only while that camera has a viewer, slow viewers
  drop frames. The pipeline closes each frame's `Mat` after detection and streaming.
- `hitsender` — hits: `Queue` (non-blocking, called by the frame loop) → `Run` goroutine posts them one at a time
  in order, retrying network errors and 5xx with a growing delay (0.2 s → 5 s) until accepted, refused (4xx) or
  older than 30 s; each hit has an `id` so a resend counts once. `POST /api/calibration`: 3 tries; the pipeline
  posts statuses from its own goroutine, latest status wins.

### Frontend

- `src/pages/` — routed pages (`*-page.vue`, see `src/router/index.ts`); home and live game sit in
  `src/layouts/dartboard-layout.vue` (board on the right).
- `src/components/` — `*.component.vue`: `dartboard/` (SVG board, `live-dartboard` with the last hits),
  `camera-stream` (MJPEG), `calibration-banner` (full-width, in `App.vue`; PrimeVue `Message`, system font
  because `DartFont` has no accented letters).
- `src/composables/use-server-events.ts` — SSE as composables (`useActiveGameEvents`, `useDartHitEvents`,
  `useCalibrationStatus`): `createSharedComposable` opens a stream on first use, shares it, closes it when
  no component uses it.
- `src/api/api.ts` — REST calls as plain functions (`getActiveGame`, `createGame`, `patchActiveGame`), not
  composables: no reactive state; they log and return `null` on error.
- `src/types/dart.dtos.ts` — DTOs mirroring the backend's `types.go`.
- File names must be multi-word (eslint `vue/multi-word-component-names`).
- PrimeVue themed with a custom orange preset on top of `Nora` (`main.ts`); prefer PrimeVue components.

## Deployment

`docker/rasp/docker-compose.yml` runs `backend`, `frontend`, `detection` on the Pi, cameras bind-mounted
at `/dev/video-dart-{left,top,right}` (udev rule `docker/rasp/99-dart-cameras.rules`, by USB port, installed on the Pi by the deploy script), frontend on port 80. Docker rather than Podman
or bare OS: same speed (containers aren't emulated), OpenCV 4.10 pinned by the image whatever the Pi's OS; Podman
would only save the daemon's ~50-100 MB.

`./deploy-to-rasp.sh` (`RASP_SSH`, default `hector@192.168.1.24`) installs that udev rule if it changed (sudo on the Pi), points a `rasp` Docker context at the Pi over SSH
and runs `compose up -d --build --remove-orphans` there: images build on the Pi (first time long, mainly
OpenCV; then cached). Pi setup, once: SSH key login (`ssh-copy-id`), that user in the `docker` group, and no
Docker TCP listener (the old setup exposed an unauthenticated `tcp://…:2375`, i.e. root for anyone on the LAN).
`backend` and `frontend` build from the repo root with the Dockerfiles in `docker/rasp/` (root `.dockerignore`
keeps `node_modules`/`.git`/test photos out of the context). The SQLite
file lives in the `dart-data` volume (`/data/dart.db`). `detection` builds with `docker/rasp/detection/Dockerfile`
(Debian trixie + OpenCV 4.10; distroless `cc-debian13:nonroot` runtime with only the shared libraries the
binary links, ~560 MB, mostly OpenCV's Debian deps: Qt, GDAL, ffmpeg; `group_add: 44` for the cameras);
nginx proxies `/stream/` to it, resolved per request so the UI still starts when detection is down.

## TODO

### dart-frontend

- [ ] Align `src/types/dart.dtos.ts` with backend `types.go` (`winner`, `scoreIncludingBust`,
      `nbOfDartsThrownTotal` missing); drop `gameType` once the backend is 501-only.
- [ ] Show the last three hits on the board (`components/dartboard/live-dartboard.component.vue` TODO).
- [ ] UI to fix a score / undo a hit (false detection, wrong position).

### dart-backend

- [ ] 501 only: remove `gameType` 301/701; implement bust and decide double-out; tests for `gamebusiness`.
- [ ] Endpoints to fix/undo a hit (replaces `fix-score` TODO in `game.Service.PatchGame`).
- [ ] Delete `stream/` (and `/api/stream/*`): the frontend now reads the streams from detection.

### dart-detection

- [ ] More cases in `testdata/dart-detection/` (doubles, trebles, near wires, bull, 2-3 darts in the board): only
      `20-simple` exists, found 4.8 mm from its hand-measured position (tolerance 5 mm); its left axis is the
      worst (9 mm off). Then tune `diffThreshold` and the blob bounds.
- [ ] Axis quality: separate the barrel from its shadow and flight; score each axis so a wrong camera can be
      rejected (with 3 lines, least squares alone can't tell which one is wrong). RANSAC on the mask was tried
      and didn't help on `20-simple`.
- [ ] Restrict the diff to the board area (ROI from the homography) to ignore changes around the board.
- [ ] Recalibration trigger (endpoint or button) if a camera moves; today calibration happens once at start-up.
- [ ] The Pi's cameras run in auto exposure: check that lighting changes don't trigger false "darts removed"
      new references (whole-image diff).
- [ ] Measure CPU per frame on the Pi before tuning resolution/fps.
