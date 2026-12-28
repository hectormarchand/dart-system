package camera

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

// V4L2 control IDs and VIDIOC_S_CTRL, from linux/videodev2.h.
const (
	vidiocSCtrl = 0xc008561c

	cidExposureAuto         = 0x009a0901
	cidExposureAbsolute     = 0x009a0902 // in 100 µs
	cidExposureAutoPriority = 0x009a0903 // "dynamic framerate": longer exposures lower the fps
	cidAutoWhiteBalance     = 0x0098090c
	cidFocusAuto            = 0x009a090c

	exposureManual           = 1
	exposureAperturePriority = 3 // the UVC "auto" mode: exposure time auto, iris fixed
)

type control struct {
	id    uint32
	value int32
}

// setControls sets V4L2 controls on device, skipping the ones the camera
// doesn't have (EINVAL).
func setControls(device string, controls ...control) error {
	f, err := os.OpenFile(device, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer f.Close()

	var errs []error
	for _, c := range controls {
		_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), vidiocSCtrl, uintptr(unsafe.Pointer(&c)))
		if errno != 0 && errno != syscall.EINVAL {
			errs = append(errs, fmt.Errorf("control %#x = %d: %w", c.id, c.value, errno))
		}
	}
	return errors.Join(errs...)
}
