package app

import (
	"testing"

	"sketchshot/internal/core"
	"sketchshot/internal/ui"
)

// 色板点击必须真的改变下一个笔迹的颜色，而不只是画在工具条上。
func TestColorSwatchChangesBrushColor(t *testing.T) {
	a := newTestApp(t)
	a.Tool = core.ToolPen
	a.ShowToolbar = true
	a.Color = core.Palette[0]
	a.Toolbar.Layout(0, 0, a.View())

	red := core.Palette[2]
	a.clickToolbar(ui.Hit{Kind: ui.HitColor, Color: red}, core.Pt{})
	if a.Color != red {
		t.Fatalf("点色板后颜色未改变: got %v want %v", a.Color, red)
	}
}
