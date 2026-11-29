// Package contour extracts closed contours from binary images.
//
// A pixel belongs to the foreground when its gray value is not zero and to the
// background when it is zero. The image is treated as a grid of unit squares,
// one per pixel. A contour is the closed polygon that separates foreground from
// background: every unit segment between a foreground pixel and a background
// pixel (or the outside of the image) belongs to exactly one contour, so no
// boundary is ever reported twice.
//
// The foreground may be defined with four or eight neighbour connectivity. The
// background implicitly uses the complementary rule (four neighbours for
// [Connectivity8], eight for [Connectivity4]), which keeps the topology
// consistent: a diagonal foreground contact can neither merge two foreground
// regions under [Connectivity4] nor leak the background through the contact
// under [Connectivity8].
package contour

import (
	"errors"
	"image"
	"math"
)

// Connectivity selects the neighbour rule that decides whether foreground
// pixels belong to the same region.
type Connectivity int

const (
	// Connectivity4 joins pixels that share an edge.
	Connectivity4 Connectivity = 4
	// Connectivity8 joins pixels that share an edge or a corner.
	Connectivity8 Connectivity = 8
)

// Direction is the winding direction of the points of a contour in image
// coordinates, where x grows to the right and y grows downwards. It is the
// direction in which the boundary is walked with the foreground on the right,
// which is also the direction in which the polygon appears on screen.
type Direction int

const (
	// Clockwise is the direction of an enclosed foreground region (an outer
	// contour).
	Clockwise Direction = iota
	// CounterClockwise is the direction of an enclosed background region (a
	// hole).
	CounterClockwise
)

// String returns the name of the direction.
func (d Direction) String() string {
	switch d {
	case Clockwise:
		return "clockwise"
	case CounterClockwise:
		return "counterclockwise"
	default:
		return "unknown"
	}
}

// Contour is one closed boundary of a binary image.
//
// Points are the corners of the boundary polygon in boundary order. A pixel at
// (x, y) covers the unit square from (x, y) to (x+1, y+1), so the components of
// a point range from Bounds().Min to Bounds().Max inclusive and a source with a
// non-zero Bounds yields points in that same offset space. Consecutive points
// are always unit steps and the loop is closed implicitly: the last point is a
// unit step away from the first and the first point is not repeated at the end.
//
// Hole reports whether the contour encloses a background region instead of a
// foreground region. Direction is [Clockwise] for outer contours and
// [CounterClockwise] for holes. Parent is the index of the contour immediately
// surrounding this one, or -1 when the contour is not nested inside another
// contour. Children holds the indices of the directly nested contours. Parent
// and Children form a forest whose levels alternate between foreground regions
// and holes.
type Contour struct {
	Points    []image.Point
	Hole      bool
	Direction Direction
	Parent    int
	Children  []int
}

// edge is a directed boundary segment with the foreground on its right.
type edge struct {
	from image.Point
	to   image.Point
}

// boundaryDirs lists the unit directions in clockwise screen order.
var boundaryDirs = [4]image.Point{
	{X: 1, Y: 0},  // east
	{X: 0, Y: 1},  // south
	{X: -1, Y: 0}, // west
	{X: 0, Y: -1}, // north
}

// FindContours traces every closed contour of a binary image.
//
// Foreground pixels are those whose gray value is not zero. connectivity
// selects the neighbour rule for the foreground and must be either
// [Connectivity4] or [Connectivity8].
//
// Each closed boundary is returned exactly once. An enclosed foreground region
// is an outer contour ([Contour.Hole] is false, direction clockwise) and an
// enclosed background region is a hole ([Contour.Hole] is true, direction
// counterclockwise). Background that is connected to the border of the image is
// the outside and does not produce a contour. [Contour.Parent] and
// [Contour.Children] describe any nesting depth, for example a hole inside an
// island that itself lies in a hole.
//
// Contours are ordered by the first boundary segment found in row-major order,
// so the result is deterministic for a given input.
//
// The input image is only read. An empty image yields an empty result. A nil
// image or an unsupported connectivity value yields an error.
//
// Example of usage:
//
//	bin, _ := threshold.Threshold(gray, 100, threshold.ThreshBinary)
//	contours, err := contour.FindContours(bin, contour.Connectivity8)
//	for _, c := range contours {
//		// c.Points are ordered along the boundary, c.Hole tells holes apart
//		// from outer contours and c.Parent/c.Children describe the nesting.
//	}
func FindContours(img *image.Gray, connectivity Connectivity) ([]Contour, error) {
	if img == nil {
		return nil, errors.New("contour: image must not be nil")
	}
	var turnOrder [3]int
	switch connectivity {
	case Connectivity4:
		// At a diagonal foreground contact the boundary turns right, so the two
		// foreground pixels keep separate contours.
		turnOrder = [3]int{1, 0, 3}
	case Connectivity8:
		// At a diagonal foreground contact the boundary turns left, so the two
		// foreground pixels share one contour.
		turnOrder = [3]int{3, 0, 1}
	default:
		return nil, errors.New("contour: invalid connectivity, expected Connectivity4 or Connectivity8")
	}

	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width == 0 || height == 0 {
		return []Contour{}, nil
	}
	// Copy the foreground into a contiguous grid so that the neighbour tests
	// below do not pay for a bounds check and a GrayAt call each.
	foreground := make([]bool, width*height)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			foreground[y*width+x] = img.GrayAt(bounds.Min.X+x, bounds.Min.Y+y).Y != 0
		}
	}
	at := func(x, y int) bool {
		return x >= 0 && x < width && y >= 0 && y < height && foreground[y*width+x]
	}
	point := func(x, y int) image.Point {
		return image.Pt(bounds.Min.X+x, bounds.Min.Y+y)
	}

	// Collect the directed boundary segments. Every segment is generated once,
	// by the foreground pixel that it bounds, and is directed so that the
	// foreground lies on its right-hand side.
	var edges []edge
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			if !at(x, y) {
				continue
			}
			if !at(x, y-1) {
				edges = append(edges, edge{from: point(x, y), to: point(x+1, y)})
			}
			if !at(x+1, y) {
				edges = append(edges, edge{from: point(x+1, y), to: point(x+1, y+1)})
			}
			if !at(x, y+1) {
				edges = append(edges, edge{from: point(x+1, y+1), to: point(x, y+1)})
			}
			if !at(x-1, y) {
				edges = append(edges, edge{from: point(x, y+1), to: point(x, y)})
			}
		}
	}
	if len(edges) == 0 {
		return []Contour{}, nil
	}

	outgoing := make(map[image.Point][]int, len(edges))
	for i, e := range edges {
		outgoing[e.from] = append(outgoing[e.from], i)
	}

	// The successor of a segment is fixed by the turn rule at its end point.
	// Choosing one successor per segment partitions all segments into disjoint
	// cycles, which makes the traversal deterministic and reports every
	// boundary exactly once.
	successor := make([]int, len(edges))
	for i, e := range edges {
		incoming := directionIndex(e.to.Sub(e.from))
		candidates := outgoing[e.to]
		chosen := -1
		for _, turn := range turnOrder {
			want := boundaryDirs[(incoming+turn)%4]
			for _, c := range candidates {
				if edges[c].to.Sub(edges[c].from) == want {
					chosen = c
					break
				}
			}
			if chosen >= 0 {
				break
			}
		}
		successor[i] = chosen
	}

	visited := make([]bool, len(edges))
	contours := make([]Contour, 0, len(edges)/4+1)
	for start := range edges {
		if visited[start] {
			continue
		}
		var points []image.Point
		for current := start; ; {
			visited[current] = true
			points = append(points, edges[current].from)
			current = successor[current]
			if current < 0 || current == start {
				break
			}
		}
		if len(points) < 2 {
			// A boundary needs at least two segments; a closed region has at
			// least four. Guard the traversal anyway.
			continue
		}
		contour := Contour{Points: points, Parent: -1, Direction: Clockwise}
		if signedDoubleArea(points) < 0 {
			contour.Hole = true
			contour.Direction = CounterClockwise
		}
		contours = append(contours, contour)
	}

	assignParents(contours)
	return contours, nil
}

// directionIndex returns the index of a unit direction in boundaryDirs, or -1
// when the vector is not one of the four unit steps.
func directionIndex(d image.Point) int {
	for i, dir := range boundaryDirs {
		if d == dir {
			return i
		}
	}
	return -1
}

// signedDoubleArea returns twice the signed area of the polygon described by
// points. With y growing downwards a positive value means the points wind
// clockwise on screen.
func signedDoubleArea(points []image.Point) int64 {
	var sum int64
	for i := range points {
		p := points[i]
		q := points[(i+1)%len(points)]
		sum += int64(p.X)*int64(q.Y) - int64(q.X)*int64(p.Y)
	}
	return sum
}

// contourBox is the axis aligned bounding box of a contour together with its
// absolute area, used to find the smallest enclosing contour.
type contourBox struct {
	minX, minY, maxX, maxY int
	area                   int64
}

// assignParents builds the nesting forest. A contour is nested inside the
// smallest-area contour that contains a point of its interior. Children are
// appended in contour order, so the forest is deterministic as well.
func assignParents(contours []Contour) {
	boxes := make([]contourBox, len(contours))
	for i, c := range contours {
		b := contourBox{
			minX: c.Points[0].X, maxX: c.Points[0].X,
			minY: c.Points[0].Y, maxY: c.Points[0].Y,
		}
		for _, p := range c.Points {
			if p.X < b.minX {
				b.minX = p.X
			}
			if p.X > b.maxX {
				b.maxX = p.X
			}
			if p.Y < b.minY {
				b.minY = p.Y
			}
			if p.Y > b.maxY {
				b.maxY = p.Y
			}
		}
		b.area = signedDoubleArea(c.Points)
		if b.area < 0 {
			b.area = -b.area
		}
		boxes[i] = b
	}
	minRow := boxes[0].minY
	for _, b := range boxes {
		if b.minY < minRow {
			minRow = b.minY
		}
	}
	// Group the boxes by the image rows they span. A point can only be inside a
	// box that spans its row, so each query only tests the boxes crossing that
	// row; on a given row only a few boundaries can cross it, so the index stays
	// small.
	rows := bucketIndex(boxes, minRow)
	for i := range contours {
		point := interiorPoint(contours[i])
		parent := -1
		var parentArea int64
		for _, j := range rows[int(math.Floor(point[1]))-minRow] {
			if j == i {
				continue
			}
			// The bounding box is only a pre-filter; the even-odd test below is
			// what guarantees correctness for concave boundaries.
			if point[0] < float64(boxes[j].minX) || point[0] > float64(boxes[j].maxX) ||
				point[1] < float64(boxes[j].minY) || point[1] > float64(boxes[j].maxY) {
				continue
			}
			if !pointInPolygon(point, contours[j].Points) {
				continue
			}
			if parent < 0 || boxes[j].area < parentArea {
				parent, parentArea = j, boxes[j].area
			}
		}
		contours[i].Parent = parent
	}
	for i := range contours {
		if p := contours[i].Parent; p >= 0 {
			contours[p].Children = append(contours[p].Children, i)
		}
	}
}

// bucketIndex groups the boxes by the integer image rows their vertical extent
// covers. minRow is the smallest row of any box, so the groups are indexed from
// it. The interior point of a contour has a fractional y coordinate inside the
// extent of its own box, so its floor row is always registered.
func bucketIndex(boxes []contourBox, minRow int) [][]int {
	maxRow := minRow
	for _, b := range boxes {
		if b.maxY > maxRow {
			maxRow = b.maxY
		}
	}
	rows := make([][]int, maxRow-minRow+1)
	for i, b := range boxes {
		for y := b.minY; y <= b.maxY; y++ {
			rows[y-minRow] = append(rows[y-minRow], i)
		}
	}
	return rows
}

// interiorPoint returns a point strictly inside the polygon of the contour and
// outside any contour nested in it. The point is offset from the midpoint of
// the first segment towards the polygon interior by a quarter of a pixel: a
// nested boundary is at least a whole pixel away, so the point stays in the
// pixel that the segment bounds.
func interiorPoint(c Contour) [2]float64 {
	from, to := c.Points[0], c.Points[1]
	// The polygon interior lies to the right of a clockwise boundary and to
	// the left of a counterclockwise one (a hole is counterclockwise).
	dx, dy := float64(to.X-from.X), float64(to.Y-from.Y)
	nx, ny := -dy, dx // right-hand normal
	if c.Hole {
		nx, ny = -nx, -ny
	}
	return [2]float64{
		float64(from.X+to.X)/2 + nx*0.25,
		float64(from.Y+to.Y)/2 + ny*0.25,
	}
}

// pointInPolygon reports whether the point lies inside the polygon using the
// even-odd rule. Points on the boundary are not produced by interiorPoint.
func pointInPolygon(point [2]float64, polygon []image.Point) bool {
	inside := false
	px, py := point[0], point[1]
	for i := range polygon {
		a := polygon[i]
		b := polygon[(i+1)%len(polygon)]
		ay, by := float64(a.Y), float64(b.Y)
		if (ay > py) == (by > py) {
			continue
		}
		crossingX := float64(a.X) + (py-ay)*(float64(b.X-a.X))/(by-ay)
		if crossingX > px {
			inside = !inside
		}
	}
	return inside
}
