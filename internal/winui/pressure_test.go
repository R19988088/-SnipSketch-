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

// 笔被驱动报成 PT_MOUSE 时，只能靠 WinTab 带压按下包认回来。
func TestWintabPenContact(t *testing.T) {
	w := Window{wtCtx: 1, wtAt: time.Now(), wtDown: true, wtPressure: 0.3}
	if !w.wintabPenContact() {
		t.Fatal("WinTab 带压按下包应识别为笔")
	}
	w.wtDown = false
	if w.wintabPenContact() {
		t.Fatal("WinTab 悬停/鼠标包不能识别为笔")
	}
}

// 鼠标按下要切断上一支笔的取压状态，否则再换回数位板会把旧笔压带进新笔画。
func TestMouseContactResetsPenPressure(t *testing.T) {
	w := Window{
		wtCtx:      1,
		wtAt:       time.Now(),
		wtDown:     true,
		wtPressure: 0.2,
		wtSeenDown: true,
		penHas:     true,
		penLast:    0.2,
	}
	w.resetPenPressureForMouse()
	if w.wtDown || w.wtPressure != 0 || w.wtSeenDown || w.penHas || w.penLast != 0 {
		t.Fatalf("鼠标按下后仍残留笔压状态: down=%v pressure=%v seen=%v has=%v last=%v",
			w.wtDown, w.wtPressure, w.wtSeenDown, w.penHas, w.penLast)
	}
	if !w.wtAt.IsZero() {
		t.Fatal("鼠标按下后应让 WT 采样时间失效，逼下一支笔重新取包")
	}
}

// 每一笔按下都要清掉上一笔的取压缓存，否则第二笔第一帧断流时会沿用旧压力。
func TestNewStrokeResetsPreviousPressure(t *testing.T) {
	w := Window{
		wtCtx:      1,
		wtAt:       time.Now(),
		wtDown:     true,
		wtPressure: 0.8,
		wtSeenDown: true,
		penHas:     true,
		penLast:    0.8,
	}
	w.resetPenPressureForNewStroke()
	if w.wtDown || w.wtPressure != 0 || w.penHas || w.penLast != 0 {
		t.Fatalf("新笔画仍留下上一笔压力: down=%v pressure=%v has=%v last=%v",
			w.wtDown, w.wtPressure, w.penHas, w.penLast)
	}
	if !w.wtAt.IsZero() {
		t.Fatal("新笔画应让旧的 WT 采样时间失效")
	}
}

// WinTab 这一帧没有有效按下包时，当前 Pointer 事件的 Ink 压力必须优先，
// 不能被上一支笔的 wtSeenDown/保持压力顶掉。
func TestPenPrefersCurrentInkOverStaleWT(t *testing.T) {
	w := Window{
		wtCtx:      1,
		wtAt:       time.Now(),
		wtDown:     false,
		wtPressure: 0,
		wtSeenDown: true,
		penHas:     true,
		penLast:    0.2,
	}
	p, src := w.penPressure(true, 0.63, true)
	if p != 0.63 || src != "Ink" {
		t.Fatalf("切回数位板时应使用当前 Ink 压力 0.63，得到 %v（来源 %s）", p, src)
	}
}
