package app

import (
	"path/filepath"
	"testing"

	"sketchshot/internal/core"
	"sketchshot/internal/ui"
)

// newPopupTestApp 造一个已确认选区、工具条显示的 App。
func newPopupTestApp(t *testing.T) *App {
	t.Helper()
	// 每个测试用自己的临时设置文件，别把拖出来的值写进 %APPDATA%
	t.Setenv("SKETCHSHOT_SETTINGS", filepath.Join(t.TempDir(), "settings.json"))
	a := New(core.NewImage(1920, 1080), 0, 0, 96)
	a.Sel = core.Rect{X: 100, Y: 100, W: 800, H: 600}
	a.Mode = ModeEdit
	a.HasSel = true
	a.ShowToolbar = true
	a.Layer = core.NewImage(a.Sel.W, a.Sel.H)
	a.Src = a.Screen.SubImage(a.Sel)
	a.UpdateToolbar()
	return a
}

// scrubRect 找工具条上某个内联数值的命中矩形。
func scrubRect(a *App, key ui.ParamKey) core.Rect {
	for _, b := range a.Toolbar.Buttons {
		if b.Hit.Kind == ui.HitScrub && b.Hit.Key == key {
			return b.Rect
		}
	}
	return core.Rect{}
}

// TestScrubWidthDrag 确认画笔直径可以直接在工具条上左右拖，每 4px 走 0.1。
func TestScrubWidthDrag(t *testing.T) {
	a := newPopupTestApp(t)
	a.Tool = core.ToolPen
	a.UpdateToolbar()
	r := scrubRect(a, ui.ParamWidth)
	if r.W <= 0 {
		t.Fatalf("画笔直径命中区为空")
	}
	start := a.Width
	mid := core.Pt{X: float64(r.X + r.W/2), Y: float64(r.Y + r.H/2)}
	a.PointerDown(mid, 1, true)
	if a.scrubKey != ui.ParamWidth {
		t.Fatalf("按下没有进入直径拖动: %v", a.scrubKey)
	}
	a.PointerMove(core.Pt{X: mid.X + 40, Y: mid.Y}, 1, true)
	a.PointerUp(core.Pt{X: mid.X + 40, Y: mid.Y}, 1, true)
	if got := a.Width - start; got < 9.9 || got > 10.1 {
		t.Fatalf("右拖 40px 直径应 +10（整数步长），实际 %+.2f", got)
	}
}

// TestScrubToneDiameterAndScale 确认网点两段数值分别绑定尺寸与比例。
func TestScrubToneDiameterAndScale(t *testing.T) {
	a := newPopupTestApp(t)
	a.Tool = core.ToolTone
	a.ToneDiameter, a.ToneScale = 24, 1
	a.UpdateToolbar()
	r := scrubRect(a, ui.ParamToneDiameter)
	mid := core.Pt{X: float64(r.X + r.W/2), Y: float64(r.Y + r.H/2)}
	a.PointerDown(mid, 1, true)
	a.PointerMove(core.Pt{X: mid.X + 40, Y: mid.Y}, 1, true)
	a.PointerUp(core.Pt{X: mid.X + 40, Y: mid.Y}, 1, true)
	if a.ToneDiameter < 33.9 || a.ToneDiameter > 34.1 {
		t.Fatalf("网点尺寸 +10 期望 34，实际 %.2f", a.ToneDiameter)
	}

	r = scrubRect(a, ui.ParamToneScale)
	mid = core.Pt{X: float64(r.X + r.W/2), Y: float64(r.Y + r.H/2)}
	a.PointerDown(mid, 1, true)
	a.PointerMove(core.Pt{X: mid.X - 40, Y: mid.Y}, 1, true)
	a.PointerUp(core.Pt{X: mid.X - 40, Y: mid.Y}, 1, true)
	if a.ToneScale < 0.49 || a.ToneScale > 0.51 {
		t.Fatalf("网点比例 -10 步（每步 0.05）期望 0.50，实际 %.2f", a.ToneScale)
	}
}

// TestLiquifyModeAndDiameter 确认液化三个模式按钮与独立笔径。
func TestLiquifyModeAndDiameter(t *testing.T) {
	a := newPopupTestApp(t)
	a.Tool = core.ToolLiquify
	a.LiquifyDiameter, a.LiquifyMode = 120, 0
	a.UpdateToolbar()
	if a.LiquifyDiameter != 120 {
		t.Fatalf("液化默认笔径应为 120，实际 %.0f", a.LiquifyDiameter)
	}
	// 点第二个模式按钮 = 膨胀
	var modeRect core.Rect
	for _, b := range a.Toolbar.Buttons {
		if b.Hit.Kind == ui.HitLiqMode && b.Hit.Row == 1 {
			modeRect = b.Rect
		}
	}
	if modeRect.W <= 0 {
		t.Fatal("找不到膨胀模式按钮")
	}
	a.PointerDown(core.Pt{X: float64(modeRect.X + modeRect.W/2), Y: float64(modeRect.Y + modeRect.H/2)}, 1, true)
	a.PointerUp(core.Pt{X: float64(modeRect.X + modeRect.W/2), Y: float64(modeRect.Y + modeRect.H/2)}, 1, true)
	if a.LiquifyMode != 1 {
		t.Fatalf("液化模式应为 1（膨胀），实际 %d", a.LiquifyMode)
	}
}

// TestBucketToleranceRecorded 确认容差写进 Item 并可在重放时还原。
func TestBucketToleranceRecorded(t *testing.T) {
	a := newPopupTestApp(t)
	a.Tool = core.ToolBucket
	a.BucketTolerance = 0.2

	a.beginAnnotation(core.Pt{X: 300, Y: 300}, 1, true)
	if len(a.Items) != 1 {
		t.Fatalf("items=%d", len(a.Items))
	}
	it := a.Items[0]
	if !it.BucketSet || it.BucketTol != 0.2 {
		t.Fatalf("bucket tol 未记录: set=%v tol=%.3f", it.BucketSet, it.BucketTol)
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

// TestLiquifyUsesDiameterAndMode 确认液化图元记录独立笔径和模式，重放走同一套。
func TestLiquifyUsesDiameterAndMode(t *testing.T) {
	a := newPopupTestApp(t)
	a.Tool = core.ToolLiquify
	a.LiquifyDiameter = 120
	a.LiquifyMode = 2
	a.beginAnnotation(core.Pt{X: 300, Y: 300}, 1, true)
	if a.curItem == nil {
		t.Fatal("液化没有开始图元")
	}
	if a.curItem.Width != 120 {
		t.Fatalf("液化图元宽度 %.0f，期望 120", a.curItem.Width)
	}
	if a.curItem.LiqMode != 2 {
		t.Fatalf("液化模式 %d，期望 2", a.curItem.LiqMode)
	}
	if a.curItem.LiqHardness != 0 {
		t.Fatalf("液化硬度 %.2f，期望 0", a.curItem.LiqHardness)
	}
}
