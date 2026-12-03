package ui

import (
	"testing"

	"sketchshot/internal/core"
)

// 工具条对齐 picSSS：8 个工具 + 撤销/重做 + 保存/取消 + 完成，第二行 7 色 + 直径 + 不透明度。
func TestToolbarMatchesPicSSSToolsAndFits(t *testing.T) {
	tb := Toolbar{Theme: DarkTheme()}
	st := ViewState{DPI: 1, Opacity: 1}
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
	if !hasKind(tb, HitWidth) {
		t.Fatal("缺少直径滑块")
	}
	if !hasKind(tb, HitOpacity) {
		t.Fatal("缺少不透明度滑块")
	}
	if hasKind(tb, HitPin) || hasKind(tb, HitPalette) || hasKind(tb, HitPressure) {
		t.Fatal("仍残留 picSSS 之外的多余控件")
	}
	t.Logf("buttons=%d panel=%dx%d", len(tb.Buttons), tb.Bounds.W, tb.Bounds.H)
	if tb.Bounds.W > 1600 {
		t.Fatalf("面板过宽 %d", tb.Bounds.W)
	}
}

func hasKind(tb Toolbar, kind HitKind) bool {
	for _, b := range tb.Buttons {
		if b.Hit.Kind == kind {
			return true
		}
	}
	return false
}
