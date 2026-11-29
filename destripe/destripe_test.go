package destripe

import (
	"image"
	"image/color"
	"math"
	"os"
	"testing"

	"github.com/ernyoke/imger/imgio"
	"github.com/ernyoke/imger/utils"
)

// buildStripedGray creates an image on a uniform base color with horizontal
// or vertical stripes alternating every other line, plus a thin line running
// across the stripes that must remain distinguishable after correction.
func buildStripedGray(width, height int, direction Direction, base, stripeDelta, lineValue uint8, lineIndex int) *image.Gray {
	img := image.NewGray(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			value := base
			if direction == Horizontal && y%2 == 1 {
				value = base + stripeDelta
			}
			if direction == Vertical && x%2 == 1 {
				value = base + stripeDelta
			}
			if direction == Horizontal && x == lineIndex {
				value = lineValue
			}
			if direction == Vertical && y == lineIndex {
				value = lineValue
			}
			img.SetGray(x, y, color.Gray{Y: value})
		}
	}
	return img
}

// rowProfileGray returns the mean value of each row.
func rowProfileGray(img *image.Gray) []float64 {
	size := img.Bounds().Size()
	profile := make([]float64, size.Y)
	for y := 0; y < size.Y; y++ {
		var sum float64
		for x := 0; x < size.X; x++ {
			sum += float64(img.GrayAt(x, y).Y)
		}
		profile[y] = sum / float64(size.X)
	}
	return profile
}

// rgbaRowProfile returns the mean value of each row for one RGBA channel,
// where 0 is red, 1 is green and 2 is blue.
func rgbaRowProfile(img *image.RGBA, channel int) []float64 {
	size := img.Bounds().Size()
	profile := make([]float64, size.Y)
	for y := 0; y < size.Y; y++ {
		var sum float64
		for x := 0; x < size.X; x++ {
			pixel := img.RGBAAt(x, y)
			switch channel {
			case 0:
				sum += float64(pixel.R)
			case 1:
				sum += float64(pixel.G)
			default:
				sum += float64(pixel.B)
			}
		}
		profile[y] = sum / float64(size.X)
	}
	return profile
}

// evenOddDifference returns the absolute difference between the means of the
// even and odd entries of a profile. It measures the brightness alternation
// between every other line.
func evenOddDifference(profile []float64) float64 {
	var evenSum, oddSum float64
	var evenCount, oddCount int
	for i, value := range profile {
		if i%2 == 0 {
			evenSum += value
			evenCount++
		} else {
			oddSum += value
			oddCount++
		}
	}
	return math.Abs(evenSum/float64(evenCount) - oddSum/float64(oddCount))
}

func profileRMS(profile []float64) float64 {
	var sum float64
	for _, value := range profile {
		sum += value * value
	}
	return math.Sqrt(sum / float64(len(profile)))
}

// centeredRMS returns the RMS of the profile after subtracting its mean, so
// the constant brightness level does not hide changes of the periodic
// component.
func centeredRMS(profile []float64) float64 {
	var sum float64
	for _, value := range profile {
		sum += value
	}
	mean := sum / float64(len(profile))
	var energy float64
	for _, value := range profile {
		energy += (value - mean) * (value - mean)
	}
	return math.Sqrt(energy / float64(len(profile)))
}

// --------------------------------Unit tests---------------------------------------

// Requirement 3: on a uniform base with every other line alternating, the
// inter-line brightness difference must shrink strongly while a thin line
// running across the stripes stays visible.
func Test_SuppressStripesGray_Horizontal(t *testing.T) {
	const (
		width       = 16
		height      = 16
		base        = uint8(128)
		stripeDelta = uint8(20)
		lineValue   = uint8(40)
		lineIndex   = 5
	)
	img := buildStripedGray(width, height, Horizontal, base, stripeDelta, lineValue, lineIndex)

	result, period, err := SuppressStripesGray(img, Horizontal, 2, 4, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !utils.IsEqualFloat64(period, 2.0) {
		t.Errorf("expected estimated period 2.0, got %f", period)
	}
	if !result.Bounds().Eq(img.Bounds()) {
		t.Errorf("bounds changed: expected %v, got %v", img.Bounds(), result.Bounds())
	}

	before := evenOddDifference(rowProfileGray(img))
	after := evenOddDifference(rowProfileGray(result))
	if after >= before*0.1 {
		t.Errorf("stripe contrast not suppressed enough: before %f, after %f", before, after)
	}
	if after > 1.0 {
		t.Errorf("residual inter-line difference too large: %f", after)
	}

	// The thin vertical line must remain visible: its pixels stay clearly
	// darker than the surrounding uniform area.
	var lineSum, neighborSum float64
	for y := 0; y < height; y++ {
		lineSum += float64(result.GrayAt(lineIndex, y).Y)
		neighborSum += float64(result.GrayAt(lineIndex+1, y).Y)
	}
	lineMean := lineSum / float64(height)
	neighborMean := neighborSum / float64(height)
	if neighborMean-lineMean < 40 {
		t.Errorf("vertical thin line lost after correction: line mean %f, neighbor mean %f", lineMean, neighborMean)
	}

	// The input image must not be modified.
	original := buildStripedGray(width, height, Horizontal, base, stripeDelta, lineValue, lineIndex)
	for i := range original.Pix {
		if original.Pix[i] != img.Pix[i] {
			t.Fatal("input image was modified")
		}
	}
}

// The same guarantees hold for vertical stripes; the preserved detail is then
// a thin horizontal line.
func Test_SuppressStripesGray_Vertical(t *testing.T) {
	const (
		width       = 24
		height      = 18
		base        = uint8(110)
		stripeDelta = uint8(16)
		lineValue   = uint8(220)
		lineIndex   = 7
	)
	img := buildStripedGray(width, height, Vertical, base, stripeDelta, lineValue, lineIndex)

	result, period, err := SuppressStripesGray(img, Vertical, 2, 4, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !utils.IsEqualFloat64(period, 2.0) {
		t.Errorf("expected estimated period 2.0, got %f", period)
	}
	if !result.Bounds().Eq(img.Bounds()) {
		t.Errorf("bounds changed: expected %v, got %v", img.Bounds(), result.Bounds())
	}

	size := result.Bounds().Size()
	columnProfile := make([]float64, size.X)
	for x := 0; x < size.X; x++ {
		var sum float64
		for y := 0; y < size.Y; y++ {
			sum += float64(result.GrayAt(x, y).Y)
		}
		columnProfile[x] = sum / float64(size.Y)
	}
	if evenOddDifference(columnProfile) > 1.0 {
		t.Errorf("vertical stripe contrast not suppressed: %f", evenOddDifference(columnProfile))
	}

	var lineSum, neighborSum float64
	for x := 0; x < size.X; x++ {
		lineSum += float64(result.GrayAt(x, lineIndex).Y)
		neighborSum += float64(result.GrayAt(x, lineIndex+1).Y)
	}
	if lineSum/float64(size.X)-neighborSum/float64(size.X) < 40 {
		t.Error("horizontal thin line lost after correction")
	}
}

// Requirement 2: an image without stripes is returned unchanged (period 0).
func Test_SuppressStripesGray_NoStripe(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 12, 10))
	for i := range img.Pix {
		img.Pix[i] = 90
	}

	result, period, err := SuppressStripesGray(img, Horizontal, 2, 4, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if period != 0 {
		t.Errorf("expected period 0 for a stripe free image, got %f", period)
	}
	utils.CompareGrayImages(t, img, result)
}

// Local detail without periodicity must not be treated as a stripe.
func Test_SuppressStripesGray_NonPeriodicDetail(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 12, 10))
	for i := range img.Pix {
		img.Pix[i] = 100
	}
	// Both anomalies sit in the same row, so they cannot introduce an
	// every-other-line alternation in the row profile.
	img.SetGray(3, 4, color.Gray{Y: 10})
	img.SetGray(8, 4, color.Gray{Y: 200})

	result, period, err := SuppressStripesGray(img, Horizontal, 2, 4, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if period != 0 {
		t.Errorf("expected period 0 for non periodic detail, got %f", period)
	}
	utils.CompareGrayImages(t, img, result)
}

// Requirement 2: images too small along the repetition axis are rejected
// instead of producing undefined output.
func Test_SuppressStripesGray_TinyImage(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 8, 2))
	if _, _, err := SuppressStripesGray(img, Horizontal, 2, 4, 1); err == nil {
		t.Error("expected error for an image smaller than minPeriod + 1 rows")
	}

	tallEnough := image.NewGray(image.Rect(0, 0, 1, 4))
	if _, _, err := SuppressStripesGray(tallEnough, Horizontal, 2, 4, 1); err != nil {
		t.Errorf("single column images are valid for horizontal stripes, got: %v", err)
	}
	if _, _, err := SuppressStripesGray(tallEnough, Vertical, 2, 4, 1); err == nil {
		t.Error("expected error for vertical stripes on a single column image")
	}
}

// Requirement 2: illegal parameter ranges have a defined error behavior.
func Test_SuppressStripesGray_InvalidParams(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 16, 16))

	if _, _, err := SuppressStripesGray(nil, Horizontal, 2, 4, 1); err == nil {
		t.Error("expected error for nil image")
	}
	var nilRGBA *image.RGBA
	if _, _, err := SuppressStripesRGBA(nilRGBA, Horizontal, 2, 4, 1); err == nil {
		t.Error("expected error for a typed nil RGBA image")
	}
	var nilGray *image.Gray
	if _, _, err := SuppressStripesGray(nilGray, Horizontal, 2, 4, 1); err == nil {
		t.Error("expected error for a typed nil Gray image")
	}
	if _, _, err := SuppressStripesGray(img, Direction(42), 2, 4, 1); err == nil {
		t.Error("expected error for invalid direction")
	}
	if _, _, err := SuppressStripesGray(img, Horizontal, 1, 4, 1); err == nil {
		t.Error("expected error when minPeriod is below 2")
	}
	if _, _, err := SuppressStripesGray(img, Horizontal, math.NaN(), 4, 1); err == nil {
		t.Error("expected error for NaN period")
	}
	if _, _, err := SuppressStripesGray(img, Horizontal, math.Inf(1), 4, 1); err == nil {
		t.Error("expected error for infinite period")
	}
	if _, _, err := SuppressStripesGray(img, Horizontal, 6, 4, 1); err == nil {
		t.Error("expected error when maxPeriod is below minPeriod")
	}
	if _, _, err := SuppressStripesGray(img, Horizontal, 2, 4, -0.1); err == nil {
		t.Error("expected error for negative strength")
	}
	if _, _, err := SuppressStripesGray(img, Horizontal, 2, 4, 1.5); err == nil {
		t.Error("expected error for strength above 1")
	}
}

// Requirement 2: non integer periods are handled by reporting the closest
// estimable period while still suppressing the periodic component.
func Test_SuppressStripesGray_NonIntegerPeriod(t *testing.T) {
	const width, height = 24, 20
	img := image.NewGray(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		brightness := 128 + 15.0*math.Sin(2*math.Pi*float64(y)/3.7)
		for x := 0; x < width; x++ {
			img.SetGray(x, y, color.Gray{Y: uint8(math.Round(utils.ClampF64(brightness, 0, 255)))})
		}
	}

	result, period, err := SuppressStripesGray(img, Horizontal, 3, 5, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if period < 3 || period > 5 {
		t.Errorf("estimated period %f outside the requested [3, 5] range", period)
	}
	if math.Abs(period-3.7) > 0.3 {
		t.Errorf("expected estimated period close to the true 3.7, got %f", period)
	}
	before := centeredRMS(rowProfileGray(img))
	after := centeredRMS(rowProfileGray(result))
	if after >= before*0.6 {
		t.Errorf("periodic component not sufficiently suppressed: rms before %f, after %f", before, after)
	}
}

// Requirement 2: identical inputs and parameters must produce identical
// results, including when the output is requested at reduced strength.
func Test_SuppressStripesGray_ReproducibleAndStrength(t *testing.T) {
	img := buildStripedGray(16, 16, Horizontal, 128, 20, 40, 5)

	first, periodFirst, err := SuppressStripesGray(img, Horizontal, 2, 4, 0.5)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	second, periodSecond, err := SuppressStripesGray(img, Horizontal, 2, 4, 0.5)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if periodFirst != periodSecond {
		t.Errorf("estimated periods differ between runs: %f vs %f", periodFirst, periodSecond)
	}
	utils.CompareGrayImages(t, first, second)

	before := evenOddDifference(rowProfileGray(img))
	half := evenOddDifference(rowProfileGray(first))
	if half <= 0 || half >= before {
		t.Errorf("partial strength should reduce but not remove the stripes: before %f, after %f", before, half)
	}

	full, _, err := SuppressStripesGray(img, Horizontal, 2, 4, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if evenOddDifference(rowProfileGray(full)) >= half {
		t.Error("full strength should suppress more than half strength")
	}

	zero, zeroPeriod, err := SuppressStripesGray(img, Horizontal, 2, 4, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if zeroPeriod != 0 {
		t.Errorf("strength 0 should report period 0, got %f", zeroPeriod)
	}
	utils.CompareGrayImages(t, img, zero)
}

// RGBA correction preserves size, bounds and the alpha channel.
func Test_SuppressStripesRGBA_AlphaAndBounds(t *testing.T) {
	const width, height = 12, 10
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			alpha := uint8(128)
			if x == width-1 {
				alpha = 0
			}
			if y%2 == 0 {
				img.SetRGBA(x, y, color.RGBA{R: 120, G: 130, B: 140, A: alpha})
			} else {
				img.SetRGBA(x, y, color.RGBA{R: 140, G: 150, B: 160, A: alpha})
			}
		}
	}

	result, periods, err := SuppressStripesRGBA(img, Horizontal, 2, 4, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.Bounds().Eq(img.Bounds()) {
		t.Fatalf("bounds changed: expected %v, got %v", img.Bounds(), result.Bounds())
	}
	for c, period := range periods {
		if !utils.IsEqualFloat64(period, 2.0) {
			t.Errorf("channel %d: expected estimated period 2.0, got %f", c, period)
		}
	}
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			if result.RGBAAt(x, y).A != img.RGBAAt(x, y).A {
				t.Errorf("alpha changed at (%d, %d): expected %d, got %d",
					x, y, img.RGBAAt(x, y).A, result.RGBAAt(x, y).A)
			}
		}
	}

	// Repeated calls are reproducible.
	again, _, err := SuppressStripesRGBA(img, Horizontal, 2, 4, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	utils.CompareRGBAImages(t, result, again)
}

// A stripe free RGBA image is returned byte for byte unchanged with zero
// periods.
func Test_SuppressStripesRGBA_NoStripe(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 12, 10))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i] = 50
		img.Pix[i+1] = 80
		img.Pix[i+2] = 110
		img.Pix[i+3] = 255
	}

	result, periods, err := SuppressStripesRGBA(img, Horizontal, 2, 4, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for c, period := range periods {
		if period != 0 {
			t.Errorf("channel %d: expected period 0, got %f", c, period)
		}
	}
	utils.CompareRGBAImages(t, img, result)
}

// Vertical RGBA stripes are detected along the X axis while the alpha
// channel is preserved.
func Test_SuppressStripesRGBA_Vertical(t *testing.T) {
	const width, height = 16, 12
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			r, g, b := uint8(100), uint8(110), uint8(120)
			if x%2 == 1 {
				r, g, b = 120, 130, 140
			}
			img.SetRGBA(x, y, color.RGBA{R: r, G: g, B: b, A: 200})
		}
	}

	result, periods, err := SuppressStripesRGBA(img, Vertical, 2, 4, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for c, period := range periods {
		if !utils.IsEqualFloat64(period, 2.0) {
			t.Errorf("channel %d: expected period 2.0, got %f", c, period)
		}
	}
	size := result.Bounds().Size()
	columnProfile := make([]float64, size.X)
	for x := 0; x < size.X; x++ {
		var sum float64
		for y := 0; y < size.Y; y++ {
			sum += float64(result.RGBAAt(x, y).R)
		}
		columnProfile[x] = sum / float64(size.Y)
	}
	if evenOddDifference(columnProfile) > 1.0 {
		t.Errorf("vertical stripe contrast not suppressed: %f", evenOddDifference(columnProfile))
	}
	for y := 0; y < size.Y; y++ {
		for x := 0; x < size.X; x++ {
			if result.RGBAAt(x, y).A != 200 {
				t.Fatalf("alpha changed at (%d, %d)", x, y)
			}
		}
	}
}

// Strength 0 returns the RGBA input unchanged with zero periods.
func Test_SuppressStripesRGBA_ZeroStrength(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 12, 10))
	for y := 0; y < 10; y++ {
		for x := 0; x < 12; x++ {
			if y%2 == 1 {
				img.SetRGBA(x, y, color.RGBA{R: 140, G: 140, B: 140, A: 255})
			} else {
				img.SetRGBA(x, y, color.RGBA{R: 100, G: 100, B: 100, A: 255})
			}
		}
	}

	result, periods, err := SuppressStripesRGBA(img, Horizontal, 2, 4, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for c, period := range periods {
		if period != 0 {
			t.Errorf("channel %d: expected period 0 at strength 0, got %f", c, period)
		}
	}
	utils.CompareRGBAImages(t, img, result)
}

// A stripe present in only one channel is removed there while the other
// channels stay untouched.
func Test_SuppressStripesRGBA_PerChannel(t *testing.T) {
	const width, height = 12, 10
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			r := uint8(100)
			if y%2 == 1 {
				r = 130
			}
			img.SetRGBA(x, y, color.RGBA{R: r, G: 90, B: 70, A: 255})
		}
	}

	result, periods, err := SuppressStripesRGBA(img, Horizontal, 2, 4, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if periods[0] != 2.0 {
		t.Errorf("red channel: expected period 2.0, got %f", periods[0])
	}
	if periods[1] != 0 || periods[2] != 0 {
		t.Errorf("uniform channels must report period 0, got %v", periods)
	}
	after := evenOddDifference(rgbaRowProfile(result, 0))
	if after > 1.0 {
		t.Errorf("red stripe not suppressed: %f", after)
	}
	// Uniform green and blue must be byte identical to the input.
	size := result.Bounds().Size()
	for y := 0; y < size.Y; y++ {
		for x := 0; x < size.X; x++ {
			original := img.RGBAAt(x, y)
			actual := result.RGBAAt(x, y)
			if actual.G != original.G || actual.B != original.B {
				t.Fatalf("uniform channel changed at (%d, %d)", x, y)
			}
		}
	}
}

// -----------------------------Acceptance tests------------------------------------

func setupRGBA(t *testing.T) *image.RGBA {
	path := "../res/girl.jpg"
	img, err := imgio.ImreadRGBA(path)
	if err != nil {
		t.Fatalf("could not read image from path: %s", path)
	}
	return img
}

// addHorizontalStripes overlays every other line with a periodic brightness
// modulation on top of the real test image.
func addHorizontalStripes(img *image.RGBA) *image.RGBA {
	size := img.Bounds().Size()
	striped := image.NewRGBA(img.Rect)
	utils.ForEachPixel(size, func(x, y int) {
		pixel := img.RGBAAt(x, y)
		if y%2 == 1 {
			pixel.R = uint8(utils.ClampF64(float64(pixel.R)+18, 0, 255))
			pixel.G = uint8(utils.ClampF64(float64(pixel.G)+18, 0, 255))
			pixel.B = uint8(utils.ClampF64(float64(pixel.B)+18, 0, 255))
		}
		striped.SetRGBA(x, y, pixel)
	})
	return striped
}

func Test_Acceptance_SuppressStripesRGBA(t *testing.T) {
	original := setupRGBA(t)
	striped := addHorizontalStripes(original)

	corrected, periods, err := SuppressStripesRGBA(striped, Horizontal, 2, 4, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !corrected.Bounds().Eq(striped.Bounds()) {
		t.Fatalf("bounds changed: expected %v, got %v", striped.Bounds(), corrected.Bounds())
	}
	// With an odd image height (403 rows), an exact period of 2 does not lie
	// on the DFT grid, so the refined estimate has to be close rather than
	// exact.
	for channel, period := range periods {
		if math.Abs(period-2.0) > 0.1 {
			t.Errorf("channel %d: expected period close to 2.0, got %f", channel, period)
		}
	}

	// The correction must substantially reduce the every other row
	// brightness alternation while keeping the alpha channel intact.
	before := evenOddDifference(rgbaRowProfile(striped, 0))
	after := evenOddDifference(rgbaRowProfile(corrected, 0))
	if after >= before*0.25 {
		t.Errorf("stripe contrast not suppressed enough: before %f, after %f", before, after)
	}
	size := corrected.Bounds().Size()
	for y := 0; y < size.Y; y++ {
		for x := 0; x < size.X; x++ {
			if corrected.RGBAAt(x, y).A != striped.RGBAAt(x, y).A {
				t.Fatalf("alpha changed at (%d, %d)", x, y)
			}
		}
	}

	if err := os.MkdirAll("../res/destripe", 0o755); err != nil {
		t.Fatalf("could not create output directory: %v", err)
	}
	if err := imgio.Imwrite(striped, "../res/destripe/stripedRGBA.png"); err != nil {
		t.Errorf("could not write striped image: %v", err)
	}
	if err := imgio.Imwrite(corrected, "../res/destripe/correctedRGBA.png"); err != nil {
		t.Errorf("could not write corrected image: %v", err)
	}
}
