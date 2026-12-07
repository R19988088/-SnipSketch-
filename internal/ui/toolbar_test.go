package ui

import (
	"testing"

	"sketchshot/internal/core"
)

// 工具条照 picSSS 画图模式：移动/画笔/网点(内联 大小 密度)/填充/液化/橡皮，
// 网点选中时后面跟六个网样，最后是清空与保存。
func TestToolbarMatchesPicSSSBoardAndFits(t *testing.T) {
	tb := Toolbar{Theme: PicSSSTheme()}
	st := ViewState{DPI: 1, Opacity: 1, Width: 12, ToneScale: 1, ToneDensity: 60, TonePattern: 2}
	tb.Layout(0, 0, st)

	seen := map[core.Tool]bool{}
	for _, b := range tb.Buttons {
		if b.Hit.Kind == HitTool {
			seen[b.Hit.Tool] = true
		}
	}
	if len(seen) != len(core.ToolOrder) {
		t.Fatalf("工具按钮 %d 个，期望 %d 个", len(seen), len(core.ToolOrder))
	}
	for _, tool := range core.ToolOrder {
		if !seen[tool] {
			t.Fatalf("工具条缺少 %s", tool.Name())
		}
	}
	if !hasKind(tb, HitClear) || !hasKind(tb, HitSave) {
		t.Fatal("缺少清空或保存按钮")
	}
	if !hasKind(tb, HitColor) {
		t.Fatal("缺少颜色选择色板")
	}
	colorCount := 0
	for _, b := range tb.Buttons {
		if b.Hit.Kind == HitColor {
			colorCount++
		}
	}
	if colorCount != len(core.Palette) {
		t.Fatalf("色板 %d 个，期望 %d 个", colorCount, len(core.Palette))
	}
	if len(tb.patterns) != 0 {
		t.Fatalf("非网点工具不该有网样，实际 %d 个", len(tb.patterns))
	}
	if hasKind(tb, HitPin) || hasKind(tb, HitPalette) || hasKind(tb, HitPressure) ||
		hasKind(tb, HitWidth) || hasKind(tb, HitOpacity) {
		t.Fatal("残留参考图之外的控件")
	}

	st.Tool = core.ToolTone
	tb.Layout(0, 0, st)
	if len(tb.patterns) != 6 {
		t.Fatalf("网点选中时网样 %d 个，期望 6", len(tb.patterns))
	}
	if !hasParam(tb, ParamToneDensity) {
		t.Fatal("网点工具条缺少可后调的密度数值")
	}
	t.Logf("buttons=%d panel=%dx%d", len(tb.Buttons), tb.Bounds.W, tb.Bounds.H)
	if tb.Bounds.W > 1200 {
		t.Fatalf("面板过宽 %d", tb.Bounds.W)
	}
}

// 普通画笔选中时，顶部工具条要直接带一个笔头切换按钮（圆形/三角）；
// 其他画笔（铅笔等）不显示，避免混淆。
func TestPenToolbarHasBrushTipSwitch(t *testing.T) {
	tb := Toolbar{Theme: PicSSSTheme()}
	st := ViewState{DPI: 1, Tool: core.ToolPen, Width: 12}
	tb.Layout(0, 0, st)
	rows := map[int]bool{}
	for _, b := range tb.Buttons {
		if b.Hit.Kind == HitBrushTip {
			rows[b.Hit.Row] = true
		}
	}
	if len(rows) != 2 {
		t.Fatalf("笔头切换应有圆形/三角两格，实际 %d 格", len(rows))
	}
	st.Tool = core.ToolPencil
	tb.Layout(0, 0, st)
	if hasKind(tb, HitBrushTip) {
		t.Fatal("铅笔不该显示笔头切换按钮")
	}
}

// 面板不透明、描边是 20% 黑，左侧有手把命中区。
func TestToolbarPanelStyleAndHandle(t *testing.T) {
	th := PicSSSTheme()
	if th.PanelFill.A != 255 {
		t.Fatalf("面板底色 alpha=%d，期望不透明 255", th.PanelFill.A)
	}
	if th.PanelStroke != core.RGBA(0, 0, 0, 51) {
		t.Fatalf("面板描边 %v，期望 20%% 黑", th.PanelStroke)
	}
	tb := Toolbar{Theme: th}
	tb.Layout(0, 0, ViewState{DPI: 1})
	if tb.handle.Empty() {
		t.Fatal("缺少左侧拖动手把")
	}
	if !hasKind(tb, HitHandle) {
		t.Fatal("手把没有命中区，拖不动")
	}
	if tb.handle.X >= tb.Bounds.X+tb.Bounds.W/2 {
		t.Fatalf("手把不在左侧：handle=%v bounds=%v", tb.handle, tb.Bounds)
	}
	if tb.handle.W < 16 || tb.handle.H < 30 {
		t.Fatalf("手把太小：%dx%d", tb.handle.W, tb.handle.H)
	}
}

func hasParam(tb Toolbar, key ParamKey) bool {
	for _, b := range tb.Buttons {
		if b.Hit.Kind == HitScrub && b.Hit.Key == key {
			return true
		}
	}
	return false
}

func hasKind(tb Toolbar, kind HitKind) bool {
	for _, b := range tb.Buttons {
		if b.Hit.Kind == kind {
			return true
		}
	}
	return false
}
