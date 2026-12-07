package app

import (
	"testing"

	"sketchshot/internal/core"
)

// 左上手把按下后拖动整条面板，松手后切工具仍保持用户放的位置。
func TestToolbarHandleDragMovesPanel(t *testing.T) {
	a := newTestApp(t)
	b := a.Toolbar.Bounds
	h := a.Toolbar.HandleRect()
	if h.Empty() {
		t.Fatal("工具条没有手把")
	}
	start := core.Pt{X: float64(h.X + h.W/2), Y: float64(h.Y + h.H/2)}
	a.PointerDown(start, 1, false)
	if !a.tbDrag {
		t.Fatal("按在手把上没有进入拖动")
	}
	target := core.Pt{X: start.X - 120, Y: start.Y + 60}
	a.PointerMove(target, 1, false)
	if !a.tbManual {
		t.Fatal("拖动后没有记住手动位置")
	}
	movedX, movedY := a.Toolbar.Bounds.X, a.Toolbar.Bounds.Y
	if movedX == b.X && movedY == b.Y {
		t.Fatalf("面板没有移动：%v", a.Toolbar.Bounds)
	}
	a.PointerUp(target, 1, false)
	if a.tbDrag {
		t.Fatal("松手后仍在拖动")
	}

	a.Tool = core.ToolEraser
	a.UpdateToolbar()
	if a.Toolbar.Bounds.X != movedX || a.Toolbar.Bounds.Y != movedY {
		t.Fatalf("切工具后面板跳回 (%d,%d)，期望 (%d,%d)",
			a.Toolbar.Bounds.X, a.Toolbar.Bounds.Y, movedX, movedY)
	}
}
