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

// TestPopupValueMapping 确认三个弹出滑块按位置换算参数，且真的改变状态。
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

	// 网点细节：0.1x..8x
	a.Tool = core.ToolTone
	a.Toolbar.Popup = ui.PopupDetail
	a.UpdateToolbar()
	row = a.Toolbar.PopupSlider()
	a.Cursor = core.Pt{X: float64(row.X + row.W/2), Y: float64(row.Y + row.H/2)}
	a.applyPopupValue()
	if a.ToneScale < 3.5 || a.ToneScale > 4.5 {
		t.Fatalf("中点网点缩放应在 4 附近，实际 %.2f", a.ToneScale)
	}

	// 液化细节：0..1
	a.Tool = core.ToolLiquify
	a.Toolbar.Popup = ui.PopupDetail
	a.UpdateToolbar()
	row = a.Toolbar.PopupSlider()
	a.Cursor = core.Pt{X: float64(row.X + row.W), Y: float64(row.Y + row.H/2)}
	a.applyPopupValue()
	if a.LiqHardness < 0.99 {
		t.Fatalf("液化硬度上限应为 1，实际 %.2f", a.LiqHardness)
	}
}

// TestPopupFollowsColorAndTool 确认网点跟随当前颜色、液化硬度进到位移场调用。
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
