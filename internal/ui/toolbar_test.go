package ui

import "testing"

func TestToolbarHasPinAndFits(t *testing.T) {
	tb := Toolbar{Theme: DarkTheme()}
	st := ViewState{DPI: 1}
	tb.Layout(0, 0, st)
	hasPin := false
	for _, b := range tb.Buttons {
		if b.Hit.Kind == HitPin {
			hasPin = true
		}
	}
	if !hasPin {
		t.Fatal("工具条缺少贴图按钮")
	}
	t.Logf("buttons=%d panel=%dx%d", len(tb.Buttons), tb.Bounds.W, tb.Bounds.H)
	if tb.Bounds.W > 1600 {
		t.Fatalf("面板过宽 %d", tb.Bounds.W)
	}
}
