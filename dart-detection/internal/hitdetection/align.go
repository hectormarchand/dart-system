package hitdetection

import (
	"image"
	"image/color"

	"gocv.io/x/gocv"
)

const (
	alignFeatures   = 2000
	alignRatio      = 0.75 // Lowe's ratio test on the two best matches
	alignMinInliers = 15
)

// Align returns current warped onto reference (same size), so a camera that
// moved a little between the two (vibration, a knock) doesn't turn the whole
// board into "change". It matches ORB features and fits a homography with
// RANSAC, which ignores the dart itself. Pixels current doesn't cover are taken
// from reference. Without a reliable fit, current is returned unchanged.
func Align(reference, current gocv.Mat) gocv.Mat {
	ref, cur := toGray(reference), toGray(current)
	defer ref.Close()
	defer cur.Close()

	orb := gocv.NewORBWithParams(alignFeatures, 1.2, 8, 31, 0, 2, gocv.ORBScoreTypeHarris, 31, 20)
	defer orb.Close()
	noMask := gocv.NewMat()
	defer noMask.Close()
	refPoints, refDesc := orb.DetectAndCompute(ref, noMask)
	defer refDesc.Close()
	curPoints, curDesc := orb.DetectAndCompute(cur, noMask)
	defer curDesc.Close()
	if refDesc.Empty() || curDesc.Empty() {
		return current.Clone()
	}

	matcher := gocv.NewBFMatcherWithParams(gocv.NormHamming, false)
	defer matcher.Close()
	var src, dst []gocv.KeyPoint
	for _, m := range matcher.KnnMatch(curDesc, refDesc, 2) {
		if len(m) == 2 && m[0].Distance < alignRatio*m[1].Distance {
			src, dst = append(src, curPoints[m[0].QueryIdx]), append(dst, refPoints[m[0].TrainIdx])
		}
	}
	if len(src) < alignMinInliers {
		return current.Clone()
	}

	srcMat, dstMat := pointsMat(src), pointsMat(dst)
	defer srcMat.Close()
	defer dstMat.Close()
	inliers := gocv.NewMat()
	defer inliers.Close()
	h := gocv.FindHomography(srcMat, &dstMat, gocv.HomographyMethodRANSAC, 3, &inliers, 2000, 0.995)
	defer h.Close()
	if h.Empty() || gocv.CountNonZero(inliers) < alignMinInliers {
		return current.Clone()
	}

	aligned := reference.Clone()
	gocv.WarpPerspectiveWithParams(current, &aligned, h, image.Pt(reference.Cols(), reference.Rows()), gocv.InterpolationLinear, gocv.BorderTransparent, color.RGBA{})
	return aligned
}

func pointsMat(points []gocv.KeyPoint) gocv.Mat {
	m := gocv.NewMatWithSize(len(points), 2, gocv.MatTypeCV32F)
	for i, p := range points {
		m.SetFloatAt(i, 0, float32(p.X))
		m.SetFloatAt(i, 1, float32(p.Y))
	}
	return m
}
