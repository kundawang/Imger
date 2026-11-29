package contour

import (
	"image"
	"image/color"
	"math/rand"
	"testing"
)

var grayOn = color.Gray{Y: 255}

// -------------------------------- helpers ---------------------------------------

func grayFromRows(rows []string) *image.Gray {
	height := len(rows)
	width := 0
	for _, row := range rows {
		if len(row) > width {
			width = len(row)
		}
	}
	return grayInRect(rows, image.Rect(0, 0, width, height))
}

func grayInRect(rows []string, rect image.Rectangle) *image.Gray {
	img := image.NewGray(rect)
	for y, row := range rows {
		for x := 0; x < len(row); x++ {
			if row[x] == '1' {
				img.SetGray(x+rect.Min.X, y+rect.Min.Y, grayOn)
			}
		}
	}
	return img
}

func find(t *testing.T, img *image.Gray, connectivity Connectivity) []Contour {
	t.Helper()
	contours, err := FindContours(img, connectivity)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	return contours
}

// assertClosedRing checks that consecutive points are unit steps, that the loop
// closes, and that no point repeats the first point at the end.
func assertClosedRing(t *testing.T, points []image.Point) {
	t.Helper()
	if len(points) == 0 {
		t.Fatal("contour has no points")
	}
	for i := range points {
		p := points[i]
		q := points[(i+1)%len(points)]
		if abs(p.X-q.X)+abs(p.Y-q.Y) != 1 {
			t.Fatalf("points %v and %v are not unit neighbours", p, q)
		}
	}
}

// assertNoDuplicateBoundary reports an error when the same directed boundary
// segment appears in more than one contour.
func assertNoDuplicateBoundary(t *testing.T, contours []Contour) {
	t.Helper()
	type segment struct{ from, to image.Point }
	seen := make(map[segment]int)
	for i, c := range contours {
		for j := range c.Points {
			s := segment{c.Points[j], c.Points[(j+1)%len(c.Points)]}
			if other, ok := seen[s]; ok {
				t.Fatalf("segment %v reported by contours %d and %d", s, other, i)
			}
			seen[s] = i
		}
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// -------------------------------- unit tests ------------------------------------

func TestFindContoursEmptyImage(t *testing.T) {
	contours := find(t, image.NewGray(image.Rect(0, 0, 0, 0)), Connectivity8)
	if len(contours) != 0 {
		t.Fatalf("expected no contours, got %d", len(contours))
	}
}

func TestFindContoursNilImage(t *testing.T) {
	if _, err := FindContours(nil, Connectivity8); err == nil {
		t.Fatal("expected an error for a nil image")
	}
}

func TestFindContoursInvalidConnectivity(t *testing.T) {
	if _, err := FindContours(grayFromRows([]string{"1"}), Connectivity(6)); err == nil {
		t.Fatal("expected an error for an unsupported connectivity")
	}
}

// TestFindContoursFiveByFiveWithOneHole is the fixed case from the task: a 5x5
// square with one background pixel carved out of its centre. It must yield
// exactly one outer contour and one hole, nested as parent and child, with the
// outer contour clockwise and the hole counterclockwise.
func TestFindContoursFiveByFiveWithOneHole(t *testing.T) {
	img := grayFromRows([]string{
		"11111",
		"11111",
		"11011",
		"11111",
		"11111",
	})
	for _, connectivity := range []Connectivity{Connectivity4, Connectivity8} {
		contours := find(t, img, connectivity)
		if len(contours) != 2 {
			t.Fatalf("connectivity %d: expected 2 contours, got %d", connectivity, len(contours))
		}
		outer, hole := contours[0], contours[1]
		if outer.Hole {
			t.Fatalf("connectivity %d: contour 0 must be the outer contour: %+v", connectivity, outer)
		}
		if !hole.Hole {
			t.Fatalf("connectivity %d: contour 1 must be the hole: %+v", connectivity, hole)
		}
		if outer.Parent != -1 {
			t.Errorf("connectivity %d: outer parent = %d, want -1", connectivity, outer.Parent)
		}
		if hole.Parent != 0 {
			t.Errorf("connectivity %d: hole parent = %d, want 0", connectivity, hole.Parent)
		}
		if len(outer.Children) != 1 || outer.Children[0] != 1 {
			t.Errorf("connectivity %d: outer children = %v, want [1]", connectivity, outer.Children)
		}
		if len(hole.Children) != 0 {
			t.Errorf("connectivity %d: hole children = %v, want none", connectivity, hole.Children)
		}
		if outer.Direction != Clockwise {
			t.Errorf("connectivity %d: outer direction = %v, want clockwise", connectivity, outer.Direction)
		}
		if hole.Direction != CounterClockwise {
			t.Errorf("connectivity %d: hole direction = %v, want counterclockwise", connectivity, hole.Direction)
		}
		// The outer boundary of a 5x5 square is its 20 unit perimeter steps.
		if len(outer.Points) != 20 {
			t.Errorf("connectivity %d: outer has %d points, want 20: %v", connectivity, len(outer.Points), outer.Points)
		}
		// The carved pixel is a single unit square.
		if len(hole.Points) != 4 {
			t.Errorf("connectivity %d: hole has %d points, want 4: %v", connectivity, len(hole.Points), hole.Points)
		}
		if got := signedDoubleArea(hole.Points); got >= 0 {
			t.Errorf("connectivity %d: hole area = %d, want negative", connectivity, got)
		}
		if got := signedDoubleArea(outer.Points); got <= 0 {
			t.Errorf("connectivity %d: outer area = %d, want positive", connectivity, got)
		}
		assertClosedRing(t, outer.Points)
		assertClosedRing(t, hole.Points)
		assertNoDuplicateBoundary(t, contours)
	}
}

func TestFindContoursSinglePixel(t *testing.T) {
	for _, connectivity := range []Connectivity{Connectivity4, Connectivity8} {
		contours := find(t, grayFromRows([]string{"1"}), connectivity)
		if len(contours) != 1 {
			t.Fatalf("connectivity %d: expected 1 contour, got %d", connectivity, len(contours))
		}
		if contours[0].Hole {
			t.Error("single pixel must be an outer contour")
		}
		if len(contours[0].Points) != 4 {
			t.Errorf("connectivity %d: points = %v, want a square of 4 points", connectivity, contours[0].Points)
		}
		assertClosedRing(t, contours[0].Points)
	}
}

func TestFindContoursDiagonalContactFourConnectivity(t *testing.T) {
	// The two pixels touch only at a corner, so under 4-connectivity they are
	// two separate foreground regions with two separate boundaries.
	img := grayFromRows([]string{
		"10",
		"01",
	})
	contours := find(t, img, Connectivity4)
	if len(contours) != 2 {
		t.Fatalf("expected 2 contours, got %d: %+v", len(contours), contours)
	}
	for _, c := range contours {
		if c.Hole {
			t.Errorf("diagonal pixels must not create a hole: %+v", c)
		}
	}
	assertNoDuplicateBoundary(t, contours)
}

func TestFindContoursDiagonalContactEightConnectivity(t *testing.T) {
	// Under 8-connectivity the two pixels form one region, so there is a single
	// contour and no hole. The diagonal background pixels are not connected
	// (complementary rule), so the outside does not leak in between.
	img := grayFromRows([]string{
		"10",
		"01",
	})
	contours := find(t, img, Connectivity8)
	if len(contours) != 1 {
		t.Fatalf("expected 1 contour, got %d: %+v", len(contours), contours)
	}
	if contours[0].Hole {
		t.Error("the merged region must be an outer contour")
	}
	assertClosedRing(t, contours[0].Points)
}

func TestFindContoursBorderTouching(t *testing.T) {
	// Foreground filling the whole image has no hole and its contour runs along
	// the image border.
	img := grayFromRows([]string{
		"111",
		"111",
		"111",
	})
	contours := find(t, img, Connectivity8)
	if len(contours) != 1 {
		t.Fatalf("expected 1 contour, got %d", len(contours))
	}
	if contours[0].Hole {
		t.Error("border-touching foreground is an outer contour")
	}
	if len(contours[0].Points) != 12 {
		t.Errorf("border points = %d, want 12: %v", len(contours[0].Points), contours[0].Points)
	}
	assertClosedRing(t, contours[0].Points)
}

func TestFindContoursBackgroundTouchingBorderIsNotAHole(t *testing.T) {
	// The notch connects to the border, so the background is the outside and it
	// must not be reported as a hole.
	img := grayFromRows([]string{
		"11111",
		"01111",
		"11111",
	})
	contours := find(t, img, Connectivity8)
	if len(contours) != 1 || contours[0].Hole {
		t.Fatalf("expected one outer contour, got %+v", contours)
	}
}

func TestFindContoursMultipleHoles(t *testing.T) {
	img := grayFromRows([]string{
		"11111",
		"10101",
		"11111",
	})
	for _, connectivity := range []Connectivity{Connectivity4, Connectivity8} {
		contours := find(t, img, connectivity)
		if len(contours) != 3 {
			t.Fatalf("connectivity %d: expected 3 contours, got %d: %+v", connectivity, len(contours), contours)
		}
		if contours[0].Hole || contours[0].Parent != -1 {
			t.Errorf("connectivity %d: contour 0 = %+v, want outer root", connectivity, contours[0])
		}
		if len(contours[0].Children) != 2 {
			t.Errorf("connectivity %d: outer children = %v, want two holes", connectivity, contours[0].Children)
		}
		for _, c := range contours[1:] {
			if !c.Hole || c.Parent != 0 {
				t.Errorf("connectivity %d: contour = %+v, want hole child of 0", connectivity, c)
			}
		}
		assertNoDuplicateBoundary(t, contours)
	}
}

func TestFindContoursNestedHoles(t *testing.T) {
	// Outer square, hole, island inside the hole, hole inside the island.
	img := grayFromRows([]string{
		"1111111",
		"1000001",
		"1011101",
		"1010101",
		"1011101",
		"1000001",
		"1111111",
	})
	contours := find(t, img, Connectivity8)
	if len(contours) != 4 {
		t.Fatalf("expected 4 contours, got %d: %+v", len(contours), contours)
	}
	// Level 0: outer; level 1: big hole; level 2: island; level 3: small hole.
	var outer, bigHole, island, smallHole = -1, -1, -1, -1
	for i, c := range contours {
		area := signedDoubleArea(c.Points)
		switch {
		case !c.Hole && area > 0 && outer < 0:
			outer = i
		case c.Hole:
			if bigHole < 0 {
				bigHole = i
			} else {
				smallHole = i
			}
		case !c.Hole && island < 0:
			island = i
		}
	}
	if outer < 0 || bigHole < 0 || island < 0 || smallHole < 0 {
		t.Fatalf("did not find all nesting levels: outer=%d bigHole=%d island=%d smallHole=%d in %+v",
			outer, bigHole, island, smallHole, contours)
	}
	checkParent := func(child, parent int) {
		t.Helper()
		if contours[child].Parent != parent {
			t.Errorf("contour %d parent = %d, want %d", child, contours[child].Parent, parent)
		}
	}
	checkParent(bigHole, outer)
	checkParent(island, bigHole)
	checkParent(smallHole, island)
	if contours[outer].Parent != -1 {
		t.Errorf("outer parent = %d, want -1", contours[outer].Parent)
	}
	assertNoDuplicateBoundary(t, contours)
}

func TestFindContoursNonZeroBounds(t *testing.T) {
	rect := image.Rect(10, 20, 13, 23)
	img := grayInRect([]string{
		"111",
		"101",
		"111",
	}, rect)
	contours := find(t, img, Connectivity8)
	if len(contours) != 2 {
		t.Fatalf("expected 2 contours, got %d", len(contours))
	}
	for _, c := range contours {
		for _, p := range c.Points {
			// Points are polygon corners, so they range from Bounds().Min to
			// Bounds().Max inclusive.
			if p.X < rect.Min.X || p.X > rect.Max.X || p.Y < rect.Min.Y || p.Y > rect.Max.Y {
				t.Errorf("point %v outside the corner range of %v", p, rect)
			}
		}
		assertClosedRing(t, c.Points)
	}
	// The hole surrounds the single background pixel (11, 21).
	corners := map[image.Point]bool{
		{X: 11, Y: 21}: true,
		{X: 12, Y: 21}: true,
		{X: 12, Y: 22}: true,
		{X: 11, Y: 22}: true,
	}
	if len(contours[1].Points) != 4 {
		t.Fatalf("hole points = %v, want the four corners of the carved pixel", contours[1].Points)
	}
	for _, p := range contours[1].Points {
		if !corners[p] {
			t.Errorf("hole point %v is not a corner of the carved pixel", p)
		}
	}
}

func TestFindContoursSolidSquareDirection(t *testing.T) {
	img := grayFromRows([]string{
		"111",
		"111",
		"111",
	})
	contours := find(t, img, Connectivity4)
	if len(contours) != 1 {
		t.Fatalf("expected 1 contour, got %d", len(contours))
	}
	if contours[0].Direction != Clockwise {
		t.Errorf("direction = %v, want clockwise", contours[0].Direction)
	}
	if area := signedDoubleArea(contours[0].Points); area != 18 {
		t.Errorf("area = %d, want 18", area)
	}
}

// TestFindContoursRandomImages checks the structural invariants on random
// images: closed unit-step rings, no duplicated boundary segment, consistent
// direction, and a well-formed parent/child forest.
func TestFindContoursRandomImages(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	for iter := 0; iter < 500; iter++ {
		width, height := 1+r.Intn(9), 1+r.Intn(9)
		rows := make([]string, height)
		for y := 0; y < height; y++ {
			row := make([]byte, width)
			for x := 0; x < width; x++ {
				row[x] = '0'
				if r.Intn(2) == 1 {
					row[x] = '1'
				}
			}
			rows[y] = string(row)
		}
		img := grayFromRows(rows)
		for _, connectivity := range []Connectivity{Connectivity4, Connectivity8} {
			contours := find(t, img, connectivity)
			if contours == nil {
				t.Fatalf("iter %d: expected a non-nil empty slice for a blank image", iter)
			}
			assertNoDuplicateBoundary(t, contours)
			for i, c := range contours {
				if len(c.Points) == 0 {
					t.Fatalf("iter %d conn %d shape %v: contour %d is empty", iter, connectivity, rows, i)
				}
				for _, p := range c.Points {
					b := img.Bounds()
					if p.X < b.Min.X || p.X > b.Max.X || p.Y < b.Min.Y || p.Y > b.Max.Y {
						t.Fatalf("iter %d shape %v: point %v outside the corner range of %v", iter, rows, p, b)
					}
				}
				assertClosedRing(t, c.Points)
				area := signedDoubleArea(c.Points)
				if c.Hole && area > 0 {
					t.Fatalf("iter %d conn %d shape %v: hole %d winds clockwise: %v", iter, connectivity, rows, i, c.Points)
				}
				if !c.Hole && area < 0 {
					t.Fatalf("iter %d conn %d shape %v: outer %d winds counterclockwise: %v", iter, connectivity, rows, i, c.Points)
				}
				if c.Parent < -1 || c.Parent >= len(contours) || c.Parent == i {
					t.Fatalf("iter %d: invalid parent %d for contour %d", iter, c.Parent, i)
				}
				for _, child := range c.Children {
					if child < 0 || child >= len(contours) || contours[child].Parent != i {
						t.Fatalf("iter %d: invalid child %d of contour %d", iter, child, i)
					}
				}
				if c.Parent >= 0 && contours[c.Parent].Hole == c.Hole {
					t.Fatalf("iter %d conn %d shape %v: parent and child %d have the same role", iter, connectivity, rows, i)
				}
			}
		}
	}
}
