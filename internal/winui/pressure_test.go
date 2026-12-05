package winui

import (
	"testing"
	"time"
)

// 鼠标绘制一律 100% 压力，不能沿用笔在 WinTab 里留下的上一包压力。
func TestMousePressureIsAlwaysFull(t *testing.T) {
	w := Window{
		wtCtx:      1,
		wtAt:       time.Now(),
		wtDown:     true,
		wtPressure: 0.2,
		penHas:     true,
		penLast:    0.2,
		strokeOn:   true,
	}
	p, src := w.penPressure(false, 1, false)
	if p != 1 {
		t.Fatalf("鼠标压力应为 1，得到 %v（来源 %s）", p, src)
	}
	if src != "鼠标" {
		t.Fatalf("鼠标压力来源应为鼠标，得到 %q", src)
	}
}

// 数位板每次按下的第一针固定 0.01，移动阶段仍用真实压力。
func TestPenFirstDabPressure(t *testing.T) {
	if p := firstDabPressure(true, wmPointerDown, 0.9); p != penFirstDabPressure {
		t.Fatalf("笔按下第一针应为 %.2f，得到 %v", penFirstDabPressure, p)
	}
	if p := firstDabPressure(true, wmPointerUpdate, 0.9); p != 0.9 {
		t.Fatalf("笔移动阶段应保留真实压力，得到 %v", p)
	}
	if p := firstDabPressure(false, wmPointerDown, 0.9); p != 1 {
		t.Fatalf("鼠标按下不应套用笔的第一针压力，得到 %v", p)
	}
}

// 输入类型必须以 PointerType 为准：有的驱动在鼠标上也让
// GetPointerPenInfo 返回成功，旧逻辑会把鼠标当笔，结果鼠标笔径变成 1px。
func TestPointerIsPenUsesPointerType(t *testing.T) {
	if pointerIsPen(pointerTypeMouse, true) {
		t.Fatal("鼠标不能因为 penInfo 成功就被当成笔")
	}
	if !pointerIsPen(pointerTypePen, false) {
		t.Fatal("PointerType 是笔时，即使首帧 penInfo 失败也必须按笔处理")
	}
	if pointerIsPen(pointerTypeTouch, true) {
		t.Fatal("触摸不能当成笔")
	}
	if !pointerIsPen(0, true) {
		t.Fatal("PointerType 未知时应回退到 penInfo")
	}
}
