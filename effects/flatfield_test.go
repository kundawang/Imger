package effects

import (
	"image"
	"image/color"
	"testing"

	"github.com/ernyoke/imger/utils"
)

// --------------------------------Unit tests---------------------------------------

func Test_FlatFieldGrayStrengthZeroIsIdentity(t *testing.T) {
	img := image.Gray{
		Rect:   image.Rect(0, 0, 3, 1),
		Stride: 3,
		Pix:    []uint8{0x00, 0x80, 0xFF},
	}
	ref := image.Gray{
		Rect:   image.Rect(0, 0, 3, 1),
		Stride: 3,
		Pix:    []uint8{0x40, 0x80, 0xC0},
	}
	original := img
	res, err := FlatFieldGray(&img, &ref, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	utils.CompareGrayImages(t, &original, res)
	utils.CompareGrayImages(t, &original, &img)
}

func Test_FlatFieldRGBAGainIsSpatialAndHuePreserving(t *testing.T) {
	// Left reference sample is half as bright as the right one, so the left pixel must receive a gain twice as
	// large. The channels keep their ratios, therefore the hue is preserved.
	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	img.SetRGBA(0, 0, color.RGBA{R: 50, G: 100, B: 150, A: 255})
	img.SetRGBA(1, 0, color.RGBA{R: 50, G: 100, B: 150, A: 255})
	ref := image.NewRGBA(image.Rect(0, 0, 2, 1))
	ref.SetRGBA(0, 0, color.RGBA{R: 85, G: 85, B: 85, A: 255})
	ref.SetRGBA(1, 0, color.RGBA{R: 170, G: 170, B: 170, A: 255})

	res, err := FlatFieldRGBA(img, ref, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Mean reference luminance is (85 + 170) / 2 = 127.5, left gain = 127.5 / 85 = 1.5.
	left := res.RGBAAt(0, 0)
	if left != (color.RGBA{R: 75, G: 150, B: 225, A: 255}) {
		t.Errorf("left pixel = %v, want {75 150 225 255}", left)
	}
	right := res.RGBAAt(1, 0)
	if right != (color.RGBA{R: 38, G: 75, B: 113, A: 255}) {
		t.Errorf("right pixel = %v, want {38 75 113 255}", right)
	}
	if alpha := res.RGBAAt(0, 0).A; alpha != 255 {
		t.Errorf("alpha = %d, want 255", alpha)
	}
}

func Test_FlatFieldRGBAKeepsAlpha(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	img.SetRGBA(0, 0, color.RGBA{R: 40, G: 40, B: 40, A: 0x20})
	img.SetRGBA(1, 0, color.RGBA{R: 40, G: 40, B: 40, A: 0xC0})
	ref := image.NewRGBA(image.Rect(0, 0, 2, 1))
	ref.SetRGBA(0, 0, color.RGBA{R: 100, G: 100, B: 100, A: 255})
	ref.SetRGBA(1, 0, color.RGBA{R: 200, G: 200, B: 200, A: 255})

	res, err := FlatFieldRGBA(img, ref, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.RGBAAt(0, 0).A != 0x20 || res.RGBAAt(1, 0).A != 0xC0 {
		t.Errorf("alpha changed: got %d and %d", res.RGBAAt(0, 0).A, res.RGBAAt(1, 0).A)
	}
}

func Test_FlatFieldGrayZeroReferenceLeavesPixel(t *testing.T) {
	// A zero reference sample carries no illumination information; the pixel is left as is instead of being
	// divided by zero.
	img := image.NewGray(image.Rect(0, 0, 2, 1))
	img.SetGray(0, 0, color.Gray{Y: 30})
	img.SetGray(1, 0, color.Gray{Y: 30})
	ref := image.NewGray(image.Rect(0, 0, 2, 1))
	ref.SetGray(0, 0, color.Gray{Y: 0})
	ref.SetGray(1, 0, color.Gray{Y: 120})

	res, err := FlatFieldGray(img, ref, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := res.GrayAt(0, 0).Y; got != 30 {
		t.Errorf("zero reference pixel = %d, want unchanged 30", got)
	}
	// Mean of usable samples is 120, so the right pixel is unchanged as well.
	if got := res.GrayAt(1, 0).Y; got != 30 {
		t.Errorf("right pixel = %d, want 30", got)
	}
}

func Test_FlatFieldRGBAFullyTransparentReferenceLeavesPixel(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	img.SetRGBA(0, 0, color.RGBA{R: 60, G: 60, B: 60, A: 255})
	img.SetRGBA(1, 0, color.RGBA{R: 60, G: 60, B: 60, A: 255})
	ref := image.NewRGBA(image.Rect(0, 0, 2, 1))
	ref.SetRGBA(0, 0, color.RGBA{R: 200, G: 200, B: 200, A: 0})
	ref.SetRGBA(1, 0, color.RGBA{R: 200, G: 200, B: 200, A: 255})

	res, err := FlatFieldRGBA(img, ref, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := res.RGBAAt(0, 0); got.R != 60 || got.A != 255 {
		t.Errorf("transparent reference pixel = %v, want unchanged {60 60 60 255}", got)
	}
}

func Test_FlatFieldAllZeroReferenceIsCopy(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 2, 1))
	img.SetGray(0, 0, color.Gray{Y: 10})
	img.SetGray(1, 0, color.Gray{Y: 200})
	ref := image.NewGray(image.Rect(0, 0, 2, 1))
	original := *img

	res, err := FlatFieldGray(img, ref, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	utils.CompareGrayImages(t, &original, res)
}

func Test_FlatFieldSaturatedReferenceIsClamped(t *testing.T) {
	// A fully saturated reference has no headroom, so the gain is derived from the mean only and the corrected
	// image never overflows.
	img := image.NewGray(image.Rect(0, 0, 2, 1))
	img.SetGray(0, 0, color.Gray{Y: 240})
	img.SetGray(1, 0, color.Gray{Y: 240})
	ref := image.NewGray(image.Rect(0, 0, 2, 1))
	ref.SetGray(0, 0, color.Gray{Y: 255})
	ref.SetGray(1, 0, color.Gray{Y: 255})

	res, err := FlatFieldGray(img, ref, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Mean is 255, every gain is 1, so the image is unchanged and does not wrap around.
	utils.CompareGrayImages(t, img, res)
}

func Test_FlatFieldGrayClampsToMaxUint8(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 2, 1))
	img.SetGray(0, 0, color.Gray{Y: 250})
	img.SetGray(1, 0, color.Gray{Y: 5})
	ref := image.NewGray(image.Rect(0, 0, 2, 1))
	ref.SetGray(0, 0, color.Gray{Y: 10})
	ref.SetGray(1, 0, color.Gray{Y: 250})

	res, err := FlatFieldGray(img, ref, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := res.GrayAt(0, 0).Y; got != 255 {
		t.Errorf("bright pixel = %d, want clamped to 255", got)
	}
	if res.GrayAt(1, 0).Y == 0 {
		t.Errorf("dark pixel must not underflow to 0")
	}
}

func Test_FlatFieldUniformReferenceIsIdentity(t *testing.T) {
	// A perfectly uniform reference says the illumination is even, so the correction must leave the image as is.
	img := image.NewGray(image.Rect(0, 0, 3, 1))
	img.SetGray(0, 0, color.Gray{Y: 12})
	img.SetGray(1, 0, color.Gray{Y: 34})
	img.SetGray(2, 0, color.Gray{Y: 56})
	ref := image.NewGray(image.Rect(0, 0, 3, 1))
	for x := 0; x < 3; x++ {
		ref.SetGray(x, 0, color.Gray{Y: 178})
	}
	res, err := FlatFieldGray(img, ref, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	utils.CompareGrayImages(t, img, res)
}

func Test_FlatFieldPartialStrength(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 2, 1))
	img.SetGray(0, 0, color.Gray{Y: 40})
	img.SetGray(1, 0, color.Gray{Y: 40})
	ref := image.NewGray(image.Rect(0, 0, 2, 1))
	ref.SetGray(0, 0, color.Gray{Y: 100})
	ref.SetGray(1, 0, color.Gray{Y: 140})

	half, err := FlatFieldGray(img, ref, 0.5)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Mean is 120: the left pixel would get 48 and the right 34.29 at full strength, so at half strength the
	// results are 44 and 37 respectively, between the original 40 and the full correction.
	if got := half.GrayAt(0, 0).Y; got != 44 {
		t.Errorf("left pixel at half strength = %d, want 44", got)
	}
	if got := half.GrayAt(1, 0).Y; got != 37 {
		t.Errorf("right pixel at half strength = %d, want 37", got)
	}
}

func Test_FlatFieldSizeMismatchReturnsError(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 2, 1))
	ref := image.NewGray(image.Rect(0, 0, 3, 1))
	if _, err := FlatFieldGray(img, ref, 1); err == nil {
		t.Fatal("expected an error for a size mismatch")
	}
	if _, err := FlatFieldRGBA(image.NewRGBA(image.Rect(0, 0, 2, 2)), image.NewRGBA(image.Rect(0, 0, 2, 1)), 1); err == nil {
		t.Fatal("expected an error for a size mismatch")
	}
}

func Test_FlatFieldInvalidStrengthReturnsError(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 1, 1))
	ref := image.NewGray(image.Rect(0, 0, 1, 1))
	for _, strength := range []float64{-0.1, 1.1} {
		if _, err := FlatFieldGray(img, ref, strength); err == nil {
			t.Errorf("strength %v: expected an error", strength)
		}
	}
}

func Test_FlatFieldPreservesSubImageBounds(t *testing.T) {
	img := image.NewGray(image.Rect(4, 3, 7, 5))
	for y := 3; y < 5; y++ {
		for x := 4; x < 7; x++ {
			img.SetGray(x, y, color.Gray{Y: 40})
		}
	}
	ref := image.NewGray(image.Rect(10, 20, 13, 22))
	for y := 20; y < 22; y++ {
		for x := 10; x < 13; x++ {
			ref.SetGray(x, y, color.Gray{Y: 100})
		}
	}
	res, err := FlatFieldGray(img, ref, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Bounds() != img.Bounds() {
		t.Fatalf("bounds = %v, want %v", res.Bounds(), img.Bounds())
	}
	if got := res.GrayAt(4, 3).Y; got != 40 {
		t.Errorf("pixel at sub image origin = %d, want 40", got)
	}
}

func Test_FlatFieldTwoColumnIlluminationIsEqualised(t *testing.T) {
	// Two columns of the same flat object, one photographed with half illumination and one with full
	// illumination. The reference captures the illumination profile: the left reference column is half as bright as
	// the right one.
	const rows, cols = 4, 4
	img := image.NewRGBA(image.Rect(0, 0, cols, rows))
	ref := image.NewRGBA(image.Rect(0, 0, cols, rows))
	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			if x < cols/2 {
				ref.SetRGBA(x, y, color.RGBA{R: 102, G: 102, B: 102, A: 255})
				img.SetRGBA(x, y, color.RGBA{R: 60, G: 60, B: 60, A: 255})
			} else {
				ref.SetRGBA(x, y, color.RGBA{R: 204, G: 204, B: 204, A: 255})
				img.SetRGBA(x, y, color.RGBA{R: 120, G: 120, B: 120, A: 255})
			}
		}
	}
	res, err := FlatFieldRGBA(img, ref, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var leftSum, rightSum int
	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			pixel := res.RGBAAt(x, y)
			if x < cols/2 {
				leftSum += int(pixel.R)
			} else {
				rightSum += int(pixel.R)
			}
			if pixel.A != 255 {
				t.Fatalf("alpha at (%d, %d) = %d, want 255", x, y, pixel.A)
			}
		}
	}
	if leftSum != rightSum {
		t.Errorf("columns differ after correction: left sum = %d, right sum = %d", leftSum, rightSum)
	}
}

// -----------------------------Acceptance tests------------------------------------

func Test_Acceptance_FlatFieldGray(t *testing.T) {
	gray := setupTestCaseGray(t)
	// A synthetic reference with a radial falloff towards the corners, mirrored from the image size.
	ref := syntheticFlatField(gray.Bounds())
	corrected, err := FlatFieldGray(gray, ref, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	tearDownTestCase(t, corrected, "../res/effects/flatFieldGray.jpg")
}

func Test_Acceptance_FlatFieldRGBA(t *testing.T) {
	rgba := setupTestCaseRGBA(t)
	grayRef := syntheticFlatField(rgba.Bounds())
	ref := image.NewRGBA(grayRef.Bounds())
	for y := rgba.Bounds().Min.Y; y < rgba.Bounds().Max.Y; y++ {
		for x := rgba.Bounds().Min.X; x < rgba.Bounds().Max.X; x++ {
			gray := grayRef.GrayAt(x, y).Y
			ref.SetRGBA(x, y, color.RGBA{R: gray, G: gray, B: gray, A: 255})
		}
	}
	corrected, err := FlatFieldRGBA(rgba, ref, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	tearDownTestCase(t, corrected, "../res/effects/flatFieldRGBA.jpg")
}

// syntheticFlatField builds a reference image which is bright in the center and dims towards the corners, the kind
// of profile produced by lens vignetting.
func syntheticFlatField(bounds image.Rectangle) *image.Gray {
	ref := image.NewGray(bounds)
	size := bounds.Size()
	cx := float64(size.X-1) / 2
	cy := float64(size.Y-1) / 2
	maxDist := cx*cx + cy*cy
	for y := 0; y < size.Y; y++ {
		for x := 0; x < size.X; x++ {
			dx := float64(x) - cx
			dy := float64(y) - cy
			ratio := 1 - 0.6*(dx*dx+dy*dy)/maxDist
			ref.SetGray(x+bounds.Min.X, y+bounds.Min.Y, color.Gray{Y: uint8(255 * ratio)})
		}
	}
	return ref
}
