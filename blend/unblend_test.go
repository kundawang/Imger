package blend

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"testing"

	"github.com/ernyoke/imger/utils"
)

// ------- helpers ---------------------------------------------------------------

// compositeStraight composites a straight (non premultiplied) foreground colour over a straight background colour,
// reproducing the source-over operation with 8 bit rounding. It is the operation UnblendRGBA inverts.
func compositeStraight(fg color.NRGBA, bg color.RGBA) color.RGBA {
	a := float64(fg.A) / 255.0
	channel := func(f, b uint8) uint8 {
		value := float64(f)*a + float64(b)*(1-a)
		return uint8(math.Round(utils.ClampF64(value, utils.MinUint8, float64(utils.MaxUint8))))
	}
	return color.RGBA{R: channel(fg.R, bg.R), G: channel(fg.G, bg.G), B: channel(fg.B, bg.B), A: fg.A}
}

// rgbaPixel builds an RGBA image with the given rect/pix, mirroring the style of the existing tests.
func rgbaPixel(rect image.Rectangle, pix []uint8) *image.RGBA {
	return &image.RGBA{Rect: rect, Stride: 4 * rect.Dx(), Pix: pix}
}

// ------- requirement 1: recovered map can be composited again -------------------

func Test_UnblendRGBA_WhiteBakedSpriteDoesNotWhitenOnBlack(t *testing.T) {
	// A semi transparent red sprite which was baked onto a white background. The fixed pixels below are exact
	// composites of foreground (220, 30, 30) with alpha 0x80 over opaque white.
	fg := color.NRGBA{R: 220, G: 30, B: 30, A: 0x80}
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	black := color.RGBA{R: 0, G: 0, B: 0, A: 255}
	baked := compositeStraight(fg, white)
	if baked != (color.RGBA{R: 237, G: 142, B: 142, A: 0x80}) {
		t.Fatalf("test fixture drifted: baked = %v", baked)
	}
	img := rgbaPixel(image.Rect(0, 0, 1, 1), []uint8{baked.R, baked.G, baked.B, baked.A})

	res := UnblendRGBA(img, white)
	recovered := res.RGBAAt(0, 0)
	if recovered.A != fg.A {
		t.Fatalf("alpha changed: got %d, want %d", recovered.A, fg.A)
	}
	// The recovered colour must be close to the original foreground.
	if math.Abs(float64(recovered.R)-float64(fg.R)) > 2 ||
		math.Abs(float64(recovered.G)-float64(fg.G)) > 2 ||
		math.Abs(float64(recovered.B)-float64(fg.B)) > 2 {
		t.Fatalf("recovered = %v, want approximately %v", recovered, fg)
	}

	// Compositing the recovered sprite over black must no longer expose the white background.
	beforeOnBlack := compositeStraight(color.NRGBA{R: baked.R, G: baked.G, B: baked.B, A: baked.A}, black)
	afterOnBlack := compositeStraight(color.NRGBA{R: recovered.R, G: recovered.G, B: recovered.B, A: recovered.A}, black)
	wantOnBlack := compositeStraight(fg, black)
	if afterOnBlack != wantOnBlack {
		t.Errorf("recovered over black = %v, want %v", afterOnBlack, wantOnBlack)
	}
	// The baked green and blue channels were mostly white; after unblending they must fall close to the original
	// foreground and stay well below the baked composite.
	if afterOnBlack.G >= beforeOnBlack.G || afterOnBlack.B >= beforeOnBlack.B {
		t.Errorf("colour is still whitened: baked over black = %v, recovered over black = %v", beforeOnBlack, afterOnBlack)
	}
}

func Test_UnblendRGBA_UniformBackgroundMatchesBackgroundImage(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 3; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(40 + 30*x), G: uint8(90 - 20*y), B: uint8(200 - 10*x), A: uint8(60 + 20*x)})
		}
	}
	bgColor := color.RGBA{R: 200, G: 150, B: 100, A: 255}
	bgImage := image.NewRGBA(img.Bounds())
	for y := 0; y < 2; y++ {
		for x := 0; x < 3; x++ {
			bgImage.SetRGBA(x, y, bgColor)
		}
	}
	uniform := UnblendRGBA(img, bgColor)
	mapped, err := UnblendRGBAImage(img, bgImage)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	utils.CompareRGBAImages(t, uniform, mapped)
}

func Test_UnblendRGBA_AlphaAndBoundsPreserved(t *testing.T) {
	rect := image.Rect(4, 3, 7, 5)
	img := image.NewRGBA(rect)
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 100, G: 120, B: 140, A: uint8(50 + 10*(x-rect.Min.X))})
		}
	}
	res := UnblendRGBA(img, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	if res.Bounds() != rect {
		t.Fatalf("bounds = %v, want %v", res.Bounds(), rect)
	}
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			if got, want := res.RGBAAt(x, y).A, img.RGBAAt(x, y).A; got != want {
				t.Errorf("alpha at (%d, %d) = %d, want %d", x, y, got, want)
			}
		}
	}
}

func Test_UnblendRGBA_OpaquePixelsUnchanged(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.SetRGBA(0, 0, color.RGBA{R: 12, G: 34, B: 56, A: 255})
	res := UnblendRGBA(img, color.RGBA{A: 255})
	utils.CompareRGBAImages(t, img, res)
}

func Test_UnblendNRGBA_RecoversForeground(t *testing.T) {
	fg := color.NRGBA{R: 220, G: 30, B: 30, A: 0x80}
	baked := compositeStraight(fg, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	img := &image.NRGBA{
		Rect:   image.Rect(0, 0, 1, 1),
		Stride: 4,
		Pix:    []uint8{baked.R, baked.G, baked.B, baked.A},
	}
	res := UnblendNRGBA(img, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	recovered := res.NRGBAAt(0, 0)
	if recovered.A != fg.A {
		t.Fatalf("alpha changed: got %d, want %d", recovered.A, fg.A)
	}
	if math.Abs(float64(recovered.R)-float64(fg.R)) > 2 {
		t.Errorf("recovered red = %d, want approximately %d", recovered.R, fg.R)
	}
	if recovered.G > 40 || recovered.B > 40 {
		t.Errorf("recovered colour kept the white background: %v", recovered)
	}
}

func Test_UnblendNRGBAImage_AcceptsDifferentOrigin(t *testing.T) {
	img := &image.NRGBA{
		Rect:   image.Rect(5, 6, 7, 7),
		Stride: 8,
		Pix: []uint8{
			120, 130, 140, 0x80,
			0, 0, 0, 0,
		},
	}
	bg := image.NewNRGBA(image.Rect(50, 60, 52, 61))
	bg.SetNRGBA(50, 60, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	bg.SetNRGBA(51, 60, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	res, err := UnblendNRGBAImage(img, bg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Bounds() != img.Bounds() {
		t.Fatalf("bounds = %v, want %v", res.Bounds(), img.Bounds())
	}
	// The green and blue channels drop from the white halo of 130/140 towards the foreground, and the red channel,
	// which was below the background, is clamped to 0 instead of wrapping around. The alpha is unchanged.
	if got := res.NRGBAAt(5, 6); got.A != 0x80 || got.R != 0 || got.G >= 130 || got.B >= 140 {
		t.Errorf("recovered pixel = %v, want the green/blue channels reduced, red clamped to 0 and unchanged alpha", got)
	}
}

// ------- requirement 2: stable semantics for edge cases -------------------------

func Test_UnblendRGBA_FullyTransparentIsUnchanged(t *testing.T) {
	img := rgbaPixel(image.Rect(0, 0, 1, 1), []uint8{10, 20, 30, 0})
	original := *img
	res := UnblendRGBA(img, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	utils.CompareRGBAImages(t, &original, res)
}

func Test_UnblendRGBA_LowAlphaIsNotAmplified(t *testing.T) {
	// A one step rounding difference at alpha 1 would explode into a 255 step difference if it were divided by the
	// alpha. Such pixels are copied unchanged instead.
	img := rgbaPixel(image.Rect(0, 0, 1, 1), []uint8{128, 129, 127, 1})
	original := *img
	res := UnblendRGBA(img, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	utils.CompareRGBAImages(t, &original, res)
}

func Test_UnblendRGBA_MinAlphaBelowIsUnchanged(t *testing.T) {
	img := rgbaPixel(image.Rect(0, 0, 1, 1), []uint8{128, 129, 127, DefaultUnblendMinAlpha - 1})
	original := *img
	res := UnblendRGBAMinAlpha(img, color.RGBA{R: 255, G: 255, B: 255, A: 255}, DefaultUnblendMinAlpha)
	utils.CompareRGBAImages(t, &original, res)
}

func Test_UnblendRGBA_ZeroMinAlphaBehavesAsOne(t *testing.T) {
	img := rgbaPixel(image.Rect(0, 0, 1, 1), []uint8{10, 20, 30, 0})
	withZero := UnblendRGBAMinAlpha(img, color.RGBA{R: 200, G: 200, B: 200, A: 255}, 0)
	withOne := UnblendRGBAMinAlpha(img, color.RGBA{R: 200, G: 200, B: 200, A: 255}, 1)
	utils.CompareRGBAImages(t, withOne, withZero)
}

func Test_UnblendRGBA_OverflowIsClampedNotWrapped(t *testing.T) {
	// The composite is darker than the background so the recovered red would be negative and the recovered green
	// would be far above 255. Both channels must be clamped instead of wrapping around.
	img := rgbaPixel(image.Rect(0, 0, 1, 1), []uint8{10, 250, 50, 0x80})
	res := UnblendRGBA(img, color.RGBA{R: 255, G: 0, B: 128, A: 255})
	pixel := res.RGBAAt(0, 0)
	if pixel.R != 0 {
		t.Errorf("red = %d, want clamped to 0", pixel.R)
	}
	if pixel.G != 255 {
		t.Errorf("green = %d, want clamped to 255", pixel.G)
	}
	// Blue would recover to (50 - 128 * 127/255) / (128/255) = -14.2, therefore it is clamped to 0 as well.
	if pixel.B != 0 {
		t.Errorf("blue = %d, want clamped to 0", pixel.B)
	}
	if pixel.A != 0x80 {
		t.Errorf("alpha = %d, want 0x80", pixel.A)
	}
}

func Test_UnblendRGBA_InputNotModifiedAndResultStable(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	img.SetRGBA(0, 0, color.RGBA{R: 200, G: 150, B: 100, A: 0x40})
	img.SetRGBA(1, 0, color.RGBA{R: 0, G: 5, B: 250, A: 0xF0})
	original := *img
	first := UnblendRGBA(img, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	second := UnblendRGBA(img, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	utils.CompareRGBAImages(t, &original, img)
	utils.CompareRGBAImages(t, first, second)
}

func Test_UnblendRGBA_BackgroundAlphaIsIgnored(t *testing.T) {
	// The known background colour is defined by its colour channels only; a fully transparent background colour
	// still describes white.
	img := rgbaPixel(image.Rect(0, 0, 1, 1), []uint8{237, 142, 142, 0x80})
	opaque := UnblendRGBA(img, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	transparent := UnblendRGBA(img, color.RGBA{R: 255, G: 255, B: 255, A: 0})
	utils.CompareRGBAImages(t, opaque, transparent)
}

func Test_UnblendRGBA_NonRGBAColourIsConverted(t *testing.T) {
	// A gray background colour describes a uniform gray background.
	img := rgbaPixel(image.Rect(0, 0, 1, 1), []uint8{200, 200, 200, 0x80})
	got := UnblendRGBA(img, color.Gray{Y: 255})
	want := UnblendRGBA(img, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	utils.CompareRGBAImages(t, want, got)
}

func Test_UnblendRGBAImage_SizeMismatchReturnsError(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	bg := image.NewRGBA(image.Rect(0, 0, 2, 1))
	if _, err := UnblendRGBAImage(img, bg); err != ErrUnblendBackgroundSize {
		t.Fatalf("error = %v, want %v", err, ErrUnblendBackgroundSize)
	}
	if _, err := UnblendRGBAImageMinAlpha(img, bg, 16); err != ErrUnblendBackgroundSize {
		t.Fatalf("min alpha variant error = %v, want %v", err, ErrUnblendBackgroundSize)
	}
}

func Test_UnblendNRGBAImage_SizeMismatchReturnsError(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 1, 2))
	bg := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	if _, err := UnblendNRGBAImage(img, bg); err != ErrUnblendBackgroundSize {
		t.Fatalf("error = %v, want %v", err, ErrUnblendBackgroundSize)
	}
}

func Test_UnblendRGBAImage_NilBackgroundReturnsError(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	if _, err := UnblendRGBAImage(img, nil); err == nil {
		t.Fatal("expected an error for a nil background image")
	}
	if _, err := UnblendNRGBAImage(image.NewNRGBA(image.Rect(0, 0, 1, 1)), nil); err == nil {
		t.Fatal("expected an error for a nil background image")
	}
}

func Test_UnblendRGBAImage_AcceptsGrayBackground(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	img.SetRGBA(0, 0, color.RGBA{R: 100, G: 200, B: 50, A: 0x80})
	img.SetRGBA(1, 0, color.RGBA{R: 30, G: 40, B: 50, A: 0x40})
	gray := image.NewGray(image.Rect(0, 0, 2, 1))
	gray.SetGray(0, 0, color.Gray{Y: 240})
	gray.SetGray(1, 0, color.Gray{Y: 10})
	mapped, err := UnblendRGBAImage(img, gray)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	uniform := image.NewRGBA(img.Bounds())
	uniform.SetRGBA(0, 0, color.RGBA{R: 240, G: 240, B: 240, A: 255})
	uniform.SetRGBA(1, 0, color.RGBA{R: 10, G: 10, B: 10, A: 255})
	want, err := UnblendRGBAImage(img, uniform)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	utils.CompareRGBAImages(t, want, mapped)
}

func Test_UnblendRGBAImage_DoesNotModifyBackground(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.SetRGBA(0, 0, color.RGBA{R: 200, G: 100, B: 50, A: 0x60})
	bg := image.NewRGBA(image.Rect(0, 0, 1, 1))
	bg.SetRGBA(0, 0, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	originalBackground := *bg
	if _, err := UnblendRGBAImage(img, bg); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	utils.CompareRGBAImages(t, &originalBackground, bg)
}

// ------- requirement 3: the fixed white background fixture round trip -----------

func Test_UnblendRGBA_KnownFixtureRoundTrip(t *testing.T) {
	// 3 fixed pixels: an opaque foreground pixel, a semi transparent one which was baked onto white, and a nearly
	// transparent one which must be left untouched.
	fgOpaque := color.NRGBA{R: 10, G: 200, B: 30, A: 255}
	fgSemi := color.NRGBA{R: 220, G: 30, B: 30, A: 0x80}
	fgFaint := color.NRGBA{R: 220, G: 30, B: 30, A: 3}
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	c0 := compositeStraight(fgOpaque, white)
	c1 := compositeStraight(fgSemi, white)
	c2 := compositeStraight(fgFaint, white)
	img := rgbaPixel(image.Rect(0, 0, 3, 1), []uint8{
		c0.R, c0.G, c0.B, c0.A,
		c1.R, c1.G, c1.B, c1.A,
		c2.R, c2.G, c2.B, c2.A,
	})
	original := *img
	res := UnblendRGBA(img, white)

	utils.CompareRGBAImages(t, &original, img)
	if got := res.RGBAAt(0, 0); got != c0 {
		t.Errorf("opaque pixel = %v, want unchanged %v", got, c0)
	}
	if got := res.RGBAAt(2, 0); got != c2 {
		t.Errorf("faint pixel = %v, want unchanged %v", got, c2)
	}
	recovered := res.RGBAAt(1, 0)
	if recovered.A != fgSemi.A {
		t.Errorf("semi transparent alpha = %d, want %d", recovered.A, fgSemi.A)
	}
	if math.Abs(float64(recovered.R)-float64(fgSemi.R)) > 2 ||
		math.Abs(float64(recovered.G)-float64(fgSemi.G)) > 2 ||
		math.Abs(float64(recovered.B)-float64(fgSemi.B)) > 2 {
		t.Errorf("semi transparent pixel = %v, want approximately %v", recovered, fgSemi)
	}
}

// ------- image/draw interop -----------------------------------------------------

func Test_UnblendNRGBA_RecoveredSpriteCompositesCleanlyWithDraw(t *testing.T) {
	// A sprite whose colours were baked onto white while its alpha mask was preserved. The semi transparent border
	// pixel therefore carries the white background in its colour channels. After unblending, drawing the sprite over
	// black with image/draw must not expose the old white background.
	baked := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	baked.SetNRGBA(0, 0, color.NRGBA{R: 238, G: 142, B: 142, A: 0x80})
	baked.SetNRGBA(1, 0, color.NRGBA{R: 220, G: 30, B: 30, A: 0})

	recovered := UnblendNRGBA(baked, color.White)
	onBlack := image.NewNRGBA(recovered.Bounds())
	draw.Draw(onBlack, onBlack.Bounds(), image.NewUniform(color.Black), image.Point{}, draw.Src)
	draw.Draw(onBlack, onBlack.Bounds(), recovered, image.Point{}, draw.Over)

	// Over black the semi transparent pixel can only carry about half of the foreground red; it must not stay at the
	// baked value of 238 (the white halo).
	got := onBlack.NRGBAAt(0, 0)
	if got.R >= 200 {
		t.Errorf("recovered sprite over black has a white halo: %v", got)
	}
	if math.Abs(float64(got.R)-110) > 3 || math.Abs(float64(got.G)-15) > 3 || math.Abs(float64(got.B)-15) > 3 {
		t.Errorf("recovered sprite over black = %v, want approximately {110 15 15 128}", got)
	}
	// The fully transparent pixel must leave the black background untouched.
	if got := onBlack.NRGBAAt(1, 0); got != (color.NRGBA{R: 0, G: 0, B: 0, A: 255}) {
		t.Errorf("fully transparent pixel = %v, want unchanged background {0 0 0 255}", got)
	}
}
