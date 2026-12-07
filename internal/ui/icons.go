package ui

import (
	"sketchshot/internal/core"
)

// 工具条图标直接取自 picSSS 使用的 MaterialIcons-Regular.otf（见 materialicons.go），
// 不再手绘近似。只有字体里没有对应语义的小图（液化模式、笔头形状、网屏图样）仍用矢量几何。

// glyphByName 返回内置的 Material 字形，或从 picSSS 参考图提取的轮廓。
func glyphByName(name string) [][]glyphPt {
	if g, ok := materialGlyphs[name]; ok {
		return g
	}
	return refGlyphs[name]
}

// drawGlyph 把一个 Material 图标字形画到 (cx,cy)，size 是图标外框边长（逻辑像素）。
func drawGlyph(im *core.Image, name string, cx, cy, size float64, c core.Color) {
	glyph := glyphByName(name)
	if len(glyph) == 0 || size <= 0 {
		return
	}
	s := size / 24
	contours := make([][]core.Pt, len(glyph))
	for i, ct := range glyph {
		pts := make([]core.Pt, len(ct))
		for j, p := range ct {
			pts[j] = core.Pt{X: cx + (p.X-12)*s, Y: cy + (p.Y-12)*s}
		}
		contours[i] = pts
	}
	im.FillContours(contours, c)
}

// toolGlyphName 返回工具对应的 Material 图标名；没有对应图标的工具返回空串。
func toolGlyphName(t core.Tool) string {
	switch t {
	case core.ToolSelect:
		return "open_with_outlined"
	case core.ToolEraser:
		return "picsss_eraser"
	case core.ToolPen:
		return "picsss_brush"
	case core.ToolMix:
		return "invert_colors_outlined"
	case core.ToolPencil:
		return "edit_outlined"
	case core.ToolTone:
		return "blur_circular_outlined"
	case core.ToolBucket:
		return "format_color_fill_outlined"
	case core.ToolLiquify:
		return "water_drop_outlined"
	}
	return ""
}

func drawToolIcon(im *core.Image, tool core.Tool, cx, cy, size float64, c core.Color) {
	if name := toolGlyphName(tool); name != "" {
		drawGlyph(im, name, cx, cy, size, c)
		return
	}
	u := size / 20
	lw := 1.7 * u
	switch tool {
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
	_ = st
	switch kind {
	case HitUndo:
		drawGlyph(im, "undo_outlined", cx, cy, size, c)
	case HitRedo:
		drawGlyph(im, "redo_outlined", cx, cy, size, c)
	case HitCopy:
		drawGlyph(im, "content_copy_outlined", cx, cy, size, c)
	case HitSave:
		drawGlyph(im, "save_alt_outlined", cx, cy, size, c)
	case HitPin:
		drawGlyph(im, "push_pin_outlined", cx, cy, size, c)
	case HitClear:
		drawGlyph(im, "delete_outline_outlined", cx, cy, size, c)
	case HitCancel:
		drawGlyph(im, "close_outlined", cx, cy, size, c)
	}
}

func drawPaletteIcon(im *core.Image, cx, cy, size float64, c core.Color) {
	drawGlyph(im, "palette_outlined", cx, cy, size, c)
}
