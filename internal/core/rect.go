package core

type Rect struct {
	X, Y, W, H int
}

func (r Rect) Empty() bool { return r.W <= 0 || r.H <= 0 }
func (r Rect) Right() int  { return r.X + r.W }
func (r Rect) Bottom() int { return r.Y + r.H }

func (r Rect) Intersect(o Rect) Rect {
	x0 := maxInt(r.X, o.X)
	y0 := maxInt(r.Y, o.Y)
	x1 := minInt(r.Right(), o.Right())
	y1 := minInt(r.Bottom(), o.Bottom())
	return Rect{x0, y0, x1 - x0, y1 - y0}
}

func (r Rect) Contains(x, y int) bool {
	return x >= r.X && y >= r.Y && x < r.Right() && y < r.Bottom()
}

func (r Rect) Inset(d int) Rect {
	return Rect{r.X + d, r.Y + d, r.W - 2*d, r.H - 2*d}
}

// Expand 向外扩张 d 像素。
func (r Rect) Expand(d int) Rect {
	return Rect{r.X - d, r.Y - d, r.W + 2*d, r.H + 2*d}
}

func (r Rect) Union(o Rect) Rect {
	x0 := minInt(r.X, o.X)
	y0 := minInt(r.Y, o.Y)
	x1 := maxInt(r.Right(), o.Right())
	y1 := maxInt(r.Bottom(), o.Bottom())
	return Rect{x0, y0, x1 - x0, y1 - y0}
}

func (r Rect) Add(dx, dy, dw, dh int) Rect {
	return Rect{r.X + dx, r.Y + dy, r.W + dw, r.H + dh}
}

func (r Rect) Center() (int, int) { return r.X + r.W/2, r.Y + r.H/2 }

// Pt 是浮点坐标点。
type Pt struct{ X, Y float64 }

func (p Pt) Add(q Pt) Pt  { return Pt{p.X + q.X, p.Y + q.Y} }
func (p Pt) Sub(q Pt) Pt  { return Pt{p.X - q.X, p.Y - q.Y} }
func (p Pt) Dist(q Pt) float64 {
	dx, dy := p.X-q.X, p.Y-q.Y
	return sqrt(dx*dx + dy*dy)
}

// PtPtr 返回点的指针，供可选的收笔终点使用。
func PtPtr(p Pt) *Pt { return &p }

type FRect struct{ X, Y, W, H float64 }

func (r FRect) Right() float64  { return r.X + r.W }
func (r FRect) Bottom() float64 { return r.Y + r.H }

func (r FRect) ToRect() Rect {
	x0 := iround(r.X)
	y0 := iround(r.Y)
	x1 := iround(r.Right())
	y1 := iround(r.Bottom())
	return Rect{x0, y0, x1 - x0, y1 - y0}
}

// Bounds 返回点的外扩包围盒。
func BoundsOf(pts []Pt, pad float64) FRect {
	if len(pts) == 0 {
		return FRect{}
	}
	minX, minY := pts[0].X, pts[0].Y
	maxX, maxY := minX, minY
	for _, p := range pts[1:] {
		if p.X < minX {
			minX = p.X
		}
		if p.Y < minY {
			minY = p.Y
		}
		if p.X > maxX {
			maxX = p.X
		}
		if p.Y > maxY {
			maxY = p.Y
		}
	}
	return FRect{minX - pad, minY - pad, maxX - minX + pad*2, maxY - minY + pad*2}
}
