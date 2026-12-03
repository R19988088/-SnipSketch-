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

// TestBucketTolerancePopup 确认油漆桶只有一行"容差"，且范围 0.01..0.5。
func TestBucketTolerancePopup(t *testing.T) {
	a := newPopupTestApp(t)
	a.Tool = core.ToolBucket
	a.Toolbar.Popup = ui.PopupParams
	a.UpdateToolbar()

	if n := a.Toolbar.PopupRows(); n != 1 {
		t.Fatalf("油漆桶参数行 %d，期望 1", n)
	}
	a.popupRow = 0
	row := a.Toolbar.PopupSliderAt(0)
	a.Cursor = core.Pt{X: float64(row.X + row.W), Y: float64(row.Y + row.H/2)}
	a.applyPopupValue()
	if a.BucketTolerance < 0.49 {
		t.Fatalf("容差上限应为 0.5，实际 %.3f", a.BucketTolerance)
	}
	a.Cursor = core.Pt{X: float64(row.X), Y: float64(row.Y + row.H/2)}
	a.applyPopupValue()
	if a.BucketTolerance > 0.02 {
		t.Fatalf("容差下限应为 0.01，实际 %.3f", a.BucketTolerance)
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

	// 重放时 RenderItem 会读 it.BucketTol（见 core.TestRenderItemBucketUsesTolerance）
}

// TestLiquifyPopupRows 确认液化两行滑块（强度/硬度）分别映射到对应参数。
func TestLiquifyPopupRows(t *testing.T) {
	a := newPopupTestApp(t)
	a.Tool = core.ToolLiquify
	a.Toolbar.Popup = ui.PopupParams
	a.UpdateToolbar()

	if n := a.Toolbar.PopupRows(); n != 2 {
		t.Fatalf("液化参数行 %d，期望 2", n)
	}

	a.popupRow = 0
	row := a.Toolbar.PopupSliderAt(0)
	a.Cursor = core.Pt{X: float64(row.X + row.W), Y: float64(row.Y + row.H/2)}
	a.applyPopupValue()
	if a.LiqStrength < 0.95 {
		t.Fatalf("强度上限应为 1，实际 %.2f", a.LiqStrength)
	}

	a.popupRow = 1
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
	a.Toolbar.Popup = ui.PopupParams
	a.UpdateToolbar()

	if n := a.Toolbar.PopupRows(); n != 2 {
		t.Fatalf("网点参数行 %d，期望 2（大小/密度，角度由六个预设决定）", n)
	}

	for _, tc := range []struct {
		row   int
		right bool
		want  float64
		low   bool
	}{
		{0, true, 8, false},   // 大小上限 8x
		{1, true, 100, false}, // 密度上限 100
		{1, false, 1, true},   // 密度下限 1
	} {
		a.popupRow = tc.row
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
