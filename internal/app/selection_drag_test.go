package app

import (
	"testing"

	"sketchshot/internal/core"
)

// 选区拖大时，新露出的内部区域必须从冻结的 Screen 重画，不能只补边框。
func TestSelectionDragExpansionRepaintsInterior(t *testing.T) {
	a := newTestApp(t)
	a.Mode = ModeSelect
	a.Sel = core.Rect{}
	a.Dragging = true
	a.DragFrom = core.Pt{X: 100, Y: 100}
	a.DragTo = core.Pt{X: 260, Y: 220}
	a.dirtyRects = nil

	old := normalizeRect(a.DragFrom, a.DragTo)
	a.DragTo = core.Pt{X: 700, Y: 500}
	nw := normalizeRect(a.DragFrom, a.DragTo)
	a.invalidateSelectionDrag(old, nw)
	a.Commit()

	// 这个点只在扩大后才进入选区，必须显示 Screen 原像素而不是压暗的 Base。
	p := core.Pt{X: 600, Y: 430}
	got := a.Out.At(int(p.X), int(p.Y))
	want := a.Screen.At(int(p.X), int(p.Y))
	if got != want {
		t.Fatalf("扩选内部没有重画: got=%#v want=%#v", got, want)
	}
}
