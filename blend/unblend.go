package blend

import (
	"errors"
	"image"
	"image/color"
	"math"

	"github.com/ernyoke/imger/utils"
)

// DefaultUnblendMinAlpha is the default minimum alpha (out of 255) for which the foreground colour of a pixel is
// recovered. Recovering the colour means dividing the deviation from the background by the alpha. For very small
// alpha values that division amplifies the rounding error of the stored 8 bit composite instead of recovering the
// colour, therefore pixels below this threshold are copied unchanged. The threshold can be overridden with the
// UnblendRGBAMinAlpha, UnblendNRGBAMinAlpha, UnblendRGBAImageMinAlpha and UnblendNRGBAImageMinAlpha functions.
const DefaultUnblendMinAlpha = 8

// ErrUnblendBackgroundSize is returned by the Unblend*Image functions when the background image does not have the
// same size as the composited image.
var ErrUnblendBackgroundSize = errors.New("the size of the two image does not match")

// UnblendRGBA recovers the foreground colours of an RGBA image which was composited over a known, uniform background
// colour. A semi transparent sprite which was baked onto a background keeps that background colour in its partially
// transparent pixels: honest compositing is
//
//	composite = foreground * alpha + background * (1 - alpha)
//
// so drawing such a sprite on a different background exposes a halo of the old background colour along its edges.
// This function inverts the equation and returns the recovered foreground colours:
//
//	foreground = (composite - background * (1 - alpha)) / alpha
//
// The channel values are treated as straight (non premultiplied) colours, which is the convention used throughout
// imger, in particular for RGBA images. The alpha channel is copied unchanged and the result has the same bounds as
// the input. Fully opaque pixels are returned unchanged. The returned image is a new image, the input is never
// modified, and the recovered colours can be composited again over another background.
//
// Note that image/draw stores premultiplied values in an *image.RGBA destination. If the composited image went through
// image/draw, use UnblendNRGBA or convert the pixels to straight colours first, otherwise the premultiplied colour
// channels will be interpreted as straight ones.
//
// The following edge cases have defined semantics:
//   - Fully transparent pixels (alpha 0) carry no foreground information and are copied unchanged (no division by
//     zero).
//   - Pixels with an alpha below DefaultUnblendMinAlpha are copied unchanged, as dividing by such a small alpha would
//     amplify the rounding noise of the composite instead of recovering the colour.
//   - The recovered colour is rounded to the nearest integer and clamped to [0, 255], so an inconsistent background
//     or a lossy composite can never overflow or wrap around.
//   - The alpha channel of the background colour is ignored; only its colour channels define the known background.
//
// Example of usage:
//
//	res := blend.UnblendRGBA(img, color.RGBA{R: 255, G: 255, B: 255, A: 255})
func UnblendRGBA(img *image.RGBA, background color.Color) *image.RGBA {
	return UnblendRGBAMinAlpha(img, background, DefaultUnblendMinAlpha)
}

// UnblendRGBAMinAlpha behaves like UnblendRGBA but lets the caller choose the minimum alpha for which the foreground
// colour is recovered. Pixels with an alpha below minAlpha are copied unchanged. A minAlpha of 0 is treated as 1,
// since the foreground of a fully transparent pixel cannot be recovered. With a minAlpha of 1 every pixel with a non
// zero alpha is recovered.
//
// Example of usage:
//
//	res := blend.UnblendRGBAMinAlpha(img, color.RGBA{R: 255, G: 255, B: 255, A: 255}, 16)
func UnblendRGBAMinAlpha(img *image.RGBA, background color.Color, minAlpha uint8) *image.RGBA {
	bounds := img.Bounds()
	res := image.NewRGBA(bounds)
	bgR, bgG, bgB := backgroundChannel(background)
	utils.ParallelForEachPixel(bounds.Size(), func(x, y int) {
		px := x + bounds.Min.X
		py := y + bounds.Min.Y
		pixel := img.RGBAAt(px, py)
		recovered := unblendPixel(color.NRGBA{R: pixel.R, G: pixel.G, B: pixel.B, A: pixel.A}, bgR, bgG, bgB, minAlpha)
		res.SetRGBA(px, py, color.RGBA{R: recovered.R, G: recovered.G, B: recovered.B, A: recovered.A})
	})
	return res
}

// UnblendNRGBA recovers the foreground colours of an NRGBA image which was composited over a known, uniform
// background colour. NRGBA stores straight (non premultiplied) colours, which is exactly the representation the
// unblending is defined on. See UnblendRGBA for the formula, the edge cases and the guarantees. The result is a new
// NRGBA image with unchanged alpha and bounds which can be composited again (for example with image/draw) over any
// other background.
//
// Example of usage:
//
//	res := blend.UnblendNRGBA(img, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
func UnblendNRGBA(img *image.NRGBA, background color.Color) *image.NRGBA {
	return UnblendNRGBAMinAlpha(img, background, DefaultUnblendMinAlpha)
}

// UnblendNRGBAMinAlpha behaves like UnblendNRGBA but lets the caller choose the minimum alpha for which the
// foreground colour is recovered. See UnblendRGBAMinAlpha for its meaning.
//
// Example of usage:
//
//	res := blend.UnblendNRGBAMinAlpha(img, color.NRGBA{R: 255, G: 255, B: 255, A: 255}, 16)
func UnblendNRGBAMinAlpha(img *image.NRGBA, background color.Color, minAlpha uint8) *image.NRGBA {
	bounds := img.Bounds()
	res := image.NewNRGBA(bounds)
	bgR, bgG, bgB := backgroundChannel(background)
	utils.ParallelForEachPixel(bounds.Size(), func(x, y int) {
		px := x + bounds.Min.X
		py := y + bounds.Min.Y
		res.SetNRGBA(px, py, unblendPixel(img.NRGBAAt(px, py), bgR, bgG, bgB, minAlpha))
	})
	return res
}

// UnblendRGBAImage recovers the foreground colours of an RGBA image which was composited over a per pixel background
// image of the same size. It behaves like UnblendRGBA, but the known background colour is read from backgroundImage
// instead of being uniform. The two images must have the same size; their origins may differ, in which case the
// background is sampled at the relative pixel position. A background of a different size returns
// ErrUnblendBackgroundSize.
//
// The alpha channel of the background image is ignored: only its colour channels define the known background. For
// RGBA and NRGBA backgrounds the stored colour channels are used directly; any other image type is converted with
// color.NRGBAModel.
//
// Example of usage:
//
//	res, err := blend.UnblendRGBAImage(img, bg)
func UnblendRGBAImage(img *image.RGBA, backgroundImage image.Image) (*image.RGBA, error) {
	return UnblendRGBAImageMinAlpha(img, backgroundImage, DefaultUnblendMinAlpha)
}

// UnblendRGBAImageMinAlpha behaves like UnblendRGBAImage but lets the caller choose the minimum alpha for which the
// foreground colour is recovered. See UnblendRGBAMinAlpha for its meaning.
//
// Example of usage:
//
//	res, err := blend.UnblendRGBAImageMinAlpha(img, bg, 16)
func UnblendRGBAImageMinAlpha(img *image.RGBA, backgroundImage image.Image, minAlpha uint8) (*image.RGBA, error) {
	bounds := img.Bounds()
	background, err := backgroundColors(bounds, backgroundImage)
	if err != nil {
		return nil, err
	}
	res := image.NewRGBA(bounds)
	utils.ParallelForEachPixel(bounds.Size(), func(x, y int) {
		px := x + bounds.Min.X
		py := y + bounds.Min.Y
		pixel := img.RGBAAt(px, py)
		bg := background[y*bounds.Size().X+x]
		recovered := unblendPixel(color.NRGBA{R: pixel.R, G: pixel.G, B: pixel.B, A: pixel.A}, bg.R, bg.G, bg.B, minAlpha)
		res.SetRGBA(px, py, color.RGBA{R: recovered.R, G: recovered.G, B: recovered.B, A: recovered.A})
	})
	return res, nil
}

// UnblendNRGBAImage recovers the foreground colours of an NRGBA image which was composited over a per pixel
// background image of the same size. It behaves like UnblendNRGBA, but the known background colour is read from
// backgroundImage instead of being uniform. The two images must have the same size; their origins may differ. A
// background of a different size returns ErrUnblendBackgroundSize. The alpha channel of the background image is
// ignored.
//
// Example of usage:
//
//	res, err := blend.UnblendNRGBAImage(img, bg)
func UnblendNRGBAImage(img *image.NRGBA, backgroundImage image.Image) (*image.NRGBA, error) {
	return UnblendNRGBAImageMinAlpha(img, backgroundImage, DefaultUnblendMinAlpha)
}

// UnblendNRGBAImageMinAlpha behaves like UnblendNRGBAImage but lets the caller choose the minimum alpha for which the
// foreground colour is recovered. See UnblendRGBAMinAlpha for its meaning.
//
// Example of usage:
//
//	res, err := blend.UnblendNRGBAImageMinAlpha(img, bg, 16)
func UnblendNRGBAImageMinAlpha(img *image.NRGBA, backgroundImage image.Image, minAlpha uint8) (*image.NRGBA, error) {
	bounds := img.Bounds()
	background, err := backgroundColors(bounds, backgroundImage)
	if err != nil {
		return nil, err
	}
	res := image.NewNRGBA(bounds)
	utils.ParallelForEachPixel(bounds.Size(), func(x, y int) {
		px := x + bounds.Min.X
		py := y + bounds.Min.Y
		bg := background[y*bounds.Size().X+x]
		res.SetNRGBA(px, py, unblendPixel(img.NRGBAAt(px, py), bg.R, bg.G, bg.B, minAlpha))
	})
	return res, nil
}

// unblendPixel recovers the foreground colour of a single composited pixel. Fully opaque pixels, fully transparent
// pixels and pixels below minAlpha are returned unchanged.
func unblendPixel(pixel color.NRGBA, bgR, bgG, bgB uint8, minAlpha uint8) color.NRGBA {
	if minAlpha == 0 {
		minAlpha = 1
	}
	if pixel.A == utils.MaxUint8 || pixel.A < minAlpha {
		return pixel
	}
	bgWeight := float64(utils.MaxUint8-pixel.A) / float64(utils.MaxUint8)
	alpha := float64(pixel.A) / float64(utils.MaxUint8)
	return color.NRGBA{
		R: unblendChannel(pixel.R, bgR, bgWeight, alpha),
		G: unblendChannel(pixel.G, bgG, bgWeight, alpha),
		B: unblendChannel(pixel.B, bgB, bgWeight, alpha),
		A: pixel.A,
	}
}

// unblendChannel inverts the compositing for a single colour channel:
//
//	foreground = (composite - background * bgWeight) / alpha
//
// The result is rounded to the nearest integer and clamped to [0, 255], so an inconsistent background (for example a
// composite which is darker than the background claims) can never overflow or wrap around.
func unblendChannel(composite uint8, background uint8, bgWeight float64, alpha float64) uint8 {
	foreground := (float64(composite) - float64(background)*bgWeight) / alpha
	return uint8(utils.ClampF64(math.Round(foreground), utils.MinUint8, float64(utils.MaxUint8)))
}

// backgroundChannel extracts the straight (non premultiplied) colour channels of a background colour. The alpha
// channel is deliberately ignored, as it carries no information about the colour the sprite was baked onto. For
// color.RGBA and color.NRGBA the stored channels are used directly, so a transparent background colour still
// describes a valid background colour. Any other colour model is converted with color.NRGBAModel.
func backgroundChannel(background color.Color) (uint8, uint8, uint8) {
	switch bg := background.(type) {
	case color.RGBA:
		return bg.R, bg.G, bg.B
	case color.NRGBA:
		return bg.R, bg.G, bg.B
	}
	nrgba := color.NRGBAModel.Convert(background).(color.NRGBA)
	return nrgba.R, nrgba.G, nrgba.B
}

// backgroundColors samples the straight colour channels of a background image for every pixel of bounds. The alpha
// channel is ignored. The result is indexed row major, relative to the origin of bounds, and has one entry per pixel.
// A background image of a different size is rejected with ErrUnblendBackgroundSize. The sampling is done up front, so
// arbitrary image.Image implementations are never read concurrently.
func backgroundColors(bounds image.Rectangle, backgroundImage image.Image) ([]color.NRGBA, error) {
	if backgroundImage == nil {
		return nil, errors.New("the background image must not be nil")
	}
	backgroundBounds := backgroundImage.Bounds()
	if bounds.Size() != backgroundBounds.Size() {
		return nil, ErrUnblendBackgroundSize
	}
	size := bounds.Size()
	background := make([]color.NRGBA, size.X*size.Y)
	utils.ParallelForEachPixel(size, func(x, y int) {
		var r, g, b uint8
		switch bg := backgroundImage.(type) {
		case *image.RGBA:
			pixel := bg.RGBAAt(x+backgroundBounds.Min.X, y+backgroundBounds.Min.Y)
			r, g, b = pixel.R, pixel.G, pixel.B
		case *image.NRGBA:
			pixel := bg.NRGBAAt(x+backgroundBounds.Min.X, y+backgroundBounds.Min.Y)
			r, g, b = pixel.R, pixel.G, pixel.B
		default:
			pixel := color.NRGBAModel.Convert(backgroundImage.At(x+backgroundBounds.Min.X, y+backgroundBounds.Min.Y)).(color.NRGBA)
			r, g, b = pixel.R, pixel.G, pixel.B
		}
		background[y*size.X+x] = color.NRGBA{R: r, G: g, B: b}
	})
	return background, nil
}
