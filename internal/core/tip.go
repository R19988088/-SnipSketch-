package core

import "math"

// TipShape 是笔头的形状：基础画笔（普通画笔）支持两种。
type TipShape int

const (
	TipRound    TipShape = iota // 默认圆形笔头
	TipTriangle                 // 三角笔头（顶点朝下，和参考图一致）
)

// tipName 只是给调试/日志用的名字。
func (t TipShape) String() string {
	if t == TipTriangle {
		return "triangle"
	}
	return "round"
}

// triangleCoverage 返回三角笔头在 (dx,dy) 处的覆盖（0..1），soft 是边缘羽化宽度。
// 三角形顶点 (0,r)，底边两角 (-0.9r,-0.6r)、(0.9r,-0.6r)：高度 1.6r、底宽 1.8r，
// 面积和同半径的圆接近，运笔时不会突然变细。
func triangleCoverage(dx, dy, r, soft float64) float64 {
	return newTriStamp(r).cover(dx, dy, soft)
}

// triStamp 是三角笔头一颗章预计算好的三条边（单位内法线 + 偏移）。
// 500px 的笔一颗章要算 25 万像素，每条边现算 sqrt 太贵，按章算一次就够。
type triStamp struct {
	nx, ny, off [3]float64
}

// newTriStamp 是顶点朝下的三角，供覆盖率单测和没有方向时使用。
func newTriStamp(r float64) triStamp {
	return newTriStampDir(r, 0, 1)
}

// newTriStampDir 把三角摆到这一段的方向 (dx,dy)（单位向量）。
// 三角只是一个沿路径移动的图形：每段都按该段方向摆正，起点和终点都落章，
// 折点两侧自然叠住；这里不判断转角，也不补任何接头。
func newTriStampDir(r, dx, dy float64) triStamp {
	var t triStamp
	if r <= 0 {
		return t
	}
	// 局部 +Y 是顶点方向，局部 +X 是右手方向；映射到世界坐标。
	ax, ay := r*dx, r*dy
	bx, by := -0.6*r*dx-0.9*r*dy, 0.9*r*dx-0.6*r*dy
	cx, cy := -0.6*r*dx+0.9*r*dy, -0.9*r*dx-0.6*r*dy
	edges := [3][2]float64{{bx - ax, by - ay}, {cx - bx, cy - by}, {ax - cx, ay - cy}}
	px := [3]float64{ax, bx, cx}
	py := [3]float64{ay, by, cy}
	for i, e := range edges {
		nx, ny := -e[1], e[0]
		l := math.Hypot(nx, ny)
		if l <= 1e-12 {
			nx, ny, l = 0, 0, 1
		}
		t.nx[i] = nx / l
		t.ny[i] = ny / l
		t.off[i] = (px[i]*t.nx[i] + py[i]*t.ny[i])
	}
	return t
}

// cover 是 (dx,dy) 相对笔心的覆盖率：取三条边有向距离的最小值再羽化。
func (t triStamp) cover(dx, dy, soft float64) float64 {
	if soft < 0.5 {
		soft = 0.5
	}
	d := dx*t.nx[0] + dy*t.ny[0] - t.off[0]
	if v := dx*t.nx[1] + dy*t.ny[1] - t.off[1]; v < d {
		d = v
	}
	if v := dx*t.nx[2] + dy*t.ny[2] - t.off[2]; v < d {
		d = v
	}
	if d <= 0 {
		return 0
	}
	return clampF(d/soft, 0, 1)
}

// TipTrianglePoints 返回三角笔头的三个顶点（闭环，最后一点回到起点），
// 光标预览和覆盖率用的是同一套几何。
func TipTrianglePoints(c Pt, r float64) []Pt {
	ax, ay := c.X, c.Y+r
	bx, by := c.X-0.9*r, c.Y-0.6*r
	cx, cy := c.X+0.9*r, c.Y-0.6*r
	return []Pt{{ax, ay}, {bx, by}, {cx, cy}, {ax, ay}}
}
