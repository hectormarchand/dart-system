package targetdetection

/*
#include "aruco.h"
*/
import "C"

import (
	"unsafe"

	"gocv.io/x/gocv"
)

// generateMarkerMat renders ArUco marker `id` (from the dictionary this
// package detects against) as a sidePixels x sidePixels grayscale image.
//
// Go's test tooling doesn't support `import "C"` inside _test.go files
// (go/build rejects it: "use of cgo in test ... not supported"), so this
// lives in a regular, always-compiled file instead; it is otherwise only
// used by targetdetection_test.go to build synthetic marker fixtures for
// Detect.
func generateMarkerMat(id int, sidePixels int) gocv.Mat {
	mat := gocv.NewMatWithSize(sidePixels, sidePixels, gocv.MatTypeCV8UC1)
	C.Aruco_GenerateMarker(C.Mat(unsafe.Pointer(mat.Ptr())), C.int(arucoDictionary4x4_50), C.int(id), C.int(sidePixels))
	return mat
}
