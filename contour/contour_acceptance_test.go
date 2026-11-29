package contour

import (
	"image"
	"image/color"
	"testing"

	"github.com/ernyoke/imger/imgio"
)

// -----------------------------Acceptance tests------------------------------------

// Test_Acceptance_FindContoursFromImage traces the contours of a real binarized
// image, which is the shape of the data the Canny edge detection returns, and
// checks that every reported boundary is a closed ring that is reported only
// once.
func Test_Acceptance_FindContoursFromImage(t *testing.T) {
	gray, err := imgio.ImreadGray("../res/engine.png")
	if err != nil {
		t.Fatalf("could not read image: %v", err)
	}
	binary := image.NewGray(gray.Bounds())
	for y := gray.Bounds().Min.Y; y < gray.Bounds().Max.Y; y++ {
		for x := gray.Bounds().Min.X; x < gray.Bounds().Max.X; x++ {
			if gray.GrayAt(x, y).Y >= 128 {
				binary.SetGray(x, y, color.Gray{Y: 255})
			}
		}
	}
	contours, err := FindContours(binary, Connectivity8)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(contours) == 0 {
		t.Fatal("expected contours for a non-empty binary image")
	}
	assertNoDuplicateBoundary(t, contours)
	for _, c := range contours {
		assertClosedRing(t, c.Points)
		area := signedDoubleArea(c.Points)
		if c.Hole && area > 0 {
			t.Fatalf("hole winds clockwise: %+v", c.Points)
		}
		if !c.Hole && area < 0 {
			t.Fatalf("outer contour winds counterclockwise: %+v", c.Points)
		}
	}
	// The result must be deterministic.
	again, err := FindContours(binary, Connectivity8)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(again) != len(contours) {
		t.Fatalf("second run returned %d contours, first returned %d", len(again), len(contours))
	}
	for i := range contours {
		if len(again[i].Points) != len(contours[i].Points) || again[i].Points[0] != contours[i].Points[0] {
			t.Fatalf("second run differs at contour %d: %v vs %v", i, again[i].Points, contours[i].Points)
		}
	}
}
