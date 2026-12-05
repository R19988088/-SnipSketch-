package app

import (
	"testing"

	"sketchshot/internal/core"
)

// 网点必须和画笔共用同一条压力链路：
// 落笔/拖动每一段都按网点自己的直径 + 当前压力换笔径，不再借用 a.Width。
func TestToneFollowsPressureAndOwnDiameter(t *testing.T) {
	a := newTestApp(t)
	a.Tool = core.ToolTone
	a.ToneDiameter = 40
	a.Width = 6 // 故意和网点直径不同：旧实现会把每一段都画成 6px
	a.Pressure = true

	a.beginAnnotation(core.Pt{X: 600, Y: 400}, 0.9, true)
	if a.curItem == nil || a.curItem.Tool != core.ToolTone {
		t.Fatal("网点没有建立当前图元")
	}
	first := a.curItem.Widths[0]
	if first <= 1 || first > a.ToneDiameter+0.01 {
		t.Fatalf("重压笔径 %.2f 超出网点直径 0..%.1f", first, a.ToneDiameter)
	}

	a.PointerMove(core.Pt{X: 640, Y: 400}, 0.15, true)
	if len(a.curItem.Points) != len(a.curItem.Widths) {
		t.Fatalf("点与笔径数量不一致: %d vs %d", len(a.curItem.Points), len(a.curItem.Widths))
	}
	if len(a.curItem.Widths) < 2 {
		t.Fatal("网点拖动没有追加节点")
	}
	last := a.curItem.Widths[len(a.curItem.Widths)-1]
	if last >= first {
		t.Fatalf("轻压笔径 %.2f 应小于重压 %.2f", last, first)
	}
	if absF(last-a.Width) < 0.01 {
		t.Fatalf("网点笔径 %.2f 仍等于画笔宽度 %.2f", last, a.Width)
	}
}

// 关掉压感后网点应保持固定直径，不随压力缩成 1px。
func TestToneWithoutPressureKeepsDiameter(t *testing.T) {
	a := newTestApp(t)
	a.Tool = core.ToolTone
	a.ToneDiameter = 36
	a.Pressure = false

	a.beginAnnotation(core.Pt{X: 600, Y: 400}, 0.1, true)
	if got := a.curItem.Widths[0]; absF(got-36) > 0.01 {
		t.Fatalf("压感关闭时网点直径 %.2f，应为 36", got)
	}
	a.PointerMove(core.Pt{X: 640, Y: 400}, 0.1, true)
	for i, w := range a.curItem.Widths {
		if absF(w-36) > 0.01 {
			t.Fatalf("第 %d 个节点直径 %.2f，应为 36", i, w)
		}
	}
}
