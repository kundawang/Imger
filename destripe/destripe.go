// Package destripe suppresses periodic stripe patterns (for example scan line
// artifacts) from grayscale and RGBA images.
//
// Unlike a Gaussian blur, the algorithm only removes the periodic component
// along the specified stripe axis. It estimates the stripe period from a
// user supplied period range by projecting the mean line profile onto
// sinusoidal basis functions, subtracts the matched component and leaves
// edges oriented across the stripes, the image size, its alpha channel and
// its bounds untouched.
package destripe

import (
	"errors"
	"image"
	"image/color"
	"math"

	"github.com/ernyoke/imger/utils"
)

// Direction selects the axis along which the stripes repeat.
type Direction int

const (
	// Horizontal stripes run horizontally (they are parallel to the X axis).
	// Their intensity repeats along the Y axis, so the period is measured in
	// rows.
	Horizontal Direction = iota
	// Vertical stripes run vertically (they are parallel to the Y axis).
	// Their intensity repeats along the X axis, so the period is measured in
	// columns.
	Vertical
)

// minCoherence is the minimum phase coherence a periodic component has to
// exhibit across the image lines before it is considered a stripe. A stripe
// repeats with the same phase in every line, so its mean profile power is
// nearly as large as the average per line power (coherence close to 1).
// Ordinary image detail is uncorrelated between lines and averages down,
// keeping its coherence far below this threshold.
const minCoherence = 0.5

// minStripePower is the smallest power (in gray levels squared) the stripe
// component has to carry in the mean line profile. It prevents floating
// point noise on an otherwise uniform image from being reported as a
// stripe.
const minStripePower = 0.5

// SuppressStripesGray estimates and removes periodic stripes from a grayscale
// image.
//
//   - direction selects whether the stripes repeat along the rows
//     (Horizontal) or along the columns (Vertical).
//   - minPeriod and maxPeriod define the search range for the stripe period
//     in pixels, measured along the repetition axis. Both must be finite,
//     minPeriod must be at least 2 and maxPeriod must not be smaller than
//     minPeriod. The image has to be at least minPeriod + 1 pixels long on
//     the repetition axis, otherwise an error is returned.
//   - strength controls how much of the estimated stripe component is
//     removed. It must be in the [0, 1] interval, 1 removes the component
//     completely while 0 leaves the image untouched.
//
// It returns the corrected image (same size and bounds as the input) and the
// estimated period in pixels. If no periodic component can be found in the
// given range the input is returned unchanged together with a period of 0.
// The input image is never modified and repeated calls with identical
// parameters produce identical results.
func SuppressStripesGray(img *image.Gray, direction Direction, minPeriod, maxPeriod, strength float64) (*image.Gray, float64, error) {
	if err := validateParams(img, direction, minPeriod, maxPeriod, strength); err != nil {
		return nil, 0, err
	}
	if strength == 0 {
		return cloneGray(img), 0, nil
	}

	size := img.Bounds().Size()
	repeat := size.Y
	if direction == Vertical {
		repeat = size.X
	}
	lines := size.X
	if direction == Vertical {
		lines = size.Y
	}

	analysis := analyzeGray(img, direction, repeat, lines)
	if analysis.energy == 0 {
		return cloneGray(img), 0, nil
	}

	candidate := selectStripe(analysis, repeat, minPeriod, maxPeriod)
	if candidate.k == 0 || !isCoherentStripe(candidate) {
		return cloneGray(img), 0, nil
	}
	period, component := fitStripe(analysis.profile, repeat, candidate.k, minPeriod, maxPeriod)

	result := image.NewGray(img.Rect)
	utils.ForEachPixel(size, func(x, y int) {
		index := y
		if direction == Vertical {
			index = x
		}
		// Subtract the zero mean stripe component per pixel: every pixel on
		// the line is shifted by the same amount, so local edges running
		// across the stripes survive.
		corrected := float64(img.GrayAt(x, y).Y) - strength*component[index]
		result.SetGray(x, y, color.Gray{Y: uint8(utils.ClampF64(math.Round(corrected), float64(utils.MinUint8), float64(utils.MaxUint8)))})
	})
	return result, period, nil
}

// SuppressStripesRGBA estimates and removes periodic stripes from an RGBA
// image. The R, G and B channels are corrected independently, the alpha
// channel is preserved. The returned slice holds the estimated period in
// pixels for the R, G and B channels in this order; a value of 0 means that
// no stripe was detected for that channel, in which case the channel is
// returned unchanged. Parameter semantics are identical to
// SuppressStripesGray.
func SuppressStripesRGBA(img *image.RGBA, direction Direction, minPeriod, maxPeriod, strength float64) (*image.RGBA, []float64, error) {
	if err := validateParams(img, direction, minPeriod, maxPeriod, strength); err != nil {
		return nil, nil, err
	}

	size := img.Bounds().Size()
	repeat := size.Y
	if direction == Vertical {
		repeat = size.X
	}
	lines := size.X
	if direction == Vertical {
		lines = size.Y
	}

	periods := make([]float64, 3)
	type channelEstimate struct {
		component []float64
	}
	estimates := make([]channelEstimate, 3)
	if strength == 0 {
		return cloneRGBA(img), periods, nil
	}

	for channel := 0; channel < 3; channel++ {
		analysis := analyzeRGBA(img, direction, repeat, lines, channel)
		if analysis.energy == 0 {
			continue
		}
		candidate := selectStripe(analysis, repeat, minPeriod, maxPeriod)
		if candidate.k != 0 && isCoherentStripe(candidate) {
			period, component := fitStripe(analysis.profile, repeat, candidate.k, minPeriod, maxPeriod)
			periods[channel] = period
			estimates[channel].component = component
		}
	}

	result := image.NewRGBA(img.Rect)
	utils.ForEachPixel(size, func(x, y int) {
		index := y
		if direction == Vertical {
			index = x
		}
		original := img.RGBAAt(x, y)
		channels := [3]uint8{original.R, original.G, original.B}
		for c := 0; c < 3; c++ {
			corrected := float64(channels[c])
			if estimates[c].component != nil {
				corrected -= strength * estimates[c].component[index]
			}
			channels[c] = uint8(utils.ClampF64(math.Round(corrected), float64(utils.MinUint8), float64(utils.MaxUint8)))
		}
		result.SetRGBA(x, y, color.RGBA{R: channels[0], G: channels[1], B: channels[2], A: original.A})
	})
	return result, periods, nil
}

// validateParams verifies the common preconditions of the public functions.
func validateParams(img image.Image, direction Direction, minPeriod, maxPeriod, strength float64) error {
	if img == nil {
		return errors.New("image must not be nil")
	}
	// A typed nil pointer wrapped in an image.Image is not equal to nil, but
	// any method call on it would panic.
	switch value := img.(type) {
	case *image.Gray:
		if value == nil {
			return errors.New("image must not be nil")
		}
	case *image.RGBA:
		if value == nil {
			return errors.New("image must not be nil")
		}
	}
	size := img.Bounds().Size()
	if size.X <= 0 || size.Y <= 0 {
		return errors.New("image must not be empty")
	}
	if direction != Horizontal && direction != Vertical {
		return errors.New("invalid stripe direction")
	}
	if !isFinite(minPeriod) || !isFinite(maxPeriod) || !isFinite(strength) {
		return errors.New("period and strength values must be finite numbers")
	}
	if minPeriod < 2 {
		return errors.New("minPeriod must be at least 2")
	}
	if maxPeriod < minPeriod {
		return errors.New("maxPeriod must be greater than or equal to minPeriod")
	}
	if strength < 0 || strength > 1 {
		return errors.New("strength must be in the [0, 1] interval")
	}
	repeat := size.Y
	if direction == Vertical {
		repeat = size.X
	}
	if float64(repeat) < minPeriod+1 {
		return errors.New("image is too small along the repetition axis for the given period range")
	}
	return nil
}

func isFinite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

// stripeAnalysis holds everything estimated for one channel: the mean line
// profile (used to reconstruct the stripe component), the power of every
// harmonic averaged across all lines (the periodogram) and the mean energy
// of the centered individual lines.
type stripeAnalysis struct {
	profile []float64
	powers  []float64
	energy  float64
}

// analyzeGray estimates the mean line profile and the average per line
// periodogram of a grayscale image.
//
// Averaging the periodograms of every line instead of first collapsing the
// image into a single profile preserves weak stripes: the periodic component
// is coherent in every line while local detail and noise are not, so the
// stripe peak survives the averaging and the unrelated energy averages down.
func analyzeGray(img *image.Gray, direction Direction, repeat, lines int) stripeAnalysis {
	return analyze(repeat, lines, func(i, j int) float64 {
		if direction == Horizontal {
			return float64(img.GrayAt(j, i).Y)
		}
		return float64(img.GrayAt(i, j).Y)
	})
}

// analyzeRGBA behaves like analyzeGray for a single RGBA channel, where 0 is
// red, 1 is green and 2 is blue.
func analyzeRGBA(img *image.RGBA, direction Direction, repeat, lines, channel int) stripeAnalysis {
	return analyze(repeat, lines, func(i, j int) float64 {
		var pixel color.RGBA
		if direction == Horizontal {
			pixel = img.RGBAAt(j, i)
		} else {
			pixel = img.RGBAAt(i, j)
		}
		switch channel {
		case 0:
			return float64(pixel.R)
		case 1:
			return float64(pixel.G)
		default:
			return float64(pixel.B)
		}
	})
}

// analyze traverses the image as repeat lines of length lines. valueAt(i, j)
// returns the sample at repetition position i and within-line position j.
func analyze(repeat, lines int, valueAt func(i, j int) float64) stripeAnalysis {
	profile := make([]float64, repeat)
	powers := make([]float64, repeat/2+1)
	var totalEnergy float64

	for j := 0; j < lines; j++ {
		line := make([]float64, repeat)
		var lineSum float64
		for i := 0; i < repeat; i++ {
			value := valueAt(i, j)
			line[i] = value
			lineSum += value
		}
		lineMean := lineSum / float64(repeat)
		for i := range line {
			line[i] -= lineMean
			profile[i] += line[i]
			totalEnergy += line[i] * line[i]
		}
		for k := 1; k <= repeat/2; k++ {
			powers[k] += harmonicPower(line, repeat, k)
		}
	}

	for i := range profile {
		profile[i] /= float64(lines)
	}
	for k := range powers {
		powers[k] /= float64(lines)
	}
	return stripeAnalysis{
		profile: profile,
		powers:  powers,
		energy:  totalEnergy / float64(lines),
	}
}

// harmonicPower returns the spectral power carried by harmonic k of the
// centered line. Ordinary harmonics have a basis norm of n/2, while the
// Nyquist frequency (n even, k = n/2) has norm n.
func harmonicPower(centered []float64, n, k int) float64 {
	var cosine, sine float64
	for i, value := range centered {
		angle := 2 * math.Pi * float64(k) * float64(i) / float64(n)
		cosine += value * math.Cos(angle)
		sine += value * math.Sin(angle)
	}
	score := cosine*cosine + sine*sine
	if n%2 == 0 && k == n/2 {
		return score / float64(n)
	}
	return 2 * score / float64(n)
}

// stripeCandidate describes the strongest harmonic found in the requested
// period range.
type stripeCandidate struct {
	k         int
	meanPower float64
	linePower float64
	coherence float64
}

// selectStripe picks the harmonic whose period n/k falls inside the requested
// range and which carries the most power in the mean line profile. Selecting
// on the mean profile rather than on the per line periodogram makes the
// choice insensitive to uncorrelated image detail. A zero index means the
// range contains no estimable component.
func selectStripe(analysis stripeAnalysis, n int, minPeriod, maxPeriod float64) stripeCandidate {
	kMin := int(math.Floor(float64(n)/maxPeriod + 1e-12))
	if kMin < 1 {
		kMin = 1
	}
	kMax := int(math.Floor(float64(n)/minPeriod + 1e-12))
	if kMax > n/2 {
		kMax = n / 2
	}
	if kMin > kMax {
		return stripeCandidate{}
	}

	best := stripeCandidate{}
	for k := kMin; k <= kMax; k++ {
		meanPower := harmonicPower(analysis.profile, n, k)
		if meanPower <= best.meanPower {
			continue
		}
		linePower := analysis.powers[k]
		best = stripeCandidate{
			k:         k,
			meanPower: meanPower,
			linePower: linePower,
			coherence: coherence(meanPower, linePower),
		}
	}
	return best
}

// coherence is the ratio between the power of the mean line profile and the
// average power of the individual line periodograms. A component present in
// every line with the same phase approaches coherence 1, while uncorrelated
// detail averages down.
func coherence(meanPower, linePower float64) float64 {
	if linePower == 0 {
		return 0
	}
	return meanPower / linePower
}

// isCoherentStripe decides whether the selected harmonic is a genuine stripe.
// It has to be phase coherent across the lines and carry an amount of power
// that cannot be explained by floating point noise.
func isCoherentStripe(candidate stripeCandidate) bool {
	return candidate.k != 0 &&
		candidate.coherence >= minCoherence &&
		candidate.meanPower >= minStripePower
}

// fitStripe fits a single sinusoid A*cos(w*i) + B*sin(w*i) to the centered
// mean profile. The angular frequency is initialized at the selected integer
// harmonic and refined with one Gauss Newton step, which lets the reported
// period be non integer. It returns the refined period and the reconstructed
// zero mean stripe component. At the Nyquist frequency the sine basis
// vanishes, so the integer solution is kept unchanged.
func fitStripe(profile []float64, n, k int, minPeriod, maxPeriod float64) (float64, []float64) {
	integerPeriod := float64(n) / float64(k)
	if n%2 == 0 && k == n/2 {
		component, _, _ := sinusoid(profile, n, float64(k), true)
		return integerPeriod, component
	}

	omega := 2 * math.Pi * float64(k) / float64(n)
	initial, ampCos, ampSin := sinusoid(profile, n, float64(k), false)

	// Build the normal equations J'J * delta = J'r for the parameter vector
	// (A, B, omega), where the residual is r_i = profile_i - model_i.
	var normal matrix3
	var rhs [3]float64
	for i, value := range profile {
		angle := omega * float64(i)
		cosAngle := math.Cos(angle)
		sinAngle := math.Sin(angle)
		residual := value - initial[i]
		jacobian := [3]float64{
			cosAngle,
			sinAngle,
			float64(i) * (-ampCos*sinAngle + ampSin*cosAngle),
		}
		for row := 0; row < 3; row++ {
			rhs[row] += jacobian[row] * residual
			for col := 0; col < 3; col++ {
				normal[row][col] += jacobian[row] * jacobian[col]
			}
		}
	}

	initialSSE := sumSquaredError(profile, initial)
	refinedPeriod := integerPeriod
	refinedComponent := initial
	delta, ok := normal.solve(rhs)
	if ok {
		refinedOmega := omega + delta[2]
		candidatePeriod := 2 * math.Pi / refinedOmega
		if candidatePeriod >= minPeriod && candidatePeriod <= maxPeriod && isFinite(candidatePeriod) {
			candidateComponent, _, _ := sinusoid(profile, n, float64(n)/candidatePeriod, false)
			// Only adopt the refinement when it actually improves the fit;
			// otherwise the integer harmonic is already the best estimate.
			if sumSquaredError(profile, candidateComponent) < initialSSE {
				refinedPeriod = candidatePeriod
				refinedComponent = candidateComponent
			}
		}
	}
	return refinedPeriod, refinedComponent
}

// sumSquaredError returns the sum of the squared differences between the
// centered profile and a fitted sinusoidal component.
func sumSquaredError(profile, component []float64) float64 {
	var sse float64
	for i, value := range profile {
		diff := value - component[i]
		sse += diff * diff
	}
	return sse
}

// sinusoid projects the centered profile onto the cosine/sine basis of the
// given (possibly fractional) harmonic and returns the reconstructed
// component together with its cosine and sine amplitudes. At the Nyquist
// frequency the sine basis is identically zero and only the cosine
// coefficient is estimated.
func sinusoid(profile []float64, n int, harmonic float64, nyquist bool) ([]float64, float64, float64) {
	omega := 2 * math.Pi * harmonic / float64(n)
	var cosine, sine, cosNorm, sinNorm float64
	for i, value := range profile {
		angle := omega * float64(i)
		c := math.Cos(angle)
		s := math.Sin(angle)
		cosine += value * c
		sine += value * s
		cosNorm += c * c
		sinNorm += s * s
	}
	amplitudeCos := 0.0
	if cosNorm > 0 {
		amplitudeCos = cosine / cosNorm
	}
	amplitudeSin := 0.0
	if !nyquist && sinNorm > 0 {
		amplitudeSin = sine / sinNorm
	}

	component := make([]float64, n)
	for i := range component {
		angle := omega * float64(i)
		component[i] = amplitudeCos*math.Cos(angle) + amplitudeSin*math.Sin(angle)
	}
	return component, amplitudeCos, amplitudeSin
}

// matrix3 is a 3 by 3 matrix stored row by row.
type matrix3 [3][3]float64

// solve solves matrix * x = b for x using Gaussian elimination with partial
// pivoting. It returns ok = false when the matrix is singular.
func (m matrix3) solve(b [3]float64) ([3]float64, bool) {
	var x [3]float64
	for column := 0; column < 3; column++ {
		pivot := column
		for row := column + 1; row < 3; row++ {
			if math.Abs(m[row][column]) > math.Abs(m[pivot][column]) {
				pivot = row
			}
		}
		if math.Abs(m[pivot][column]) < 1e-12 {
			return x, false
		}
		m[column], m[pivot] = m[pivot], m[column]
		b[column], b[pivot] = b[pivot], b[column]
		for row := column + 1; row < 3; row++ {
			factor := m[row][column] / m[column][column]
			for j := column; j < 3; j++ {
				m[row][j] -= factor * m[column][j]
			}
			b[row] -= factor * b[column]
		}
	}
	for row := 2; row >= 0; row-- {
		sum := b[row]
		for j := row + 1; j < 3; j++ {
			sum -= m[row][j] * x[j]
		}
		x[row] = sum / m[row][row]
	}
	return x, true
}

func cloneGray(img *image.Gray) *image.Gray {
	clone := image.NewGray(img.Rect)
	copy(clone.Pix, img.Pix)
	return clone
}

func cloneRGBA(img *image.RGBA) *image.RGBA {
	clone := image.NewRGBA(img.Rect)
	copy(clone.Pix, img.Pix)
	return clone
}
