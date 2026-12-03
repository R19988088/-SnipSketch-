package app

import (
	"testing"

	"sketchshot/internal/core"
	"sketchshot/internal/ui"
)

// newPopupTestApp 造一个已确认选区、工具条显示的 App。
func newPopupTestApp(t *testing.T) *App {
	t.Helper()
	a := New(core.NewImage(1920, 1080), 0, 0, 96)
	a.Sel = core.Rect{X: 100, Y: 100, W: 800, H: 600}
	a.Mode = ModeEdit
	a.HasSel = true
	a.ShowToolbar = true
	a.UpdateToolbar()
	return a
}

// TestPopupValueMapping 确认直径与画笔不透明度按位置换算，且真的改变状态。
func TestPopupValueMapping(t *testing.T) {
	a := newPopupTestApp(t)

	// 直径：拖到最左 = 1px，最右 = 64px
	a.Toolbar.Popup = ui.PopupWidth
	a.UpdateToolbar()
	row := a.Toolbar.PopupSlider()
	if row.W <= 0 {
		t.Fatalf("popup slider 宽 %d", row.W)
	}
	a.Cursor = core.Pt{X: float64(row.X), Y: float64(row.Y + row.H/2)}
	a.applyPopupValue()
	if a.Width > 1.5 {
		t.Fatalf("拖到最左宽度应为 1，实际 %.2f", a.Width)
	}
	a.Cursor = core.Pt{X: float64(row.X + row.W), Y: float64(row.Y + row.H/2)}
	a.applyPopupValue()
	if a.Width < 63 {
		t.Fatalf("拖到最右宽度应为 64，实际 %.2f", a.Width)
	}

	// 不透明度：最左 5%，最右 100%
	a.Toolbar.Popup = ui.PopupOpacity
	a.UpdateToolbar()
	row = a.Toolbar.PopupSlider()
	a.Cursor = core.Pt{X: float64(row.X), Y: float64(row.Y + row.H/2)}
	a.applyPopupValue()
	if a.Opacity > 0.06 {
		t.Fatalf("不透明度下限应为 0.05，实际 %.2f", a.Opacity)
	}
}

// TestWindowOpacityMenuHit 确认点击第 4 行会把整窗透明度设成 0.4 并回调窗口层。
func TestWindowOpacityMenuHit(t *testing.T) {
	a := newPopupTestApp(t)
	a.WindowOpacity = 1
	var got float64
	a.OnWindowOpacity = func(v float64) { got = v }

	a.Toolbar.Popup = ui.PopupWindowOpacity
	a.UpdateToolbar()
	r := a.Toolbar.PopupRect()
	rowH := 34
	a.Cursor = core.Pt{X: float64(r.X + r.W/2), Y: float64(r.Y + 4 + 3*rowH + rowH/2)}
	a.applyPopupValue()

	if a.WindowOpacity != 0.4 {
		t.Fatalf("WindowOpacity=%.2f，期望 0.4", a.WindowOpacity)
	}
	if got != 0.4 {
		t.Fatalf("OnWindowOpacity 收到 %.2f，期望 0.4", got)
	}
}

// TestLiquifyPopupRows 确认液化两行滑块（强度/硬度）分别映射到对应参数。
func TestLiquifyPopupRows(t *testing.T) {
	a := newPopupTestApp(t)
	a.Tool = core.ToolLiquify
	a.Toolbar.Popup = ui.PopupLiquify
	a.UpdateToolbar()

	a.popupRow = 0
	a.UpdateToolbar()
	row := a.Toolbar.PopupSliderAt(0)
	a.Cursor = core.Pt{X: float64(row.X + row.W), Y: float64(row.Y + row.H/2)}
	a.applyPopupValue()
	if a.LiqStrength < 0.95 {
		t.Fatalf("强度上限应为 1，实际 %.2f", a.LiqStrength)
	}

	a.popupRow = 1
	a.UpdateToolbar()
	row = a.Toolbar.PopupSliderAt(1)
	a.Cursor = core.Pt{X: float64(row.X), Y: float64(row.Y + row.H/2)}
	a.applyPopupValue()
	if a.LiqHardness > 0.05 {
		t.Fatalf("硬度下限应为 0，实际 %.2f", a.LiqHardness)
	}
}

// TestTonePopupRows 确认网点三行滑块（大小/密度/角度）分别映射到对应参数。
func TestTonePopupRows(t *testing.T) {
	a := newPopupTestApp(t)
	a.Tool = core.ToolTone
	a.Toolbar.Popup = ui.PopupTone
	a.UpdateToolbar()

	for _, tc := range []struct {
		row  int
		right bool
		want float64
		low  bool
	}{
		{0, true, 8, false},    // 大小上限 8x
		{1, true, 100, false},  // 密度上限 100
		{2, true, 90, false},   // 角度上限 90°
		{1, false, 0, true},    // 密度下限 0
		{2, false, 0, true},    // 角度下限 0
	} {
		a.popupRow = tc.row
		a.UpdateToolbar()
		row := a.Toolbar.PopupSliderAt(tc.row)
		x := float64(row.X)
		if tc.right {
			x = float64(row.X + row.W)
		}
		a.Cursor = core.Pt{X: x, Y: float64(row.Y + row.H/2)}
		a.applyPopupValue()
		var got float64
		switch tc.row {
		case 0:
			got = a.ToneScale
		case 1:
			got = a.ToneDensity
		case 2:
			got = a.ToneAngle
		}
		if tc.low {
			if got > tc.want+0.5 {
				t.Fatalf("行 %d 下限应为 %.1f，实际 %.2f", tc.row, tc.want, got)
			}
		} else if got < tc.want-0.5 {
			t.Fatalf("行 %d 上限应为 %.1f，实际 %.2f", tc.row, tc.want, got)
		}
	}
}

// TestToneProfileUsesScale 确认网点缩放仍进到绘制参数（内部默认，不受 UI 影响）。
func TestToneProfileUsesScale(t *testing.T) {
	a := newPopupTestApp(t)
	a.Tool = core.ToolTone
	a.ToneScale = 4
	if p := a.toneProfile(); p.Scale != 4 {
		t.Fatalf("toneProfile Scale=%.2f，期望 4", p.Scale)
	}
	a.ToneScale = 0
	if p := a.toneProfile(); p.Scale != 1 {
		t.Fatalf("ToneScale=0 时应回落到 1，实际 %.2f", p.Scale)
	}
}
