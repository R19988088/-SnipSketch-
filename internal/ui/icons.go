package ui

import (
	"sketchshot/internal/core"
)

// 工具条图标全部用矢量几何绘制，不依赖图标字体或位图资源。

func drawToolIcon(im *core.Image, tool core.Tool, cx, cy, size float64, c core.Color) {
	u := size / 20
	lw := 1.7 * u
	switch tool {
	case core.ToolSelect:
		// 四向移动箭头
		arm := 5.2 * u
		im.StrokeSegment(core.Pt{cx - arm, cy}, core.Pt{cx + arm, cy}, lw, c)
		im.StrokeSegment(core.Pt{cx, cy - arm}, core.Pt{cx, cy + arm}, lw, c)
		tri := 2.6 * u
		im.FillPolygon([]core.Pt{{cx + arm + 1.6*u, cy}, {cx + arm - 1.4*u, cy - tri}, {cx + arm - 1.4*u, cy + tri}}, c)
		im.FillPolygon([]core.Pt{{cx - arm - 1.6*u, cy}, {cx - arm + 1.4*u, cy - tri}, {cx - arm + 1.4*u, cy + tri}}, c)
		im.FillPolygon([]core.Pt{{cx, cy - arm - 1.6*u}, {cx - tri, cy - arm + 1.4*u}, {cx + tri, cy - arm + 1.4*u}}, c)
		im.FillPolygon([]core.Pt{{cx, cy + arm + 1.6*u}, {cx - tri, cy + arm - 1.4*u}, {cx + tri, cy + arm - 1.4*u}}, c)

	case core.ToolWatercolor:
		// 水滴笔头 + 湿边
		im.FillPolygon([]core.Pt{
			{cx, cy - 8.2*u},
			{cx + 5.2*u, cy + 1.6*u},
			{cx + 3.2*u, cy + 6.8*u},
			{cx - 3.2*u, cy + 6.8*u},
			{cx - 5.2*u, cy + 1.6*u},
		}, core.RGBA(c.R, c.G, c.B, 150))
		im.StrokeCircle(cx, cy+2.6*u, 3.6*u, lw, core.RGBA(c.R, c.G, c.B, 210))

	case core.ToolFineliner:
		// 细笔尖 + 笔杆
		im.FillPolygon([]core.Pt{{cx, cy + 8.4*u}, {cx - 1.2*u, cy + 2.2*u}, {cx + 1.2*u, cy + 2.2*u}}, c)
		im.StrokeRoundRectF(core.FRect{cx - 1.9*u, cy - 8*u, 3.8 * u, 10.4 * u}, 1.6*u, lw, c)

	case core.ToolRect:
		im.StrokeRoundRectF(core.FRect{cx - 8*u, cy - 6.2*u, 16 * u, 12.4 * u}, 1.6*u, lw, c)

	case core.ToolEllipse:
		im.StrokeEllipse(core.FRect{cx - 8*u, cy - 6.2*u, 16 * u, 12.4 * u}, lw, c)

	case core.ToolArrow:
		a := core.Pt{cx - 7*u, cy + 6*u}
		b := core.Pt{cx + 6.6*u, cy - 6*u}
		im.StrokeSegment(a, b, lw, c)
		dx, dy := b.X-a.X, b.Y-a.Y
		l := 1.0
		if dx != 0 || dy != 0 {
			l = corePtLen(dx, dy)
		}
		ux, uy := dx/l, dy/l
		head := 6.2 * u
		p1 := core.Pt{b.X - head*(ux*0.866-uy*0.5), b.Y - head*(ux*0.5+uy*0.866)}
		p2 := core.Pt{b.X - head*(ux*0.866+uy*0.5), b.Y - head*(-ux*0.5+uy*0.866)}
		im.FillPolygon([]core.Pt{b, p1, p2}, c)

	case core.ToolPen:
		// 扁平画笔：笔杆 + 金属箍 + 宽笔头，对齐 picSSS 工具条的第一枚画笔图标。
		im.StrokeRoundRectF(core.FRect{cx - 1.7*u, cy - 8.8*u, 3.4 * u, 6.2 * u}, 1.2*u, lw, c)
		im.StrokeRoundRectF(core.FRect{cx - 4.8*u, cy - 2.8*u, 9.6 * u, 3.2 * u}, 1.1*u, lw, c)
		im.FillPolygon([]core.Pt{
			{cx - 4.8*u, cy + 0.4*u},
			{cx + 4.8*u, cy + 0.4*u},
			{cx + 3.2*u, cy + 6.8*u},
			{cx - 3.2*u, cy + 6.8*u},
		}, core.RGBA(c.R, c.G, c.B, 120))
		im.StrokePolyline([]core.Pt{
			{cx - 4.8*u, cy + 0.4*u},
			{cx - 3.2*u, cy + 6.8*u},
			{cx + 3.2*u, cy + 6.8*u},
			{cx + 4.8*u, cy + 0.4*u},
		}, lw, c)

	case core.ToolMix:
		// 混合画笔：画笔笔头 + 两团互相渗开的色斑（一眼能和普通画笔区分开）
		im.StrokeRoundRectF(core.FRect{cx - 1.6*u, cy - 8.8*u, 3.2 * u, 5.4 * u}, 1.1*u, lw, c)
		im.StrokeRoundRectF(core.FRect{cx - 4.4*u, cy - 3.4*u, 8.8 * u, 3.0 * u}, 1.1*u, lw, c)
		im.FillPolygon([]core.Pt{
			{cx - 4.4*u, cy - 0.6*u},
			{cx + 4.4*u, cy - 0.6*u},
			{cx + 2.8*u, cy + 2.6*u},
			{cx - 2.8*u, cy + 2.6*u},
		}, core.RGBA(c.R, c.G, c.B, 110))
		im.FillCircle(cx-2.4*u, cy+5.0*u, 2.6*u, core.RGBA(c.R, c.G, c.B, 200))
		im.FillCircle(cx+2.4*u, cy+6.0*u, 2.2*u, core.RGBA(c.R, c.G, c.B, 120))
		im.StrokeCircle(cx+2.4*u, cy+6.0*u, 2.2*u, lw, c)

	case core.ToolPencil:
		// 细铅笔：斜笔杆 + 笔尖 + 浅色橡皮头
		im.StrokeSegment(core.Pt{cx - 4.6*u, cy + 7.4*u}, core.Pt{cx + 4.8*u, cy - 6.8*u}, 4.0*u, core.RGBA(c.R, c.G, c.B, 210))
		im.FillPolygon([]core.Pt{{cx - 6.6*u, cy + 8.4*u}, {cx - 2.8*u, cy + 7.4*u}, {cx - 5.8*u, cy + 4.6*u}}, c)
		im.StrokeSegment(core.Pt{cx + 2.8*u, cy - 8.2*u}, core.Pt{cx + 6.2*u, cy - 4.8*u}, 2.0*u, core.RGBA(c.R, c.G, c.B, 120))

	case core.ToolMarker:
		im.StrokeSegment(core.Pt{cx - 5.6*u, cy + 6.2*u}, core.Pt{cx + 4.2*u, cy - 5.2*u}, 6.6*u, c)
		im.FillPolygon([]core.Pt{{cx - 8.2*u, cy + 8.2*u}, {cx - 4.2*u, cy + 7.8*u}, {cx - 7.0*u, cy + 4.6*u}}, c)

	case core.ToolAirbrush:
		im.StrokeRoundRectF(core.FRect{cx - 8.2*u, cy - 6.8*u, 7.4 * u, 5.4 * u}, 1.6*u, lw, c)
		im.StrokeSegment(core.Pt{cx - 1.4*u, cy - 4.1*u}, core.Pt{cx + 1.6*u, cy - 1.4*u}, lw, c)
		dots := []core.Pt{{1.8, 1.6}, {4.4, 0.4}, {3.0, 4.6}, {6.6, 3.4}, {2.0, 7.2}, {5.6, 6.4}, {7.4, 7.6}}
		for _, d := range dots {
			im.FillCircle(cx+d.X*u, cy+d.Y*u, 1.15*u, c)
		}

	case core.ToolText:
		im.StrokeSegment(core.Pt{cx - 6.4*u, cy - 6.6*u}, core.Pt{cx + 6.4*u, cy - 6.6*u}, lw*1.25, c)
		im.StrokeSegment(core.Pt{cx, cy - 6.6*u}, core.Pt{cx, cy + 7.2*u}, lw*1.25, c)
		im.StrokeSegment(core.Pt{cx - 3.4*u, cy + 7.2*u}, core.Pt{cx + 3.4*u, cy + 7.2*u}, lw, c)

	case core.ToolHighlight:
		im.FillRoundRectF(core.FRect{cx - 7.6*u, cy - 1.4*u, 15.2 * u, 5.6 * u}, 1.4*u, core.RGBA(c.R, c.G, c.B, 120))
		im.StrokeSegment(core.Pt{cx - 5.6*u, cy + 5.6*u}, core.Pt{cx + 1.4*u, cy + 7.6*u}, lw, c)
		im.StrokeRoundRectF(core.FRect{cx - 7.6*u, cy - 1.4*u, 15.2 * u, 5.6 * u}, 1.4*u, 1.1*u, core.RGBA(c.R, c.G, c.B, 190))

	case core.ToolBucket:
		// 油漆桶：倒梯形桶身 + 顶部提手 + 右侧淌下的色块
		im.FillPolygon([]core.Pt{
			{cx - 6.2*u, cy - 3.0*u},
			{cx + 6.2*u, cy - 3.0*u},
			{cx + 3.8*u, cy + 5.2*u},
			{cx - 3.8*u, cy + 5.2*u},
		}, core.RGBA(c.R, c.G, c.B, 70))
		im.StrokePolyline([]core.Pt{
			{cx - 6.2*u, cy - 3.0*u},
			{cx + 6.2*u, cy - 3.0*u},
			{cx + 3.8*u, cy + 5.2*u},
			{cx - 3.8*u, cy + 5.2*u},
			{cx - 6.2*u, cy - 3.0*u},
		}, lw, c)
		im.StrokePolyline([]core.Pt{
			{cx - 5.2*u, cy - 3.0*u},
			{cx - 3.8*u, cy - 6.8*u},
			{cx, cy - 7.8*u},
			{cx + 3.8*u, cy - 6.8*u},
			{cx + 5.2*u, cy - 3.0*u},
		}, lw*0.85, c)
		im.FillCircle(cx+7.6*u, cy+4.2*u, 2.2*u, core.RGBA(c.R, c.G, c.B, 200))

	case core.ToolLiquify:
		// 液化：一滴水，和 picSSS 的液化图标一致
		drop := []core.Pt{
			{cx, cy - 8.6*u},
			{cx + 4.2*u, cy - 1.8*u},
			{cx + 4.6*u, cy + 3.6*u},
			{cx + 1.6*u, cy + 7.4*u},
			{cx - 1.6*u, cy + 7.4*u},
			{cx - 4.6*u, cy + 3.6*u},
			{cx - 4.2*u, cy - 1.8*u},
		}
		im.FillPolygon(drop, core.RGBA(c.R, c.G, c.B, 55))
		im.StrokePolyline(append(drop, drop[0]), lw, c)
		im.StrokeSegment(core.Pt{cx - 1.8*u, cy + 1.0*u}, core.Pt{cx - 1.2*u, cy + 4.2*u}, lw*0.8, core.RGBA(c.R, c.G, c.B, 150))

	case core.ToolTone:
		// 网点：外圈 + 2×2 点，和 picSSS 网点按钮同构
		im.StrokeCircle(cx, cy, 8.0*u, lw, c)
		pitch := 4.4 * u
		for gy := -1; gy <= 1; gy += 2 {
			for gx := -1; gx <= 1; gx += 2 {
				ox := float64(gx) * pitch / 2
				oy := float64(gy) * pitch / 2
				px := cx + ox*0.7071068 - oy*0.7071068
				py := cy + ox*0.7071068 + oy*0.7071068
				im.FillCircle(px, py, 1.35*u, c)
			}
		}

	case core.ToolMosaic:
		cell := 4.4 * u
		gap := 1.2 * u
		for gy := 0; gy < 2; gy++ {
			for gx := 0; gx < 2; gx++ {
				x := cx - (cell*2+gap)/2 + float64(gx)*(cell+gap)
				y := cy - (cell*2+gap)/2 + float64(gy)*(cell+gap)
				im.FillRectF(core.FRect{x, y, cell, cell}, core.RGBA(c.R, c.G, c.B, uint8(110+60*gx)))
			}
		}

	case core.ToolNumber:
		im.StrokeCircle(cx, cy, 7.8*u, lw, c)
		im.StrokeSegment(core.Pt{cx - 1.6*u, cy - 3.2*u}, core.Pt{cx + 0.6*u, cy - 4.6*u}, lw, c)
		im.StrokeSegment(core.Pt{cx + 0.6*u, cy - 4.6*u}, core.Pt{cx + 0.6*u, cy + 4.4*u}, lw, c)
		im.StrokeSegment(core.Pt{cx - 2.2*u, cy + 4.4*u}, core.Pt{cx + 3.4*u, cy + 4.4*u}, lw, c)

	case core.ToolEraser:
		// 橡皮：只画外轮廓 + 很浅的透明面，避免图标比 picSSS 更“实”。
		poly := []core.Pt{
			{cx - 6.4*u, cy + 3.2*u},
			{cx - 1.2*u, cy - 6.4*u},
			{cx + 6.6*u, cy - 1.6*u},
			{cx + 1.6*u, cy + 6.8*u},
		}
		im.FillPolygon(poly, core.RGBA(c.R, c.G, c.B, 55))
		im.StrokePolyline(append(poly, poly[0]), lw, c)
		im.StrokeSegment(core.Pt{cx - 4.2*u, cy + 3.2*u}, core.Pt{cx + 3.6*u, cy - 0.6*u}, lw*0.8, core.RGBA(c.R, c.G, c.B, 150))
	}
}

func corePtLen(x, y float64) float64 {
	if x < 0 {
		x = -x
	}
	if y < 0 {
		y = -y
	}
	return sqrtf(x*x + y*y)
}

func sqrtf(v float64) float64 {
	if v <= 0 {
		return 0
	}
	// 牛顿迭代足够精确，避免额外导入 math。
	g := v
	for i := 0; i < 8; i++ {
		g = (g + v/g) / 2
	}
	return g
}

func drawActionIcon(im *core.Image, kind HitKind, cx, cy, size float64, c core.Color, st ViewState) {
	u := size / 20
	lw := 1.8 * u
	switch kind {
	case HitUndo, HitRedo:
		dir := 1.0
		if kind == HitRedo {
			dir = -1
		}
		// 弯钩 + 箭头
		pts := []core.Pt{}
		n := 14
		for i := 0; i <= n; i++ {
			t := float64(i) / float64(n)
			ang := 3.1415926 * (0.85 - 1.05*t)
			pts = append(pts, core.Pt{cx + dir*(2.0*u+6.6*u*(1-t))*0.72, cy - 4.0*u + 7.2*u*t - 3.0*u*(1-t)})
			_ = ang
		}
		// 用更直观的两段折线：上弧 + 回到中心
		im.StrokePolyline([]core.Pt{
			{cx + dir*1.0*u, cy + 5.2*u},
			{cx + dir*-4.6*u, cy + 5.2*u},
			{cx + dir*-4.6*u, cy - 1.4*u},
			{cx + dir*2.2*u, cy - 1.4*u},
			{cx + dir*4.6*u, cy - 3.6*u},
		}, lw, c)
		im.FillPolygon([]core.Pt{
			{cx + dir*6.4*u, cy - 6.0*u},
			{cx + dir*3.4*u, cy - 6.6*u},
			{cx + dir*3.6*u, cy - 2.4*u},
		}, c)
	case HitCopy:
		im.StrokeRoundRectF(core.FRect{cx - 7.4*u, cy - 5.2*u, 10.4 * u, 11.6 * u}, 1.6*u, lw, c)
		im.StrokeRoundRectF(core.FRect{cx - 3.4*u, cy - 7.2*u, 10.4 * u, 11.6 * u}, 1.6*u, lw*0.8, core.RGBA(c.R, c.G, c.B, 150))
	case HitSave:
		im.StrokeSegment(core.Pt{cx, cy - 7.2*u}, core.Pt{cx, cy + 2.6*u}, lw, c)
		im.FillPolygon([]core.Pt{{cx, cy + 6.2*u}, {cx - 3.4*u, cy + 1.2*u}, {cx + 3.4*u, cy + 1.2*u}}, c)
		im.StrokeSegment(core.Pt{cx - 5.4*u, cy + 7.4*u}, core.Pt{cx + 5.4*u, cy + 7.4*u}, lw, c)
	case HitPin:
		im.FillCircle(cx, cy-3.2*u, 4.4*u, core.RGBA(c.R, c.G, c.B, 150))
		im.StrokeSegment(core.Pt{cx, cy + 1.0*u}, core.Pt{cx, cy + 7.0*u}, lw, c)
	case HitClear:
		// 垃圾桶：桶身 + 盖子 + 提手
		im.StrokeSegment(core.Pt{cx - 5.6*u, cy - 4.6*u}, core.Pt{cx + 5.6*u, cy - 4.6*u}, lw, c)
		im.StrokeSegment(core.Pt{cx - 2.2*u, cy - 7.0*u}, core.Pt{cx + 2.2*u, cy - 7.0*u}, lw, c)
		im.StrokePolyline([]core.Pt{
			{cx - 4.6*u, cy - 3.0*u},
			{cx - 3.4*u, cy + 7.0*u},
			{cx + 3.4*u, cy + 7.0*u},
			{cx + 4.6*u, cy - 3.0*u},
		}, lw, c)
		im.StrokeSegment(core.Pt{cx, cy - 1.0*u}, core.Pt{cx, cy + 4.8*u}, lw*0.8, c)
	case HitCancel:
		im.StrokeSegment(core.Pt{cx - 5.6*u, cy - 5.6*u}, core.Pt{cx + 5.6*u, cy + 5.6*u}, lw*1.2, c)
		im.StrokeSegment(core.Pt{cx + 5.6*u, cy - 5.6*u}, core.Pt{cx - 5.6*u, cy + 5.6*u}, lw*1.2, c)
	}
}

func drawPaletteIcon(im *core.Image, cx, cy, size float64, c core.Color) {
	u := size / 20
	im.StrokeCircle(cx, cy, 8*u, 1.6*u, c)
	dots := []core.Pt{{-3.6, -3.8}, {2.0, -4.6}, {4.4, 0.6}, {-1.6, 4.2}}
	for _, d := range dots {
		im.FillCircle(cx+d.X*u, cy+d.Y*u, 1.7*u, c)
	}
}
