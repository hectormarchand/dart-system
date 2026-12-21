# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Overview

Dart-system is a physical dartboard automation project. Target stack:

- **dart-frontend** — Vue 3 + TypeScript + PrimeVue (done, kept as is).
- **dart-backend-golang** — Go (`net/http` + MongoDB driver). Replaces the former Node/h3 backend (deleted).
- **dart-detection** — Go + gocv/OpenCV. Replaces the C++ module, kept as `dart-detection-old` until the Go
  module reaches parity.

Data flow: detection → `POST /api/dart-hit` → backend (persists hit, scores via `gamebusiness`) → SSE →
frontend. Camera frames: detection → `POST /api/stream/cameras` (multipart `left`/`front`/`right`) → backend
→ MJPEG `GET /api/stream/{left,front,right}-camera` → frontend (`<img>`).

## Repository layout

```
dart-frontend/          Vue 3 SPA (game UI, calibration UI)
dart-backend-golang/    Go REST API + SSE + MJPEG relay + MongoDB
dart-detection/         Go rewrite of detection (skeleton, mostly stubs)
dart-detection-old/     legacy C++ detection (reference only, still wired in docker/rasp)
dart-hit-faker/         Go tool POSTing random hits every 5s, to test without cameras
docker/local/           docker-compose for local dev (Mongo only)
docker/rasp/            compose + Dockerfiles for the Raspberry Pi deployment
deploy-to-rasp.sh       builds and deploys the rasp stack to a remote Docker host over TCP
```

## Common commands

Start Mongo first: `docker compose -f docker/local/docker-compose.yml up -d` (repo root).

### dart-backend-golang

```bash
go run .            # env: mongodbUrl (default mongodb://dart:d4rt@127.0.0.1:27017, db "dart"), port (default 3000)
go build ./... && go vet ./...
```

No tests yet.

### dart-detection

```bash
go vet ./...
go test ./...
go run .
```

cgo + OpenCV via pkg-config. `gocv` is pinned to `v0.29.0`; `internal/targetdetection/aruco.cpp` is a hand-written
ArUco wrapper (gocv/contrib is avoided, see the file header). **It currently does not compile**: the system has
OpenCV 4.10, whose aruco API moved to `objdetect` (`cv::aruco::ArucoDetector`, `getPredefinedDictionary`
returning a value, `generateImageMarker`). Most packages are `panic("not implemented")` stubs; tests exist and
describe the expected behaviour.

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
(`npm run build`) and the backend (`go vet` + `go build`). dart-detection is not built in CI.

## Architecture notes

### Backend (Go)

`main.go` connects Mongo, builds services by hand (no DI) and registers routes on one `http.ServeMux`. Each
feature package has `service.go` (logic/DB) + `handler.go` (`RegisterRoutes(mux, service)`, Go 1.22 method
patterns like `"GET /api/games"`):

- `game/` — CRUD, current active game, `PATCH current-active` (`next-player`; `fix-score` is a TODO), SSE
  `stream-current-active`.
- `darthit/` — `POST /api/dart-hit`, scoring via `gamebusiness`, SSE `stream-hits`.
- `stream/` — receives camera frames and re-serves them as MJPEG.
- `gamebusiness/` — pure scoring rules (turns, bust), no I/O.
- `sse/` (broker), `httpx/` (JSON/error helpers), `mongodb/`, `types/` (domain types + DTOs, mirrored by
  `dart-frontend/src/common/dart.dtos.ts`).

New features follow the same `NewService` + `RegisterRoutes` shape.

### Detection (Go)

`main.go` → `config.Load()` → `pipeline.New(cfg).Run()`. `pipeline` loops on `camera.Manager.Frames(ctx)`:
publishes each frame to `streaming`, calibrates each camera from ArUco markers around the board
(`targetdetection` → `calibration` homography) until it succeeds, then feeds `hitdetection` (per-camera
motion/settle state machine) → `triangulation.Aggregator` (merges candidates across cameras within a time window)
→ `hitsender` (`POST /api/dart-hit`). The board is located with ArUco markers, not ring/ellipse detection.

### Frontend

- `src/main/` — routed views wrapped by `dartboard-common.view.vue` (home, live game).
- `src/create-game/`, `src/camera-calibration/` — feature views (`src/router/index.ts`).
- `src/common/dartboard/` — SVG board + hits; `src/common/camera/` — MJPEG stream component.
- `src/http/http.service.ts` — REST wrapper (`/api`); `src/server-sent-events/` — SSE via `useEventSource`.
- PrimeVue themed with a custom orange preset on top of `Nora` (`main.ts`); prefer PrimeVue components.

## Deployment

`docker/rasp/docker-compose.yml` runs `mongo`, `backend`, `frontend`, `detection` on the Pi, cameras bind-mounted
at `/dev/video-dart-{left,front,right}` (udev rules on the Pi), frontend on port 80. `deploy-to-rasp.sh` uses a
`rasp` Docker context on `192.168.1.24:2375`. `backend` and `frontend` build from the repo root with the
Dockerfiles in `docker/rasp/` (root `.dockerignore` keeps `node_modules`/`.git` out of the context); `detection`
still builds the C++ module (see TODO).

## TODO

### dart-frontend

- [ ] Align `src/common/dart.dtos.ts` with backend `types.go` (`winner`, `scoreIncludingBust`,
      `nbOfDartsThrownTotal` missing).
- [ ] Show the last three hits on the board (`common/dartboard/dartboard-component.vue` TODO).
- [ ] UI to fix a score (`fix-score`), once the backend supports it.
- [ ] v2: patch a specific hit (wrong estimated points), undo hit by hit (false dart detected).

### dart-backend-golang

- [ ] Implement `fix-score` in `game.Service.PatchGame`.
- [ ] Unit tests for `gamebusiness` (bust, turn order, winner).
- [ ] v2: endpoints to patch/undo a hit.
- [ ] Maybe: SQLite instead of Mongo (lighter on the Pi, UUIDv7 PKs); podman instead of docker.

### dart-detection

- [ ] Port `targetdetection/aruco.cpp` to the OpenCV ≥ 4.7 aruco API (system has 4.10) so the module compiles.
- [ ] Implement the stubs, guided by the existing tests: `config.Load`, `camera`, `calibration`, `hitdetection`
      (+ `state`), `triangulation`, `hitsender`, `streaming`.
- [ ] `streaming`: push frames to the backend's `POST /api/stream/cameras` (what the C++ did and what the frontend
      consumes) rather than running a separate server.
- [ ] Compute r/theta + estimated points of the hit (backend `DartHitDto`).
- [ ] Periodic recalibration (every 1s the first minute, then every 5s) instead of calibrating once.
- [ ] `Dockerfile` in `docker/rasp/detection/` + switch the compose `detection` service to the Go module.
- [ ] Add to CI (needs OpenCV in the runner).
- [ ] Untrack the stale committed binary `dart-detection/dart-detection-golang`.
- [ ] Once at parity: delete `dart-detection-old/` (C++).
