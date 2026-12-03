package app

import (
	"testing"

	"sketchshot/internal/core"
)

// TestDrawStrokeTouchesLayer 确认在选区内按下并移动，标注层真的被涂上像素。
// 这是"画不出"的最直接回归：指针路径 → 画笔 → 图层。
func TestDrawStrokeTouchesLayer(t *testing.T) {
	a := newPopupTestApp(t)
	a.Tool = core.ToolPen
	a.Width = 12
	a.Color = core.RGB(0, 0, 0)
	a.Layer = core.NewImage(a.Sel.W, a.Sel.H)

	a.PointerDown(core.Pt{X: 300, Y: 300}, 0.8, true)
	if a.curItem == nil {
		t.Fatal("按下后没有开始笔迹")
	}
	for i := 1; i <= 10; i++ {
		a.PointerMove(core.Pt{X: 300 + float64(i)*20, Y: 300 + float64(i)*10}, 0.8, true)
	}
	a.PointerUp(core.Pt{X: 500, Y: 400}, 0.1, true)

	if len(a.Items) == 0 {
		t.Fatal("抬笔后没有图元")
	}
	// 笔迹是选区局部坐标：屏幕 (300,300) → 局部 (200,200)，到 (400,300)
	n, maxA := 0, uint8(0)
	for y := 185; y < 315; y++ {
		for x := 185; x < 415; x++ {
			if v := a.Layer.At(x, y).A; v != 0 {
				n++
				if v > maxA {
					maxA = v
				}
			}
		}
	}
	if n < 500 {
		t.Fatalf("标注层只有 %d 个不透明像素，笔迹没落层", n)
	}
	// 黑笔必须是实色：旧设置里残留 opacity 0.24 时这里只有 60 左右的 alpha
	if maxA < 240 {
		t.Fatalf("笔迹最大 alpha 只有 %d，颜色是半透明的", maxA)
	}
}
