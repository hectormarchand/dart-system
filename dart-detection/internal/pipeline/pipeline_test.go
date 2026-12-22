package pipeline

import (
	"testing"

	"dart-detection/internal/calibration"
	"dart-detection/internal/config"
	"dart-detection/internal/types"
)

func TestReportCalibration_KeepsOnlyLatestStatus(t *testing.T) {
	p := &Pipeline{calibration: &calibration.Store{}, calibrationStatus: make(chan types.CalibrationStatus, 1)}

	p.reportCalibration()
	p.calibration.Set(calibration.Homography{Camera: config.CameraTop})
	p.reportCalibration() // must not block on the unsent first status

	want := types.CalibrationStatus{Top: true}
	if got := <-p.calibrationStatus; got != want {
		t.Errorf("queued status = %+v, want %+v", got, want)
	}
	if p.lastStatusSent.IsZero() {
		t.Error("lastStatusSent not set")
	}
}
