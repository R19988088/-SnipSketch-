package ui

import (
	"testing"

	"sketchshot/internal/core"
)

// TestToolbarInlineScrub 确认选中工具在按钮右侧就地展开可拖数值，
// 网点是"尺寸 + 比例"两段，画笔是一段，且整块共用一个灰色胶囊。
func TestToolbarInlineScrub(t *testing.T) {
	tb := Toolbar{Theme: PicSSSTheme()}
	tone := ViewState{
		DPI: 1, Tool: core.ToolTone,
		ToneDiameter: 24, ToneScale: 1, ScreenW: 1920, ScreenH: 1080,
	}
	tb.Layout(200, 200, tone)
	if tb.selPill.Empty() {
		t.Fatal("选中工具没有灰色胶囊")
	}
	var haveD, haveS bool
	for _, b := range tb.Buttons {
		if b.Hit.Kind != HitScrub {
			continue
		}
		switch b.Hit.Key {
		case ParamToneDiameter:
			haveD = true
		case ParamToneScale:
			haveS = true
		}
	}
	if !haveD || !haveS {
		t.Fatalf("网点内联数值缺失：尺寸=%v 比例=%v", haveD, haveS)
	}
	if v := scrubValueText(ParamToneDiameter, tone); v != "24" {
		t.Fatalf("尺寸显示 %q，期望 24", v)
	}
	if v := scrubValueText(ParamToneScale, tone); v != "1.00" {
		t.Fatalf("比例显示 %q，期望 1.00", v)
	}
	if len(tb.patterns) != 6 {
		t.Fatalf("网点图样 %d 个，期望 6", len(tb.patterns))
	}

	pen := tone
	pen.Tool = core.ToolPen
	pen.Width = 30
	tb.Layout(200, 200, pen)
	n := 0
	var haveBase bool
	var haveBaseButton bool
	for _, b := range tb.Buttons {
		if b.Hit.Kind == HitBaseFill {
			haveBaseButton = true
		}
		if b.Hit.Kind == HitScrub {
			if b.Hit.Key == ParamBaseOpacity {
				haveBase = true
				continue
			}
			n++
			if b.Hit.Key != ParamWidth {
				t.Fatalf("画笔内联参数 %v", b.Hit.Key)
			}
		}
	}
	if n != 1 {
		t.Fatalf("画笔内联数值 %d 段，期望 1", n)
	}
	if !haveBase {
		t.Fatal("缺少方形底色的透明度数值")
	}
	if !haveBaseButton {
		t.Fatal("缺少方形底色按钮")
	}
	if v := scrubValueText(ParamBaseOpacity, ViewState{BaseFillOpacity: 0.8}); v != "80" {
		t.Fatalf("底色透明度显示 %q，期望 80", v)
	}
	if v := scrubValueText(ParamWidth, pen); v != "30" {
		t.Fatalf("画笔尺寸显示 %q，期望 30", v)
	}
}

// TestLiquifyInlineDiameterAndModes 确认液化有独立笔径与三个模式按钮。
func TestLiquifyInlineDiameterAndModes(t *testing.T) {
	tb := Toolbar{Theme: PicSSSTheme()}
	st := ViewState{DPI: 1, Tool: core.ToolLiquify, LiquifyDiameter: 120, ScreenW: 1920, ScreenH: 1080}
	tb.Layout(100, 100, st)
	hasD, modes := false, 0
	for _, b := range tb.Buttons {
		switch b.Hit.Kind {
		case HitScrub:
			if b.Hit.Key == ParamLiquifyDiameter {
				hasD = true
			}
		case HitLiqMode:
			modes++
		}
	}
	if !hasD || modes != 3 {
		t.Fatalf("液化参数：笔径=%v 模式数=%d", hasD, modes)
	}
	if v := scrubValueText(ParamLiquifyDiameter, st); v != "120" {
		t.Fatalf("液化笔径显示 %q", v)
	}
}

// TestTonePatternHit 确认点中第六个图样会切到第 6 号预设。
func TestTonePatternHit(t *testing.T) {
	tb := Toolbar{Theme: PicSSSTheme()}
	st := ViewState{DPI: 1, Tool: core.ToolTone, ScreenW: 1920, ScreenH: 1080}
	tb.Layout(100, 100, st)
	if len(tb.patterns) != 6 {
		t.Fatalf("patterns=%d", len(tb.patterns))
	}
	r := tb.patterns[5]
	h := tb.At(r.X+r.W/2, r.Y+r.H/2)
	if h.Kind != HitPattern || h.Row != 5 {
		t.Fatalf("hit=%v row=%d，期望 HitPattern/5", h.Kind, h.Row)
	}
}
