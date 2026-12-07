package core

import "sort"

// 本文件是与平台无关的软件光栅器：所有标注、工具条、序号徽章都在这里画出，
// 不依赖 GDI/GDI+，以便核心逻辑可以跨平台复用并做单元测试。

// BlendClip 把一个不透明颜色按覆盖率混入，供扫描线填充使用。
func (im *Image) blendCoverageAt(x, y int, c Color, cov float64) {
	if cov <= 0 || !im.In(x, y) {
		return
	}
	a := cov
	if a > 1 {
		a = 1
	}
	im.BlendCoverage(x, y, c, uint8(a*255+.5))
}

// FillRectF 填充一个浮点矩形，边缘按 1px 抗锯齿。
func (im *Image) FillRectF(r FRect, c Color) {
	if c.A == 0 {
		return
	}
	clip := im.ClipRect()
	x0 := maxInt(clip.X, int(floor(r.X)))
	y0 := maxInt(clip.Y, int(floor(r.Y)))
	x1 := mini(clip.Right(), int(ceil(r.Right())))
	y1 := mini(clip.Bottom(), int(ceil(r.Bottom())))
	for y := y0; y < y1; y++ {
		cy := float64(y) + 0.5
		vy := coverage1D(r.Y, r.Bottom(), cy, 1)
		if vy <= 0 {
			continue
		}
		for x := x0; x < x1; x++ {
			cx := float64(x) + 0.5
			vx := coverage1D(r.X, r.Right(), cx, 1)
			im.blendCoverageAt(x, y, c, vx*vy)
		}
	}
}

// coverage1D 返回一维区间 [lo,hi] 对中心 c、宽 w 的像素的覆盖比例。
func coverage1D(lo, hi, c, w float64) float64 {
	d := minF(c+w/2, hi) - maxF(c-w/2, lo)
	if d <= 0 {
		return 0
	}
	if d >= w {
		return 1
	}
	return d / w
}

func minF(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}
func maxF(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

// FillRoundRectF 填充圆角矩形（SDF 精确抗锯齿）。
func (im *Image) FillRoundRectF(r FRect, radius float64, c Color) {
	im.fillSDF(r, c, func(px, py float64) float64 {
		return roundRectSDF(px, py, r, radius)
	})
}

// StrokeRoundRectF 描边圆角矩形。
func (im *Image) StrokeRoundRectF(r FRect, radius, w float64, c Color) {
	im.fillCoverage(r.InsetF(w+2), c, func(px, py float64) float64 {
		d := roundRectSDF(px, py, r, radius)
		return clampF(w/2+0.5-abs(d), 0, 1)
	})
}

// InsetF 向外扩展 d（d 为负时向内收缩）。
func (r FRect) InsetF(d float64) FRect {
	return FRect{r.X - d, r.Y - d, r.W + 2*d, r.H + 2*d}
}

func roundRectSDF(px, py float64, r FRect, radius float64) float64 {
	cx := r.X + r.W/2
	cy := r.Y + r.H/2
	radius = clampF(radius, 0, minF(r.W, r.H)/2)
	qx := abs(px-cx) - (r.W/2 - radius)
	qy := abs(py-cy) - (r.H/2 - radius)
	mx := maxF(qx, 0)
	my := maxF(qy, 0)
	return sqrt(mx*mx+my*my) + minF(maxF(qx, qy), 0) - radius
}

// fillSDF 在一个包围盒上按有符号距离场做抗锯齿填充。sdf<=0 为内部。
func (im *Image) fillSDF(r FRect, c Color, sdf func(x, y float64) float64) {
	if c.A == 0 {
		return
	}
	im.fillCoverage(r, c, func(x, y float64) float64 {
		return clampF(0.5-sdf(x, y), 0, 1)
	})
}

// fillCoverage 直接以覆盖率函数填充，供描边等已经算好 alpha 的图元使用。
func (im *Image) fillCoverage(r FRect, c Color, cov func(x, y float64) float64) {
	if c.A == 0 {
		return
	}
	clip := im.ClipRect()
	x0 := maxInt(clip.X, int(floor(r.X))-1)
	y0 := maxInt(clip.Y, int(floor(r.Y))-1)
	x1 := mini(clip.Right(), int(ceil(r.Right()))+1)
	y1 := mini(clip.Bottom(), int(ceil(r.Bottom()))+1)
	for y := y0; y < y1; y++ {
		py := float64(y) + 0.5
		for x := x0; x < x1; x++ {
			px := float64(x) + 0.5
			im.blendCoverageAt(x, y, c, cov(px, py))
		}
	}
}

// FillCircle 填充圆形。
func (im *Image) FillCircle(cx, cy, r float64, c Color) {
	if r <= 0 {
		return
	}
	im.fillSDF(FRect{cx - r, cy - r, r * 2, r * 2}, c, func(x, y float64) float64 {
		dx, dy := x-cx, y-cy
		return sqrt(dx*dx+dy*dy) - r
	})
}

// StrokeCircle 画圆环。
func (im *Image) StrokeCircle(cx, cy, r, w float64, c Color) {
	if r <= 0 || w <= 0 {
		return
	}
	im.fillCoverage(FRect{cx - r - w, cy - r - w, 2 * (r + w), 2 * (r + w)}, c, func(x, y float64) float64 {
		dx, dy := x-cx, y-cy
		return clampF(w/2+0.5-abs(sqrt(dx*dx+dy*dy)-r), 0, 1)
	})
}

// FillEllipse 填充椭圆。
func (im *Image) FillEllipse(r FRect, c Color) {
	im.fillSDF(r, c, func(x, y float64) float64 {
		return ellipseSDF(x, y, r)
	})
}

// StrokeEllipse 描边椭圆。
func (im *Image) StrokeEllipse(r FRect, w float64, c Color) {
	im.fillCoverage(r.InsetF(w+1), c, func(x, y float64) float64 {
		return clampF(w/2+0.5-abs(ellipseSDF(x, y, r)), 0, 1)
	})
}

func ellipseSDF(x, y float64, r FRect) float64 {
	cx := r.X + r.W/2
	cy := r.Y + r.H/2
	rx := r.W / 2
	ry := r.H / 2
	if rx <= 0 || ry <= 0 {
		return 1e9
	}
	nx := (x - cx) / rx
	ny := (y - cy) / ry
	return (sqrt(nx*nx+ny*ny) - 1) * minF(rx, ry)
}

// StrokePolyline 用圆头胶囊段绘制折线，天然抗锯齿且连接处无缺口。
func (im *Image) StrokePolyline(pts []Pt, w float64, c Color) {
	if len(pts) == 0 || w <= 0 {
		return
	}
	if len(pts) == 1 {
		im.FillCircle(pts[0].X, pts[0].Y, w/2, c)
		return
	}
	for i := 1; i < len(pts); i++ {
		im.StrokeSegment(pts[i-1], pts[i], w, c)
	}
}

// StrokeSegment 画一段圆头直线。
func (im *Image) StrokeSegment(a, b Pt, w float64, c Color) {
	half := w / 2
	r := FRect{minF(a.X, b.X) - half, minF(a.Y, b.Y) - half,
		abs(a.X-b.X) + w, abs(a.Y-b.Y) + w}
	dx, dy := b.X-a.X, b.Y-a.Y
	l2 := dx*dx + dy*dy
	im.fillCoverage(r.InsetF(1), c, func(x, y float64) float64 {
		var t float64
		if l2 > 0 {
			t = clampF(((x-a.X)*dx+(y-a.Y)*dy)/l2, 0, 1)
		}
		px, py := a.X+dx*t, a.Y+dy*t
		d := sqrt((x-px)*(x-px) + (y-py)*(y-py))
		return clampF(half+0.5-d, 0, 1)
	})
}

// FillPolygon 用 4x4 超采样填充多边形。
func (im *Image) FillPolygon(pts []Pt, c Color) {
	if len(pts) < 3 || c.A == 0 {
		return
	}
	b := BoundsOf(pts, 1)
	clip := im.ClipRect()
	x0 := maxInt(clip.X, int(floor(b.X)))
	y0 := maxInt(clip.Y, int(floor(b.Y)))
	x1 := mini(clip.Right(), int(ceil(b.Right())))
	y1 := mini(clip.Bottom(), int(ceil(b.Bottom())))
	const n = 4
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			hits := 0
			for sy := 0; sy < n; sy++ {
				for sx := 0; sx < n; sx++ {
					px := float64(x) + (float64(sx)+0.5)/n
					py := float64(y) + (float64(sy)+0.5)/n
					if pointInPolygon(px, py, pts) {
						hits++
					}
				}
			}
			if hits > 0 {
				im.blendCoverageAt(x, y, c, float64(hits)/float64(n*n))
			}
		}
	}
}

// FillContours 用非零环绕规则填充多轮廓路径，支持字体图标里的内孔。
// 水平方向按区间做解析覆盖率，垂直方向 4 重采样抗锯齿。
func (im *Image) FillContours(contours [][]Pt, c Color) {
	if len(contours) == 0 || c.A == 0 {
		return
	}
	minX, minY := 0.0, 0.0
	maxX, maxY := 0.0, 0.0
	first := true
	for _, ct := range contours {
		for _, p := range ct {
			if first {
				minX, minY, maxX, maxY = p.X, p.Y, p.X, p.Y
				first = false
				continue
			}
			minX = minF(minX, p.X)
			minY = minF(minY, p.Y)
			maxX = maxF(maxX, p.X)
			maxY = maxF(maxY, p.Y)
		}
	}
	if first {
		return
	}

	clip := im.ClipRect()
	x0 := maxInt(clip.X, int(floor(minX-1)))
	y0 := maxInt(clip.Y, int(floor(minY-1)))
	x1 := mini(clip.Right(), int(ceil(maxX+1)))
	y1 := mini(clip.Bottom(), int(ceil(maxY+1)))
	if x0 >= x1 || y0 >= y1 {
		return
	}

	type edge struct {
		x0, y0, x1, y1 float64
		dir            int
	}
	edges := make([]edge, 0, 256)
	for _, ct := range contours {
		if len(ct) < 2 {
			continue
		}
		prev := ct[len(ct)-1]
		for _, p := range ct {
			if prev.Y != p.Y {
				dir := 1
				if p.Y < prev.Y {
					dir = -1
				}
				edges = append(edges, edge{prev.X, prev.Y, p.X, p.Y, dir})
			}
			prev = p
		}
	}
	if len(edges) == 0 {
		return
	}

	type crossing struct {
		x float64
		d int
	}
	crossings := make([]crossing, 0, len(edges))
	cov := make([]float64, x1-x0)
	const subRows = 4
	for y := y0; y < y1; y++ {
		clear(cov)
		for sy := 0; sy < subRows; sy++ {
			yy := float64(y) + (float64(sy)+0.5)/subRows
			crossings = crossings[:0]
			for _, e := range edges {
				if (e.y0 > yy) != (e.y1 > yy) {
					t := (yy - e.y0) / (e.y1 - e.y0)
					crossings = append(crossings, crossing{e.x0 + t*(e.x1-e.x0), e.dir})
				}
			}
			if len(crossings) == 0 {
				continue
			}
			sort.Slice(crossings, func(i, j int) bool { return crossings[i].x < crossings[j].x })
			wind := 0
			for i := 0; i < len(crossings); {
				xa := crossings[i].x
				for i < len(crossings) && crossings[i].x == xa {
					wind += crossings[i].d
					i++
				}
				if wind == 0 || i >= len(crossings) {
					continue
				}
				xb := crossings[i].x
				if xb < float64(x0) {
					xb = float64(x0)
				}
				if xa > float64(x1) {
					xa = float64(x1)
				}
				if xb <= xa {
					continue
				}
				px := int(floor(xa))
				for ; px < x1 && float64(px) < xb; px++ {
					lo := maxF(float64(px), xa)
					hi := minF(float64(px+1), xb)
					if hi > lo {
						cov[px-x0] += hi - lo
					}
				}
			}
		}
		for i, v := range cov {
			if v > 0 {
				im.blendCoverageAt(x0+i, y, c, v/subRows)
			}
		}
	}
}

func pointInPolygon(x, y float64, pts []Pt) bool {
	inside := false
	j := len(pts) - 1
	for i := 0; i < len(pts); i++ {
		yi, yj := pts[i].Y, pts[j].Y
		if (yi > y) != (yj > y) {
			xi, xj := pts[i].X, pts[j].X
			if x < (xj-xi)*(y-yi)/(yj-yi)+xi {
				inside = !inside
			}
		}
		j = i
	}
	return inside
}

// 阴影：在圆角矩形外画多层半透明扩散，模拟 SnapClick 的柔和投影。
// DropShadow 画一圈柔和的投影。只在面板外侧求值，内部被不透明面板完全遮住。
func (im *Image) DropShadow(r FRect, radius, blur float64, alpha uint8) {
	const layers = 6
	inX0, inY0 := r.X+1, r.Y+1
	inX1, inY1 := r.Right()-1, r.Bottom()-1
	for i := layers; i >= 1; i-- {
		t := float64(i) / float64(layers)
		grow := blur * t
		a := float64(alpha) * (1 - t) * (1 - t) * 0.6
		if a < 1 {
			continue
		}
		rr := FRect{r.X - grow, r.Y - grow + 2, r.W + grow*2, r.H + grow*2}
		rad := radius + grow
		im.fillCoverage(rr, RGBA(0, 0, 0, uint8(a)), func(px, py float64) float64 {
			if px > inX0 && px < inX1 && py > inY0 && py < inY1 {
				return 0
			}
			return clampF(0.5-roundRectSDF(px, py, rr, rad), 0, 1)
		})
	}
}

// Scale 最近邻缩放，用于马赛克块取样与缩略图。
func (im *Image) SampleNearest(x, y float64) Color {
	sx := clampI(int(x), 0, im.W-1)
	sy := clampI(int(y), 0, im.H-1)
	return im.At(sx, sy)
}
