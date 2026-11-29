package effects

import (
	"errors"
	"image"
	"image/color"
	"math"

	"github.com/ernyoke/imger/utils"
)

// maxFlatFieldGain limits how much a single pixel can be brightened. Reference images usually differ only mildly
// across the frame (vignetting), so a stronger gain almost always means the reference sample is unreliable or close
// to black. Capping the gain keeps such samples from exploding into noise or into the 8 bit ceiling.
const maxFlatFieldGain = 8.0

// flatFieldScale computes the mean luminance of the usable reference samples and returns it. A reference sample is
// usable when it is not zero and, for RGBA references, not fully transparent. Zero or transparent samples carry no
// information about the illumination at that position, so they are excluded from the mean as well.
func flatFieldScale(size image.Point, offset image.Point, sample func(x, y int) (uint8, bool)) float64 {
	var sum float64
	var count int
	for y := 0; y < size.Y; y++ {
		for x := 0; x < size.X; x++ {
			value, usable := sample(x+offset.X, y+offset.Y)
			if !usable {
				continue
			}
			sum += float64(value)
			count++
		}
	}
	if count == 0 {
		return 0
	}
	return sum / float64(count)
}

// rgbaLuminance returns the perceived brightness of the stored RGB channels. It uses the same Rec. 601 weights as
// color.Gray, but reads the channels directly instead of going through color.Color.RGBA, which would premultiply them
// by alpha. A partially transparent reference sample still carries an illumination measurement; whether the sample is
// usable at all is decided separately from its alpha.
func rgbaLuminance(pixel color.RGBA) uint8 {
	y := (19595*uint32(pixel.R) + 38470*uint32(pixel.G) + 7471*uint32(pixel.B) + 1<<15) >> 16
	return uint8(y)
}

// flatFieldGain returns the multiplicative correction for a single reference sample. mean is the mean luminance of
// all usable samples. Samples which are unusable get a neutral gain of 1 (the input pixel is left untouched), which
// is the only defensible choice when the reference says nothing about the illumination there. Saturated samples are
// taken at face value (255), so the correction in overexposed regions is conservative. The gain is capped at
// maxFlatFieldGain to keep very dark, noisy samples from being amplified without bound.
func flatFieldGain(value uint8, usable bool, mean float64) float64 {
	if !usable || mean <= 0 {
		return 1
	}
	gain := mean / float64(value)
	if gain > maxFlatFieldGain {
		return maxFlatFieldGain
	}
	return gain
}

// blendFlatField applies the gain at the given strength and clamps the result to the 8 bit range. A strength of 0
// leaves the value untouched, a strength of 1 applies the full correction.
func blendFlatField(value uint8, gain float64, strength float64) uint8 {
	corrected := float64(value) * (1 - strength + strength*gain)
	return uint8(utils.ClampF64(math.Round(corrected), utils.MinUint8, float64(utils.MaxUint8)))
}

// validateFlatField checks the arguments shared by both flat field variants.
func validateFlatField(size image.Point, refSize image.Point, strength float64) error {
	if size.X != refSize.X || size.Y != refSize.Y {
		return errors.New("the size of the image and the reference image does not match")
	}
	if math.IsNaN(strength) || strength < 0 || strength > 1 {
		return errors.New("invalid strength, should be between 0.0 and 1.0")
	}
	return nil
}

// FlatFieldGray corrects the uneven illumination of a grayscale image using a uniformly illuminated reference image of
// the same size. The reference captures the illumination profile of the scene (for example the brighter center and
// darker corners caused by lens vignetting). Each reference sample is compared with the mean reference luminance to
// build a per pixel gain: samples darker than the mean are brightened, samples brighter than the mean are dimmed.
// Because the gains average out to one, the spatial variation is removed without raising or lowering the overall
// exposure, which is what makes a single global brightness adjustment unable to solve the problem.
//
// strength controls how much of the correction is applied: 0 returns an unchanged copy of the input and 1 applies the
// full correction. Values outside [0, 1] return an error, as does a reference image of a different size.
//
// Reference samples with a value of zero are treated as having no illumination information: those input pixels are
// left untouched instead of being divided by zero. If the reference contains no usable sample at all the input is
// returned unchanged (as a copy). Gains are capped at 8x and the result is clipped to [0, 255], so saturated reference
// or image regions never overflow.
//
// The input image is never modified; the bounds of the result match the bounds of the input.
//
// Example of usage:
//
//	res, err := effects.FlatFieldGray(img, flat, 1.0)
func FlatFieldGray(img *image.Gray, ref *image.Gray, strength float64) (*image.Gray, error) {
	if img == nil || ref == nil {
		return nil, errors.New("the image and the reference image must not be nil")
	}
	bounds := img.Bounds()
	refBounds := ref.Bounds()
	if err := validateFlatField(bounds.Size(), refBounds.Size(), strength); err != nil {
		return nil, err
	}
	mean := flatFieldScale(refBounds.Size(), refBounds.Min, func(x, y int) (uint8, bool) {
		value := ref.GrayAt(x, y).Y
		return value, value > 0
	})
	res := image.NewGray(bounds)
	size := bounds.Size()
	utils.ParallelForEachPixel(size, func(x, y int) {
		ax := x + bounds.Min.X
		ay := y + bounds.Min.Y
		value := img.GrayAt(ax, ay).Y
		refValue := ref.GrayAt(ax-bounds.Min.X+refBounds.Min.X, ay-bounds.Min.Y+refBounds.Min.Y).Y
		gain := flatFieldGain(refValue, refValue > 0, mean)
		res.SetGray(ax, ay, color.Gray{Y: blendFlatField(value, gain, strength)})
	})
	return res, nil
}

// FlatFieldRGBA corrects the uneven illumination of an RGBA image using a uniformly illuminated reference image of the
// same size. It behaves like FlatFieldGray with the following colour rules:
//
//   - The reference luminance is used to compute one gain per pixel and the same gain is applied to the red, green and
//     blue channels, so the hue of every pixel is preserved (the channels only change by a common factor). The result
//     is clipped to [0, 255] afterwards.
//   - The alpha channel is copied from the input unchanged.
//   - Fully transparent reference pixels carry no illumination information and are treated like zero reference
//     samples: the corresponding input pixels are left untouched.
//
// A strength of 0 returns an unchanged copy of the input. The input image is never modified and the bounds of the
// result match the bounds of the input.
//
// Example of usage:
//
//	res, err := effects.FlatFieldRGBA(img, flat, 1.0)
func FlatFieldRGBA(img *image.RGBA, ref *image.RGBA, strength float64) (*image.RGBA, error) {
	if img == nil || ref == nil {
		return nil, errors.New("the image and the reference image must not be nil")
	}
	bounds := img.Bounds()
	refBounds := ref.Bounds()
	if err := validateFlatField(bounds.Size(), refBounds.Size(), strength); err != nil {
		return nil, err
	}
	mean := flatFieldScale(refBounds.Size(), refBounds.Min, func(x, y int) (uint8, bool) {
		pixel := ref.RGBAAt(x, y)
		value := rgbaLuminance(pixel)
		return value, pixel.A > 0 && value > 0
	})
	res := image.NewRGBA(bounds)
	size := bounds.Size()
	utils.ParallelForEachPixel(size, func(x, y int) {
		ax := x + bounds.Min.X
		ay := y + bounds.Min.Y
		pixel := img.RGBAAt(ax, ay)
		refPixel := ref.RGBAAt(ax-bounds.Min.X+refBounds.Min.X, ay-bounds.Min.Y+refBounds.Min.Y)
		refValue := rgbaLuminance(refPixel)
		gain := flatFieldGain(refValue, refPixel.A > 0 && refValue > 0, mean)
		res.SetRGBA(ax, ay, color.RGBA{
			R: blendFlatField(pixel.R, gain, strength),
			G: blendFlatField(pixel.G, gain, strength),
			B: blendFlatField(pixel.B, gain, strength),
			A: pixel.A,
		})
	})
	return res, nil
}
