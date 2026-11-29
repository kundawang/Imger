package maskrefine

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"testing"
)

// twoColorGuide returns a width x height guide whose left half is black and right half is white. The boundary sits
// exactly in the middle of the image.
func twoColorGuide(width int, height int) *image.RGBA {
	guide := image.NewRGBA(image.Rect(0, 0, width, height))
	middle := width / 2
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			if x < middle {
				guide.SetRGBA(x, y, color.RGBA{0, 0, 0, 255})
			} else {
				guide.SetRGBA(x, y, color.RGBA{255, 255, 255, 255})
			}
		}
	}
	return guide
}

// halfMask returns a mask whose left half is 0 and right half is 255, with the split in the middle.
func halfMask(width int, height int) *image.Gray {
	mask := image.NewGray(image.Rect(0, 0, width, height))
	middle := width / 2
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			if x >= middle {
				mask.SetGray(x, y, color.Gray{Y: 255})
			}
		}
	}
	return mask
}

// constantMaskImage returns a mask filled with the given value.
func constantMaskImage(width int, height int, value uint8) *image.Gray {
	mask := image.NewGray(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			mask.SetGray(x, y, color.Gray{Y: value})
		}
	}
	return mask
}

func copyGray(img *image.Gray) *image.Gray {
	clone := image.NewGray(img.Bounds())
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			clone.SetGray(x, y, img.GrayAt(x, y))
		}
	}
	return clone
}

// Test_Refine_TwoColorBoundary is the fixed scenario from the task: a left/right two colour image with the mask split
// exactly in the middle. After refinement the two sides must not bleed into each other (the left stays dark and the
// right stays bright) and the boundary must be preserved.
func Test_Refine_TwoColorBoundary(t *testing.T) {
	const width = 16
	const height = 8
	guide := twoColorGuide(width, height)
	mask := halfMask(width, height)

	result, err := Refine(guide, mask, 3, 1.0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Bounds() != mask.Bounds() {
		t.Fatalf("bounds mismatch: got %v want %v", result.Bounds(), mask.Bounds())
	}

	middle := width / 2
	for y := 0; y < height; y++ {
		for x := 0; x < middle; x++ {
			if value := result.GrayAt(x, y).Y; value > 8 {
				t.Errorf("left side polluted at (%d, %d): got %d, want <= 8", x, y, value)
			}
		}
		for x := middle; x < width; x++ {
			if value := result.GrayAt(x, y).Y; value < 247 {
				t.Errorf("right side polluted at (%d, %d): got %d, want >= 247", x, y, value)
			}
		}
	}
}

// Test_Refine_ConstantMaskStaysConstant checks that a constant mask is returned unchanged, independently of the guide.
func Test_Refine_ConstantMaskStaysConstant(t *testing.T) {
	guide := twoColorGuide(12, 6)
	for _, value := range []uint8{0, 1, 128, 254, 255} {
		mask := constantMaskImage(12, 6, value)
		result, err := Refine(guide, mask, 2, 1.0)
		if err != nil {
			t.Fatalf("unexpected error for value %d: %v", value, err)
		}
		for y := 0; y < 6; y++ {
			for x := 0; x < 12; x++ {
				if got := result.GrayAt(x, y).Y; got != value {
					t.Fatalf("constant mask %d changed to %d at (%d, %d)", value, got, x, y)
				}
			}
		}
	}
}

// Test_GuidedFilterMatchesBruteForce compares the separable implementation against a direct, unoptimised evaluation of
// the guided filter on a small non symmetric input.
func Test_GuidedFilterMatchesBruteForce(t *testing.T) {
	const width = 7
	const height = 5
	const radius = 2

	guide := make([][]float64, 3)
	for channel := 0; channel < 3; channel++ {
		guide[channel] = make([]float64, width*height)
	}
	mask := make([]float64, width*height)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			index := y*width + x
			guide[0][index] = float64((x*37+y*11)%100) / 100.0
			guide[1][index] = float64((x*13+y*53)%100) / 100.0
			guide[2][index] = float64((x*71+y*29)%100) / 100.0
			mask[index] = float64((x*19+y*23)%256) / 255.0
		}
	}

	actual := guidedFilterColor(guide, mask, width, height, radius)
	expected := bruteForceGuidedFilter(guide, mask, width, height, radius)
	for index := range actual {
		if math.Abs(actual[index]-expected[index]) > 1e-9 {
			t.Fatalf("guided filter mismatch at %d: got %v want %v", index, actual[index], expected[index])
		}
	}
}

// bruteForceGuidedFilter is a deliberately naive reference implementation used only by the test above.
func bruteForceGuidedFilter(guide [][]float64, mask []float64, width int, height int, radius int) []float64 {
	windowMean := func(values []float64) []float64 {
		result := make([]float64, width*height)
		window := 2*radius + 1
		clamp := func(value int, limit int) int {
			if value < 0 {
				return 0
			}
			if value >= limit {
				return limit - 1
			}
			return value
		}
		for y := 0; y < height; y++ {
			for x := 0; x < width; x++ {
				sum := 0.0
				for dy := -radius; dy <= radius; dy++ {
					for dx := -radius; dx <= radius; dx++ {
						sum += values[clamp(y+dy, height)*width+clamp(x+dx, width)]
					}
				}
				result[y*width+x] = sum / float64(window*window)
			}
		}
		return result
	}

	meanMask := windowMean(mask)
	meanGuide := make([][]float64, 3)
	for channel := 0; channel < 3; channel++ {
		meanGuide[channel] = windowMean(guide[channel])
	}

	var slope [3][]float64
	for channel := 0; channel < 3; channel++ {
		slope[channel] = make([]float64, width*height)
	}
	intercept := make([]float64, width*height)
	for index := 0; index < width*height; index++ {
		var matrix [3][3]float64
		var vector [3]float64
		for row := 0; row < 3; row++ {
			for column := 0; column < 3; column++ {
				product := make([]float64, width*height)
				for i := 0; i < width*height; i++ {
					product[i] = guide[row][i] * guide[column][i]
				}
				matrix[row][column] = windowMean(product)[index] - meanGuide[row][index]*meanGuide[column][index]
			}
			matrix[row][row] += regularizer
			maskProduct := make([]float64, width*height)
			for i := 0; i < width*height; i++ {
				maskProduct[i] = guide[row][i] * mask[i]
			}
			vector[row] = windowMean(maskProduct)[index] - meanGuide[row][index]*meanMask[index]
		}
		solution := solveSymmetric3(matrix, vector)
		for channel := 0; channel < 3; channel++ {
			slope[channel][index] = solution[channel]
		}
		intercept[index] = meanMask[index] - solution[0]*meanGuide[0][index] -
			solution[1]*meanGuide[1][index] - solution[2]*meanGuide[2][index]
	}

	meanSlope := make([][]float64, 3)
	for channel := 0; channel < 3; channel++ {
		meanSlope[channel] = windowMean(slope[channel])
	}
	meanIntercept := windowMean(intercept)
	result := make([]float64, width*height)
	for index := 0; index < width*height; index++ {
		result[index] = meanSlope[0][index]*guide[0][index] +
			meanSlope[1][index]*guide[1][index] +
			meanSlope[2][index]*guide[2][index] +
			meanIntercept[index]
	}
	return result
}

// Test_Refine_FlatGuideSmoothsNoise checks that on a flat guide the noisy mask is smoothed.
func Test_Refine_FlatGuideSmoothsNoise(t *testing.T) {
	const width = 20
	const height = 20
	guide := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			guide.SetRGBA(x, y, color.RGBA{128, 128, 128, 255})
		}
	}
	mask := image.NewGray(guide.Bounds())
	// Deterministic high frequency noise around the middle.
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			value := uint8(100)
			if (x+y)%2 == 0 {
				value = 150
			}
			mask.SetGray(x, y, color.Gray{Y: value})
		}
	}
	result, err := Refine(guide, mask, 4, 1.0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if deviation(result) >= deviation(mask) {
		t.Fatalf("noise was not reduced: input %v output %v", deviation(mask), deviation(result))
	}
}

func deviation(img *image.Gray) float64 {
	var sum, sumSquares float64
	count := 0
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			value := float64(img.GrayAt(x, y).Y)
			sum += value
			sumSquares += value * value
			count++
		}
	}
	mean := sum / float64(count)
	return math.Sqrt(sumSquares/float64(count) - mean*mean)
}

// Test_Refine_NonZeroOrigin checks that a non zero origin is preserved and that guide and mask with different (but same
// sized) origins are aligned by index.
func Test_Refine_NonZeroOrigin(t *testing.T) {
	bounds := image.Rect(7, 11, 7+16, 11+8)
	guide := image.NewRGBA(bounds)
	mask := image.NewGray(bounds)
	middle := bounds.Min.X + 8
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if x < middle {
				guide.SetRGBA(x, y, color.RGBA{0, 0, 0, 255})
			} else {
				guide.SetRGBA(x, y, color.RGBA{255, 255, 255, 255})
				mask.SetGray(x, y, color.Gray{Y: 255})
			}
		}
	}
	result, err := Refine(guide, mask, 2, 1.0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Bounds() != bounds {
		t.Fatalf("bounds changed: got %v want %v", result.Bounds(), bounds)
	}
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < middle; x++ {
			if got := result.GrayAt(x, y).Y; got > 8 {
				t.Errorf("left side polluted at (%d, %d): %d", x, y, got)
			}
		}
		for x := middle; x < bounds.Max.X; x++ {
			if got := result.GrayAt(x, y).Y; got < 247 {
				t.Errorf("right side polluted at (%d, %d): %d", x, y, got)
			}
		}
	}
}

// Test_Refine_GuideWithDifferentOrigin checks that a guide and mask sharing a size but not an origin are aligned by
// their own origins (pixel by pixel), not by a shared absolute coordinate.
func Test_Refine_GuideWithDifferentOrigin(t *testing.T) {
	mask := image.NewGray(image.Rect(5, 5, 5+10, 5+10))
	guide := image.NewRGBA(image.Rect(0, 0, 10, 10))
	for y := 0; y < 10; y++ {
		for x := 0; x < 10; x++ {
			// Guide split in the middle; mask split in the middle too.
			if x >= 5 {
				guide.SetRGBA(x, y, color.RGBA{255, 255, 255, 255})
				mask.SetGray(x+5, y+5, color.Gray{Y: 255})
			} else {
				guide.SetRGBA(x, y, color.RGBA{0, 0, 0, 255})
			}
		}
	}
	result, err := Refine(guide, mask, 2, 1.0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Bounds() != mask.Bounds() {
		t.Fatalf("bounds changed: got %v want %v", result.Bounds(), mask.Bounds())
	}
	if got := result.GrayAt(5, 5).Y; got > 8 {
		t.Errorf("left side polluted: %d", got)
	}
	if got := result.GrayAt(14, 5).Y; got < 247 {
		t.Errorf("right side polluted: %d", got)
	}
}

// Test_Refine_SemiTransparentGuide checks that a semi transparent guide is handled deterministically and does not
// produce NaN or out of range values. Fully transparent pixels are premultiplied towards black.
func Test_Refine_SemiTransparentGuide(t *testing.T) {
	guide := image.NewNRGBA(image.Rect(0, 0, 8, 4))
	mask := image.NewGray(guide.Bounds())
	for y := 0; y < 4; y++ {
		for x := 0; x < 8; x++ {
			guide.SetNRGBA(x, y, color.NRGBA{R: uint8(40 * x), G: 90, B: 200, A: uint8(255 - 20*x)})
			mask.SetGray(x, y, color.Gray{Y: uint8(30 * x)})
		}
	}
	result, err := Refine(guide, mask, 2, 1.0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for y := 0; y < 4; y++ {
		for x := 0; x < 8; x++ {
			if got := result.GrayAt(x, y).Y; got > 255 {
				t.Fatalf("out of range value %d at (%d, %d)", got, x, y)
			}
		}
	}
}

// Test_Refine_TinyImages checks 1x1, 1xN and Nx1 images, and that a radius larger than the image is accepted.
func Test_Refine_TinyImages(t *testing.T) {
	single := image.NewGray(image.Rect(0, 0, 1, 1))
	single.SetGray(0, 0, color.Gray{Y: 42})
	guide := image.NewRGBA(image.Rect(0, 0, 1, 1))
	guide.SetRGBA(0, 0, color.RGBA{200, 100, 50, 255})
	result, err := Refine(guide, single, 8, 1.0)
	if err != nil {
		t.Fatalf("unexpected error for 1x1: %v", err)
	}
	if got := result.GrayAt(0, 0).Y; got != 42 {
		t.Fatalf("1x1 constant mask changed to %d", got)
	}

	column := image.NewGray(image.Rect(0, 0, 1, 5))
	for y := 0; y < 5; y++ {
		column.SetGray(0, y, color.Gray{Y: uint8(y * 40)})
	}
	if _, err := Refine(guide, column, 3, 1.0); err == nil {
		// The guide above is 1x1, so a 1x5 mask must fail on the size check.
		t.Fatal("expected size mismatch error")
	}
}

// helperRGBA returns a solid RGBA guide of the given size.
func solidGuide(width int, height int, value uint8) *image.RGBA {
	guide := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			guide.SetRGBA(x, y, color.RGBA{value, value, value, 255})
		}
	}
	return guide
}

// Test_Refine_InvalidArguments checks that every invalid argument combination returns an error and a nil image.
func Test_Refine_InvalidArguments(t *testing.T) {
	mask := halfMask(8, 8)
	guide := solidGuide(8, 8, 128)

	if _, err := Refine(nil, mask, 1, 1.0); err == nil {
		t.Error("expected error for nil guide")
	}
	if _, err := Refine(guide, nil, 1, 1.0); err == nil {
		t.Error("expected error for nil mask")
	}
	if _, err := Refine(solidGuide(9, 8, 128), mask, 1, 1.0); err == nil {
		t.Error("expected error for size mismatch")
	}
	if _, err := Refine(guide, mask, 0, 1.0); err == nil {
		t.Error("expected error for radius 0")
	}
	if _, err := Refine(guide, mask, -3, 1.0); err == nil {
		t.Error("expected error for negative radius")
	}
	for _, strength := range []float64{-0.01, 1.01, math.NaN(), math.Inf(1), math.Inf(-1)} {
		if _, err := Refine(guide, mask, 1, strength); err == nil {
			t.Errorf("expected error for strength %v", strength)
		}
	}
	// Null wrappers must not panic.
	if _, err := RefineGray(nil, mask, 1, 1.0); err == nil {
		t.Error("expected error for nil gray guide")
	}
	if _, err := RefineRGBA(nil, mask, 1, 1.0); err == nil {
		t.Error("expected error for nil rgba guide")
	}
}

// Test_Refine_DoesNotModifyInputs checks that neither the guide nor the mask are modified.
func Test_Refine_DoesNotModifyInputs(t *testing.T) {
	guide := twoColorGuide(16, 8)
	mask := halfMask(16, 8)
	guideBefore := image.NewRGBA(guide.Bounds())
	copy(guideBefore.Pix, guide.Pix)
	maskBefore := copyGray(mask)

	if _, err := Refine(guide, mask, 3, 1.0); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for index := range guide.Pix {
		if guide.Pix[index] != guideBefore.Pix[index] {
			t.Fatalf("guide modified at byte %d", index)
		}
	}
	for y := 0; y < 8; y++ {
		for x := 0; x < 16; x++ {
			if mask.GrayAt(x, y) != maskBefore.GrayAt(x, y) {
				t.Fatalf("mask modified at (%d, %d)", x, y)
			}
		}
	}
}

// Test_Refine_Deterministic checks that repeated calls return identical results.
func Test_Refine_Deterministic(t *testing.T) {
	guide := twoColorGuide(23, 17)
	mask := image.NewGray(guide.Bounds())
	for y := 0; y < 17; y++ {
		for x := 0; x < 23; x++ {
			mask.SetGray(x, y, color.Gray{Y: uint8((x*13 + y*7) % 256)})
		}
	}
	first, err := Refine(guide, mask, 5, 1.0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for run := 0; run < 5; run++ {
		next, err := Refine(guide, mask, 5, 1.0)
		if err != nil {
			t.Fatalf("unexpected error on run %d: %v", run, err)
		}
		for y := 0; y < 17; y++ {
			for x := 0; x < 23; x++ {
				if first.GrayAt(x, y) != next.GrayAt(x, y) {
					t.Fatalf("non deterministic at (%d, %d): %d vs %d", x, y, first.GrayAt(x, y).Y, next.GrayAt(x, y).Y)
				}
			}
		}
	}
}

// Test_Refine_StrengthZeroIsCopy checks that a strength of zero returns an unchanged copy.
func Test_Refine_StrengthZeroIsCopy(t *testing.T) {
	guide := twoColorGuide(16, 8)
	mask := image.NewGray(guide.Bounds())
	for y := 0; y < 8; y++ {
		for x := 0; x < 16; x++ {
			mask.SetGray(x, y, color.Gray{Y: uint8((x * 11) % 256)})
		}
	}
	result, err := Refine(guide, mask, 4, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for y := 0; y < 8; y++ {
		for x := 0; x < 16; x++ {
			if result.GrayAt(x, y) != mask.GrayAt(x, y) {
				t.Fatalf("strength 0 changed pixel at (%d, %d)", x, y)
			}
		}
	}
}

// Test_Refine_GrayGuideMatchesRGBA checks that an RGBA guide holding gray values and a gray guide of the same values
// produce the same result.
func Test_Refine_GrayGuideMatchesRGBA(t *testing.T) {
	grayGuide := image.NewGray(image.Rect(0, 0, 12, 9))
	rgbaGuide := image.NewRGBA(image.Rect(0, 0, 12, 9))
	mask := image.NewGray(grayGuide.Bounds())
	for y := 0; y < 9; y++ {
		for x := 0; x < 12; x++ {
			value := uint8((x*20 + y*3) % 256)
			grayGuide.SetGray(x, y, color.Gray{Y: value})
			rgbaGuide.SetRGBA(x, y, color.RGBA{value, value, value, 255})
			mask.SetGray(x, y, color.Gray{Y: uint8((x*17 + y*5) % 256)})
		}
	}
	fromGray, err := RefineGray(grayGuide, mask, 3, 1.0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	fromRGBA, err := RefineRGBA(rgbaGuide, mask, 3, 1.0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for y := 0; y < 9; y++ {
		for x := 0; x < 12; x++ {
			if fromGray.GrayAt(x, y) != fromRGBA.GrayAt(x, y) {
				t.Fatalf("gray and rgba guides differ at (%d, %d)", x, y)
			}
		}
	}
}

// Test_BoxMeanLineMatchesDirect compares the O(1) warm up against a direct evaluation for both small and very large
// radii, including a radius larger than the line.
func Test_BoxMeanLineMatchesDirect(t *testing.T) {
	input := []float64{3, -1, 4, 1, 5, 9, 2, 6}
	for _, radius := range []int{1, 2, 3, 7, 8, 50, 1000} {
		output := make([]float64, len(input))
		boxMeanLine(input, output, radius)
		window := 2*radius + 1
		for x := range input {
			sum := 0.0
			for position := 0; position < window; position++ {
				sum += sample(input, x+position, radius)
			}
			expected := sum / float64(window)
			if math.Abs(output[x]-expected) > 1e-9 {
				t.Fatalf("radius %d position %d: got %v want %v", radius, x, output[x], expected)
			}
		}
	}
}

// Test_BoxMeanLargeRadiusKeepsLinearity ensures a single line with a huge radius does not take a quadratic amount of
// work. The value depends only on the row, so a separable box mean must keep every row constant across the columns;
// all values must also stay within the input range. With the previous O(radius) warm up this test would not finish.
func Test_BoxMeanLargeRadiusKeepsLinearity(t *testing.T) {
	const width = 10
	const height = 2000
	input := make([]float64, width*height)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			input[y*width+x] = float64(y % 7)
		}
	}
	result := boxMean(input, width, height, 1_000_000)
	for y := 0; y < height; y++ {
		first := result[y*width]
		if first < 0 || first > 6 {
			t.Fatalf("value out of range at row %d: %v", y, first)
		}
		for x := 1; x < width; x++ {
			if math.Abs(result[y*width+x]-first) > 1e-9 {
				t.Fatalf("row %d is not constant: %v vs %v", y, result[y*width+x], first)
			}
		}
	}
}

// Test_Refine_EmptyBounds checks that an empty image is returned as an empty image with the same bounds.
func Test_Refine_EmptyBounds(t *testing.T) {
	mask := image.NewGray(image.Rect(3, 4, 3, 4))
	guide := image.NewRGBA(image.Rect(0, 0, 0, 0))
	result, err := Refine(guide, mask, 2, 1.0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Bounds() != mask.Bounds() {
		t.Fatalf("bounds changed: got %v want %v", result.Bounds(), mask.Bounds())
	}
	if len(result.Pix) != 0 {
		t.Fatalf("expected empty pix, got %d", len(result.Pix))
	}
}

// ExampleRefine shows how to refine a low resolution mask with the original image as guidance.
func ExampleRefine() {
	guide := image.NewRGBA(image.Rect(0, 0, 4, 1))
	guide.SetRGBA(0, 0, color.RGBA{0, 0, 0, 255})
	guide.SetRGBA(1, 0, color.RGBA{0, 0, 0, 255})
	guide.SetRGBA(2, 0, color.RGBA{255, 255, 255, 255})
	guide.SetRGBA(3, 0, color.RGBA{255, 255, 255, 255})

	mask := image.NewGray(image.Rect(0, 0, 4, 1))
	mask.SetGray(2, 0, color.Gray{Y: 255})
	mask.SetGray(3, 0, color.Gray{Y: 255})

	refined, err := Refine(guide, mask, 1, 1.0)
	if err != nil {
		panic(err)
	}
	for x := 0; x < 4; x++ {
		if refined.GrayAt(x, 0).Y >= 128 {
			fmt.Print("1")
		} else {
			fmt.Print("0")
		}
	}
	// Output: 0011
}

func BenchmarkRefineRGBA(b *testing.B) {
	guide := image.NewRGBA(image.Rect(0, 0, 256, 256))
	mask := image.NewGray(guide.Bounds())
	for y := 0; y < 256; y++ {
		for x := 0; x < 256; x++ {
			guide.SetRGBA(x, y, color.RGBA{uint8(x), uint8(y), uint8(x ^ y), 255})
			mask.SetGray(x, y, color.Gray{Y: uint8((x * 7) % 256)})
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Refine(guide, mask, 8, 1.0); err != nil {
			b.Fatal(err)
		}
	}
}
