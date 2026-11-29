// Package maskrefine refines low resolution segmentation masks by using the original image as a guidance signal.
//
// A coarse mask (for example one that was upscaled from a much smaller segmentation map) has blocky, stair stepped
// edges that cut across the real silhouettes of the objects in the image. A plain blur would smooth the noise in the
// mask but it would also smear the mask across strong colour boundaries. The guided filter used here avoids that: in
// flat image regions it behaves like a local average of the mask, while near a strong colour boundary the shape of the
// mask is transferred from the guidance image, so the edge stays crisp and the two sides of the boundary do not bleed
// into each other.
//
// The implementation follows the guided filter formulation of He, Sun and Tang (https://arxiv.org/abs/1505.00996),
// extended to a colour guidance image. All the heavy lifting is done with box (average) filters whose window is
// clamped to the image, so the result does not depend on any external padding convention and stays well defined for
// images that are smaller than the window.
//
// The package has no dependencies outside the standard library. The public entry points are Refine, RefineGray and
// RefineRGBA.
package maskrefine

import (
	"errors"
	"image"
	"image/color"
	"math"
)

// edgeThreshold is the minimum normalised colour difference (per channel, in the [0, 1] range) that is treated as a
// real edge by the guided filter. Its square is used as the regularisation term of the local linear model. A value of
// 0.1 means that a colour difference of roughly 25 levels on an 8 bit channel is already considered a boundary, while
// smaller fluctuations are treated as flat area noise and smoothed away.
const edgeThreshold = 0.1

// regularizer is the regularisation term (epsilon) of the guided filter.
const regularizer = edgeThreshold * edgeThreshold

// Refine refines the given grayscale mask using guide, the original image, as the edge guidance. The guide may be of
// any image type; colour and grayscale images are both supported. The guide and the mask have to have the same size;
// their origins may differ, in which case pixels are matched by their position inside their own bounds (the top left
// pixel of the guide guides the top left pixel of the mask).
//
// radius is the radius of the square window, in pixels, used to estimate the local linear model. It has to be at least
// 1. The window is clamped to the image, so a radius bigger than the image is allowed and simply covers the whole
// image.
//
// strength controls how much of the refined mask is blended with the original one. It has to be in the [0, 1]
// interval: 0 returns an unchanged copy of the mask and 1 returns the full guided filter output. Intermediate values
// interpolate linearly between the two.
//
// Behaviour details:
//
//   - Semi transparent pixels of the guide are interpreted as their alpha premultiplied (source over black) colour,
//     which is what image.Image.RGBA returns for every standard Go image type. Fully transparent pixels therefore
//     guide towards black.
//   - In flat regions the output is a local average of the mask, which removes noise. Near a colour boundary the mask
//     edge is aligned with the guide edge, so the pixels on the two sides of the boundary keep their own value.
//   - A constant mask stays constant: it is returned with exactly the same value.
//   - The bounds of the result always equal the bounds of the mask, including a non zero origin.
//   - Neither guide nor mask are modified, there is no shared state and the result is deterministic: calling Refine
//     twice with the same arguments yields identical pixels.
//
// Invalid arguments (nil images, mismatching sizes, radius smaller than 1, a strength outside [0, 1] or a non finite
// strength) return an error and a nil image.
//
// Example of usage:
//
//	res, err := maskrefine.Refine(original, mask, 4, 1.0)
func Refine(guide image.Image, mask *image.Gray, radius int, strength float64) (*image.Gray, error) {
	if guide == nil || mask == nil {
		return nil, errors.New("the guide image and the mask must not be nil")
	}
	bounds := mask.Bounds()
	guideBounds := guide.Bounds()
	if guideBounds.Dx() != bounds.Dx() || guideBounds.Dy() != bounds.Dy() {
		return nil, errors.New("the guide image and the mask must have the same size")
	}
	if radius < 1 {
		return nil, errors.New("radius must be at least 1")
	}
	if math.IsNaN(strength) || math.IsInf(strength, 0) || strength < 0 || strength > 1 {
		return nil, errors.New("strength must be in the [0, 1] interval")
	}

	width := bounds.Dx()
	height := bounds.Dy()
	if width <= 0 || height <= 0 {
		return image.NewGray(bounds), nil
	}
	// A window wider than the image already sees every pixel, so a larger radius would only cost time and risk an
	// integer overflow in the window size. Clamping keeps huge radii well defined.
	if limit := maxInt(width, height); radius > limit {
		radius = limit
	}

	// A constant mask cannot be smoothed into anything else; copying it keeps the value bit exact.
	if constant, value := constantMask(mask, bounds); constant {
		result := image.NewGray(bounds)
		for y := 0; y < height; y++ {
			for x := 0; x < width; x++ {
				result.SetGray(x+bounds.Min.X, y+bounds.Min.Y, color.Gray{Y: value})
			}
		}
		return result, nil
	}

	guidance := extractGuidance(guide, guideBounds)
	maskValues := extractMask(mask, bounds)
	refined := guidedFilterColor(guidance, maskValues, width, height, radius)

	result := image.NewGray(bounds)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			index := y*width + x
			original := float64(mask.GrayAt(x+bounds.Min.X, y+bounds.Min.Y).Y)
			value := (1-strength)*original + strength*refined[index]*255.0
			result.SetGray(x+bounds.Min.X, y+bounds.Min.Y, color.Gray{Y: clampToByte(value)})
		}
	}
	return result, nil
}

// constantMask reports whether every pixel of the mask has the same value and, if so, returns that value.
func constantMask(mask *image.Gray, bounds image.Rectangle) (bool, uint8) {
	size := bounds.Size()
	if size.X <= 0 || size.Y <= 0 {
		return false, 0
	}
	value := mask.GrayAt(bounds.Min.X, bounds.Min.Y).Y
	for y := 0; y < size.Y; y++ {
		for x := 0; x < size.X; x++ {
			if mask.GrayAt(x+bounds.Min.X, y+bounds.Min.Y).Y != value {
				return false, 0
			}
		}
	}
	return true, value
}

// RefineGray is a convenience wrapper around Refine for a grayscale guide image.
func RefineGray(guide *image.Gray, mask *image.Gray, radius int, strength float64) (*image.Gray, error) {
	if guide == nil {
		return nil, errors.New("the guide image and the mask must not be nil")
	}
	return Refine(guide, mask, radius, strength)
}

// RefineRGBA is a convenience wrapper around Refine for an RGBA guide image.
func RefineRGBA(guide *image.RGBA, mask *image.Gray, radius int, strength float64) (*image.Gray, error) {
	if guide == nil {
		return nil, errors.New("the guide image and the mask must not be nil")
	}
	return Refine(guide, mask, radius, strength)
}

// extractGuidance converts the guide image into one plane per guidance channel. Grayscale images use a single channel
// which is replicated to red, green and blue so that a gray guide behaves exactly like an RGB guide with equal
// channels. The values are normalised to [0, 1] and are alpha premultiplied, as returned by image.Image.RGBA.
func extractGuidance(guide image.Image, bounds image.Rectangle) [][]float64 {
	width := bounds.Dx()
	height := bounds.Dy()
	gray := false
	switch guide.(type) {
	case *image.Gray, *image.Gray16:
		gray = true
	}
	planes := make([][]float64, 3)
	for channel := range planes {
		planes[channel] = make([]float64, width*height)
	}
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			red, green, blue, _ := guide.At(x+bounds.Min.X, y+bounds.Min.Y).RGBA()
			index := y*width + x
			if gray {
				value := float64(red) / 65535.0
				planes[0][index] = value
				planes[1][index] = value
				planes[2][index] = value
			} else {
				planes[0][index] = float64(red) / 65535.0
				planes[1][index] = float64(green) / 65535.0
				planes[2][index] = float64(blue) / 65535.0
			}
		}
	}
	return planes
}

// extractMask returns the mask values normalised to [0, 1].
func extractMask(mask *image.Gray, bounds image.Rectangle) []float64 {
	width := bounds.Dx()
	height := bounds.Dy()
	values := make([]float64, width*height)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			values[y*width+x] = float64(mask.GrayAt(x+bounds.Min.X, y+bounds.Min.Y).Y) / 255.0
		}
	}
	return values
}

// guidedFilterColor is the guided filter for a three channel (red, green, blue) guidance image. Per pixel it solves the
// 3x3 linear system (covariance + epsilon * I) * a = covariance(guide, mask) for the slope vector a.
func guidedFilterColor(guidance [][]float64, mask []float64, width int, height int, radius int) []float64 {
	size := width * height
	meanMask := boxMean(mask, width, height, radius)
	meanGuide := make([][]float64, 3)
	covarianceGuideMask := make([][]float64, 3)
	for channel := 0; channel < 3; channel++ {
		meanGuide[channel] = boxMean(guidance[channel], width, height, radius)
		smoothed := boxMean(multiply(guidance[channel], mask), width, height, radius)
		covarianceGuideMask[channel] = make([]float64, size)
		for index := 0; index < size; index++ {
			covarianceGuideMask[channel][index] = smoothed[index] - meanGuide[channel][index]*meanMask[index]
		}
	}

	// Variance of the guidance: six distinct entries of the symmetric 3x3 covariance matrix.
	variance := make([][][]float64, 3)
	for row := 0; row < 3; row++ {
		variance[row] = make([][]float64, 3)
	}
	for row := 0; row < 3; row++ {
		for column := row; column < 3; column++ {
			smoothed := boxMean(multiply(guidance[row], guidance[column]), width, height, radius)
			plane := make([]float64, size)
			for index := 0; index < size; index++ {
				plane[index] = smoothed[index] - meanGuide[row][index]*meanGuide[column][index]
			}
			variance[row][column] = plane
			variance[column][row] = plane
		}
	}

	slope := make([][]float64, 3)
	for channel := 0; channel < 3; channel++ {
		slope[channel] = make([]float64, size)
	}
	intercept := make([]float64, size)
	for index := 0; index < size; index++ {
		var matrix [3][3]float64
		for row := 0; row < 3; row++ {
			for column := 0; column < 3; column++ {
				matrix[row][column] = variance[row][column][index]
			}
			matrix[row][row] += regularizer
		}
		vector := [3]float64{
			covarianceGuideMask[0][index],
			covarianceGuideMask[1][index],
			covarianceGuideMask[2][index],
		}
		solution := solveSymmetric3(matrix, vector)
		for channel := 0; channel < 3; channel++ {
			slope[channel][index] = solution[channel]
		}
		intercept[index] = meanMask[index] -
			solution[0]*meanGuide[0][index] -
			solution[1]*meanGuide[1][index] -
			solution[2]*meanGuide[2][index]
	}

	meanSlope := make([][]float64, 3)
	for channel := 0; channel < 3; channel++ {
		meanSlope[channel] = boxMean(slope[channel], width, height, radius)
	}
	meanIntercept := boxMean(intercept, width, height, radius)

	result := make([]float64, size)
	for index := 0; index < size; index++ {
		result[index] = meanSlope[0][index]*guidance[0][index] +
			meanSlope[1][index]*guidance[1][index] +
			meanSlope[2][index]*guidance[2][index] +
			meanIntercept[index]
	}
	return result
}

// multiply returns the element wise product of two equally sized planes.
func multiply(left []float64, right []float64) []float64 {
	product := make([]float64, len(left))
	for index := range left {
		product[index] = left[index] * right[index]
	}
	return product
}

// boxMean returns the mean of the values inside a square window of radius radius around every pixel. The window is
// clamped to the image, i.e. the border pixels are replicated, so the window always has (2*radius + 1)^2 samples. This
// makes the result well defined even when the radius is larger than the image. The filter is separable, which keeps it
// linear in the number of pixels.
func boxMean(input []float64, width int, height int, radius int) []float64 {
	if width <= 0 || height <= 0 {
		return make([]float64, len(input))
	}
	intermediate := make([]float64, len(input))
	for y := 0; y < height; y++ {
		boxMeanLine(input[y*width:(y+1)*width], intermediate[y*width:(y+1)*width], radius)
	}
	result := make([]float64, len(input))
	column := make([]float64, height)
	smoothed := make([]float64, height)
	for x := 0; x < width; x++ {
		for y := 0; y < height; y++ {
			column[y] = intermediate[y*width+x]
		}
		boxMeanLine(column, smoothed, radius)
		for y := 0; y < height; y++ {
			result[y*width+x] = smoothed[y]
		}
	}
	return result
}

// boxMeanLine applies the one dimensional replicate border box mean to a single line.
func boxMeanLine(input []float64, output []float64, radius int) {
	length := len(input)
	if length == 0 {
		return
	}
	window := 2*radius + 1
	// Sum of the first window positions in one pass over the line. With replicate borders the window is made of
	// radius copies of the first sample, the samples 0..min(length-1, radius), and max(0, radius+1-length) copies of
	// the last sample. Computing it from these weights keeps the cost linear in the line length even when the radius is
	// much larger than the line.
	sum := float64(radius) * input[0]
	limit := radius
	if limit > length-1 {
		limit = length - 1
	}
	for index := 0; index <= limit; index++ {
		sum += input[index]
	}
	if copies := radius + 1 - length; copies > 0 {
		sum += float64(copies) * input[length-1]
	}
	output[0] = sum / float64(window)
	for x := 1; x < length; x++ {
		sum += sample(input, x+window-1, radius) - sample(input, x-1, radius)
		output[x] = sum / float64(window)
	}
}

// sample returns the replicate border sample at the given window position, where the window starts radius pixels to the
// left of the pixel under consideration.
func sample(input []float64, position int, radius int) float64 {
	index := position - radius
	if index < 0 {
		index = 0
	} else if index >= len(input) {
		index = len(input) - 1
	}
	return input[index]
}

// solveSymmetric3 solves the symmetric 3x3 linear system matrix * solution = vector using the adjugate. The matrix is
// the local guidance covariance plus a positive regularisation term, so it is positive definite and the determinant is
// strictly positive; no pivoting is needed.
func solveSymmetric3(matrix [3][3]float64, vector [3]float64) [3]float64 {
	determinant := matrix[0][0]*(matrix[1][1]*matrix[2][2]-matrix[1][2]*matrix[2][1]) -
		matrix[0][1]*(matrix[1][0]*matrix[2][2]-matrix[1][2]*matrix[2][0]) +
		matrix[0][2]*(matrix[1][0]*matrix[2][1]-matrix[1][1]*matrix[2][0])
	inverseDeterminant := 1.0 / determinant

	var inverse [3][3]float64
	inverse[0][0] = (matrix[1][1]*matrix[2][2] - matrix[1][2]*matrix[2][1]) * inverseDeterminant
	inverse[0][1] = (matrix[0][2]*matrix[2][1] - matrix[0][1]*matrix[2][2]) * inverseDeterminant
	inverse[0][2] = (matrix[0][1]*matrix[1][2] - matrix[0][2]*matrix[1][1]) * inverseDeterminant
	inverse[1][0] = (matrix[1][2]*matrix[2][0] - matrix[1][0]*matrix[2][2]) * inverseDeterminant
	inverse[1][1] = (matrix[0][0]*matrix[2][2] - matrix[0][2]*matrix[2][0]) * inverseDeterminant
	inverse[1][2] = (matrix[0][2]*matrix[1][0] - matrix[0][0]*matrix[1][2]) * inverseDeterminant
	inverse[2][0] = (matrix[1][0]*matrix[2][1] - matrix[1][1]*matrix[2][0]) * inverseDeterminant
	inverse[2][1] = (matrix[0][1]*matrix[2][0] - matrix[0][0]*matrix[2][1]) * inverseDeterminant
	inverse[2][2] = (matrix[0][0]*matrix[1][1] - matrix[0][1]*matrix[1][0]) * inverseDeterminant

	return [3]float64{
		inverse[0][0]*vector[0] + inverse[0][1]*vector[1] + inverse[0][2]*vector[2],
		inverse[1][0]*vector[0] + inverse[1][1]*vector[1] + inverse[1][2]*vector[2],
		inverse[2][0]*vector[0] + inverse[2][1]*vector[1] + inverse[2][2]*vector[2],
	}
}

// clampToByte rounds value to the nearest integer and clamps it to the [0, 255] range.
func clampToByte(value float64) uint8 {
	rounded := math.Round(value)
	if rounded < 0 {
		return 0
	}
	if rounded > 255 {
		return 255
	}
	return uint8(rounded)
}

// maxInt returns the larger of two integers.
func maxInt(left int, right int) int {
	if left > right {
		return left
	}
	return right
}
