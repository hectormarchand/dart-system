package camera

import (
	"context"
	"os"
	"testing"
	"time"

	"dart-detection/internal/config"
)

// TestV4L2Camera_RealDevice needs a camera: CAMERA_DEVICE=/dev/video0 go test ./internal/camera/ -run RealDevice -v
// It leaves the camera's exposure, white balance and focus locked (until unplugged, the next Open or reset with v4l2-ctl).
func TestV4L2Camera_RealDevice(t *testing.T) {
	device := os.Getenv("CAMERA_DEVICE")
	if device == "" {
		t.Skip("set CAMERA_DEVICE to run against a real camera")
	}
	capture := config.Load().Capture
	cam := &v4l2Camera{id: config.CameraTop, device: device, capture: capture}
	if err := cam.Open(); err != nil {
		t.Fatal(err)
	}
	defer cam.Close()

	const frames = 46
	start := time.Now()
	for i := 0; i < frames; i++ {
		frame, err := cam.Read(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			t.Logf("frame %dx%d", frame.Mat.Cols(), frame.Mat.Rows())
		}
		frame.Mat.Close()
	}
	fps := (frames - 1) / time.Since(start).Seconds()
	t.Logf("%.1f fps", fps)
	if fps > capture.FPS*1.05 || fps < capture.FPS*0.6 {
		t.Errorf("%.1f fps, want about %.0f", fps, capture.FPS)
	}
}
