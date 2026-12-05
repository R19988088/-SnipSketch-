package app

import (
	"testing"

	"sketchshot/internal/core"
)

// 橡皮是画笔：下笔后沿整条路径连续擦掉标注层颜色和网点层墨点，
// 不是按点命中后删掉整条 Item。拖动中间必须继续擦，而不是只记第一颗点。
func TestEraserErasesBothLayersAlongPath(t *testing.T) {
	a := newTestApp(t)
	a.Tool = core.ToolEraser
	a.Width = 20
	a.Pressure = false
	a.Layer.Set(100, 100, core.RGBA(0, 0, 0, 255))
	a.Tone.Set(200, 200, core.RGBA(0, 0, 0, 255))
	itemsBefore := len(a.Items)

	px := func(x, y int) core.Pt {
		return core.Pt{X: float64(a.Sel.X + x), Y: float64(a.Sel.Y + y)}
	}
	a.beginAnnotation(px(100, 100), 1, false)
	a.PointerMove(px(200, 200), 1, false)

	if got := a.Layer.At(100, 100).A; got != 0 {
		t.Fatalf("橡皮按下处标注层 alpha=%d，应被擦掉", got)
	}
	if got := a.Tone.At(200, 200).A; got != 0 {
		t.Fatalf("橡皮拖动终点网点层 alpha=%d，应被擦掉", got)
	}
	if got := a.Layer.At(150, 150).A; got != 0 {
		t.Fatalf("橡皮路径中点标注层 alpha=%d，应被连续擦掉", got)
	}
	if len(a.Items) != itemsBefore {
		t.Fatalf("橡皮不应被记录成新的 Item：%d -> %d", itemsBefore, len(a.Items))
	}

	a.PointerUp(px(200, 200), 1, false)
	if a.curItem != nil {
		t.Fatal("橡皮抬笔后 curItem 应清掉")
	}
}
