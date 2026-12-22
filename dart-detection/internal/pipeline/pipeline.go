// Package pipeline wires camera acquisition, hit detection,
// cross-camera triangulation, and hit delivery together, and owns the
// main run loop.
package pipeline

import (
	"context"
	"errors"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"dart-detection/internal/calibration"
	"dart-detection/internal/camera"
	"dart-detection/internal/config"
	"dart-detection/internal/hitdetection"
	"dart-detection/internal/hitsender"
	"dart-detection/internal/streaming"
	"dart-detection/internal/triangulation"
	"dart-detection/internal/types"
)

// Pipeline is the top-level orchestrator: it reads frames from the camera
// Manager, feeds those of calibrated cameras to per-camera hit detectors,
// aggregates settled candidates into confirmed hits via triangulation, and
// forwards those to the Sender. It also feeds raw frames to the streaming
// server (camera views in the frontend).
type Pipeline struct {
	cfg config.Config

	cameras     *camera.Manager
	calibration *calibration.Store
	// calibrationFailed avoids logging the same camera's failure on every frame.
	calibrationFailed map[config.CameraID]bool
	// calibrationStatus holds the latest status not yet posted to the backend.
	calibrationStatus chan types.CalibrationStatus
	lastStatusSent    time.Time
	hitDetectors      map[config.CameraID]*hitdetection.CameraDetector
	aggregator        *triangulation.Aggregator
	sender            *hitsender.Sender
	streamServer      *streaming.Server
}

// New constructs a Pipeline from configuration, wiring up all
// sub-components. Fallible I/O (opening cameras, starting the stream
// server) is deferred to Run.
func New(cfg config.Config) *Pipeline {
	p := &Pipeline{
		cfg:          cfg,
		hitDetectors: make(map[config.CameraID]*hitdetection.CameraDetector, len(cfg.CameraDevices)),
		sender:       hitsender.New(cfg),
		streamServer: streaming.New(cfg),
	}

	for id := range cfg.CameraDevices {
		p.hitDetectors[id] = hitdetection.NewCameraDetector(id, cfg.HitDetector)
	}

	return p
}

// Run starts the capture/detect/aggregate/send loop and blocks until the
// process is signaled to stop.
func (p *Pipeline) Run() {
	cameras, err := camera.NewManager(p.cfg)
	if err != nil {
		log.Fatalf("pipeline: opening cameras: %v", err)
	}
	p.cameras = cameras

	p.calibration = &calibration.Store{}
	p.calibrationFailed = make(map[config.CameraID]bool)
	p.calibrationStatus = make(chan types.CalibrationStatus, 1)
	p.aggregator = triangulation.NewAggregator(p.calibration, p.cfg.HitDetector, len(p.cfg.CameraDevices))

	if err := p.streamServer.Start(); err != nil {
		log.Fatalf("pipeline: starting stream server: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sig
		cancel()
	}()

	go p.postCalibrationStatuses(ctx)
	p.reportCalibration()

	for frame := range p.cameras.Frames(ctx) {
		p.streamServer.Publish(frame)
		p.processFrame(ctx, frame)
		frame.Mat.Close() // detectors and the stream server keep copies, never the frame itself
		if time.Since(p.lastStatusSent) >= statusResendInterval {
			p.reportCalibration()
		}
	}

	if err := p.Close(); err != nil {
		log.Printf("pipeline: closing: %v", err)
	}
}

// processFrame feeds a frame of a calibrated camera to its hit detector and
// forwards any resulting confirmed hit to the sender.
func (p *Pipeline) processFrame(ctx context.Context, frame types.Frame) {
	if event, ready := p.aggregator.Flush(frame.Timestamp); ready {
		p.send(ctx, event)
	}

	hd, ok := p.hitDetectors[frame.Camera]
	if !ok || !p.calibrate(frame) {
		return
	}

	candidate, settled := hd.Feed(frame)
	if !settled {
		return
	}
	hd.ResetBackground(frame)

	if event, ready := p.aggregator.Add(candidate); ready {
		p.send(ctx, event)
	}
}

// calibrate calibrates the frame's camera from that frame if it isn't yet,
// and reports whether the camera is calibrated.
// shortcut: calibrates once at start-up, so the board must be free of darts then; add a recalibration trigger if cameras move.
func (p *Pipeline) calibrate(frame types.Frame) bool {
	if p.calibration.Has(frame.Camera) {
		return true
	}
	h, err := calibration.CalibrateFromImage(frame.Camera, frame.Mat, p.cfg.TwentyDirection[frame.Camera])
	if err != nil {
		if !p.calibrationFailed[frame.Camera] {
			log.Printf("pipeline: calibrating: %v (retrying on every frame)", err)
			p.calibrationFailed[frame.Camera] = true
		}
		return false
	}
	p.calibration.Set(h)
	log.Printf("pipeline: camera %s calibrated (%.2f mm RMS)", frame.Camera, h.ErrorMm)
	p.reportCalibration()
	return true
}

// statusResendInterval resends the calibration status so the frontend banner
// recovers after a backend restart.
const statusResendInterval = 10 * time.Second

// reportCalibration queues the current calibration status for the backend,
// replacing any status not posted yet, without blocking the frame loop.
func (p *Pipeline) reportCalibration() {
	status := types.CalibrationStatus{
		Left:  p.calibration.Has(config.CameraLeft),
		Top:   p.calibration.Has(config.CameraTop),
		Right: p.calibration.Has(config.CameraRight),
	}
	select {
	case <-p.calibrationStatus:
	default:
	}
	p.calibrationStatus <- status
	p.lastStatusSent = time.Now()
}

// postCalibrationStatuses posts queued statuses one at a time, so they reach
// the backend in order.
func (p *Pipeline) postCalibrationStatuses(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case status := <-p.calibrationStatus:
			if err := p.sender.SendCalibration(ctx, status); err != nil {
				log.Printf("pipeline: sending calibration status %+v: %v", status, err)
			}
		}
	}
}

func (p *Pipeline) send(ctx context.Context, event types.DartHitEvent) {
	if err := p.sender.Send(ctx, event); err != nil {
		log.Printf("pipeline: sending hit %+v: %v", event.Position, err)
	}
}

// Close releases all resources owned by the pipeline (cameras, streaming
// server, ...).
func (p *Pipeline) Close() error {
	var errs []error

	if p.streamServer != nil {
		if err := p.streamServer.Stop(); err != nil {
			errs = append(errs, err)
		}
	}
	if p.cameras != nil {
		if err := p.cameras.Close(); err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}
