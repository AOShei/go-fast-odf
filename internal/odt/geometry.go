package odt

import (
	"math"
	"strconv"
	"strings"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/order"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-odf/internal/ns"
	"github.com/go-fast-docs/go-fast-odf/internal/style"
)

// shapeBox returns the box on its page of the drawing element whose Start
// is current, in points, upright, as go-fast-ooxml gives a shape's box:
// from draw:transform where there is one (the shape of svg:width and
// svg:height at the origin, rotated, scaled, skewed and moved as it
// says), else from svg:x, svg:y, svg:width and svg:height, else for a
// line, a connector or a measure from its two ends (svg:x1 to svg:y2).
// ok is false for an element that gives no place (a group, whose box is
// its shapes').
func (r *reader) shapeBox() (gofastcore.Rect, bool) {
	w, _ := r.coord(ns.SVG, "width")
	h, _ := r.coord(ns.SVG, "height")
	if t, ok := r.s.Attr(ns.Draw, "transform"); ok {
		if m, ok := parseTransform(string(t)); ok {
			return m.bounds(w, h), true
		}
	}
	x, okx := r.coord(ns.SVG, "x")
	y, oky := r.coord(ns.SVG, "y")
	if okx || oky {
		return rect(x, y, x+w, y+h), true
	}
	x1, ok1 := r.coord(ns.SVG, "x1")
	y1, ok2 := r.coord(ns.SVG, "y1")
	x2, ok3 := r.coord(ns.SVG, "x2")
	y2, ok4 := r.coord(ns.SVG, "y2")
	if ok1 || ok2 || ok3 || ok4 {
		return rect(min(x1, x2), min(y1, y2), max(x1, x2), max(y1, y2)), true
	}
	return gofastcore.Rect{}, false
}

// coord reads a coordinate or length attribute in points.
func (r *reader) coord(space xmlscan.Space, local string) (float64, bool) {
	v, ok := r.s.Attr(space, local)
	if !ok {
		return 0, false
	}
	return style.Coordinate(string(v))
}

// rect is a box with its corners rounded to a hundredth of a point, as
// go-fast-ooxml rounds a shape's.
func rect(x0, y0, x1, y1 float64) gofastcore.Rect {
	return gofastcore.Rect{X0: round(x0), Y0: round(y0), X1: round(x1), Y1: round(y1)}
}

func round(v float64) float64 {
	if v < 0 {
		return -round(-v)
	}
	return float64(int64(v*100+0.5)) / 100
}

// affine is a transformation of the plane: x' = a x + c y + e, y' = b x +
// d y + f.
type affine struct{ a, b, c, d, e, f float64 }

var identity = affine{a: 1, d: 1}

// then returns t followed by u.
func (t affine) then(u affine) affine {
	return affine{
		a: u.a*t.a + u.c*t.b, b: u.b*t.a + u.d*t.b,
		c: u.a*t.c + u.c*t.d, d: u.b*t.c + u.d*t.d,
		e: u.a*t.e + u.c*t.f + u.e, f: u.b*t.e + u.d*t.f + u.f,
	}
}

func (t affine) apply(x, y float64) (float64, float64) {
	return t.a*x + t.c*y + t.e, t.b*x + t.d*y + t.f
}

// bounds is the upright box around the rectangle of size w, h at the
// origin once transformed.
func (t affine) bounds(w, h float64) gofastcore.Rect {
	x0, y0 := math.Inf(1), math.Inf(1)
	x1, y1 := math.Inf(-1), math.Inf(-1)
	for _, p := range [4][2]float64{{0, 0}, {w, 0}, {0, h}, {w, h}} {
		x, y := t.apply(p[0], p[1])
		x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
	}
	return rect(x0, y0, x1, y1)
}

// parseTransform reads draw:transform: rotate, translate, scale, skewX,
// skewY and matrix, applied in the order written, as LibreOffice applies
// them. An angle is in radians, positive turning the shape
// anticlockwise on the page (LibreOffice writes the angle mirrored, and
// reads it so); translate and the last two numbers of matrix are lengths.
// ok is false for a list it cannot read.
func parseTransform(v string) (affine, bool) {
	t := identity
	n := 0
	for v = strings.TrimSpace(v); v != ""; v = strings.TrimSpace(v) {
		open := strings.IndexByte(v, '(')
		end := strings.IndexByte(v, ')')
		if open < 0 || end < open || n >= 32 {
			return identity, false
		}
		n++
		name := strings.TrimSpace(v[:open])
		args := strings.FieldsFunc(v[open+1:end], func(c rune) bool { return c == ' ' || c == ',' || c == '\t' || c == '\n' || c == '\r' })
		v = v[end+1:]
		num := func(i int) (float64, bool) {
			if i >= len(args) {
				return 0, false
			}
			f, err := strconv.ParseFloat(args[i], 64)
			return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
		}
		length := func(i int) (float64, bool) {
			if i >= len(args) {
				return 0, false
			}
			if f, ok := style.Coordinate(args[i]); ok {
				return f, true
			}
			return num(i) // a number with no unit
		}
		var u affine
		switch name {
		case "rotate":
			a, ok := num(0)
			if !ok {
				return identity, false
			}
			sin, cos := math.Sincos(a)
			u = affine{a: cos, b: -sin, c: sin, d: cos}
		case "translate":
			x, ok := length(0)
			if !ok {
				return identity, false
			}
			y, _ := length(1)
			u = affine{a: 1, d: 1, e: x, f: y}
		case "scale":
			sx, ok := num(0)
			if !ok {
				return identity, false
			}
			sy, ok := num(1)
			if !ok {
				sy = sx
			}
			u = affine{a: sx, d: sy}
		case "skewX", "skewY":
			a, ok := num(0)
			if !ok {
				return identity, false
			}
			u = affine{a: 1, d: 1, c: math.Tan(a)}
			if name == "skewY" {
				u = affine{a: 1, d: 1, b: math.Tan(a)}
			}
		case "matrix":
			var m [6]float64
			for i := range m {
				f, ok := num(i)
				if i >= 4 {
					f, ok = length(i)
				}
				if !ok {
					return identity, false
				}
				m[i] = f
			}
			u = affine{a: m[0], b: m[1], c: m[2], d: m[3], e: m[4], f: m[5]}
		default:
			return identity, false
		}
		t = t.then(u)
	}
	return t, true
}

// boxOf returns the box around the boxes of blocks: the box of the shape
// or group they came from, and whether any has one.
func boxOf(blocks []gofastcore.Block) (gofastcore.Rect, bool) {
	var box gofastcore.Rect
	boxed := false
	for i := range blocks {
		b := blocks[i].Loc.BBox
		if b == (gofastcore.Rect{}) {
			continue
		}
		if !boxed {
			box, boxed = b, true
			continue
		}
		box = gofastcore.Rect{X0: min(box.X0, b.X0), Y0: min(box.Y0, b.Y0), X1: max(box.X1, b.X1), Y1: max(box.Y1, b.Y1)}
	}
	return box, boxed
}

// orderItem is what core's order sorts for a shape whose blocks are
// blocks, on a page of the given size (zero where it is not known).
func orderItem(blocks []gofastcore.Block, i int, w, h float64) order.Item {
	box, boxed := boxOf(blocks)
	rect := order.Rect{X0: box.X0, Y0: box.Y0, X1: box.X1, Y1: box.Y1}
	return order.Item{Box: rect, Rank: order.Rank(rect, boxed, w, h), First: i, End: i + 1}
}
