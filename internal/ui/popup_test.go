package ui

import (
	"testing"

	"sketchshot/internal/core"
)

// TestPopupLayoutAndDraw 确认三种弹出面板都能在屏幕内定位并完整绘制。
func TestPopupLayoutAndDraw(t *testing.T) {
	tb := Toolbar{Theme: PicSSSTheme()}
	st := ViewState{
		DPI:           1,
		Width:         12,
		Opacity:       0.8,
		LiqStrength:   0.9,
		LiqHardness:   0.4,
		ToneScale:     1.5,
		ToneDensity:   60,
		ToneAngle:     45,
		BucketTolerance: 0.06,
		ScreenW:       1920,
		ScreenH:       1080,
	}
	for _, p := range []int{PopupWidth, PopupOpacity, PopupParams} {
		tb.Popup = p
		st.Tool = core.ToolTone
		tb.Layout(1400, 900, st)
		r := tb.PopupRect()
		if r.Empty() {
			t.Fatalf("popup %d: empty rect", p)
		}
		if r.X+r.W > 1920 || r.Y+r.H > 1080 {
			t.Fatalf("popup %d out of screen: %+v", p, r)
		}
		if slider := tb.PopupSlider(); slider.W <= 0 {
			t.Fatalf("popup %d: hit width %d", p, slider.W)
		}
		im := core.NewImage(r.W, r.H)
		tb.RenderPopup(im, st, nil)
	}
}

// TestPopupHitPriority 确认弹出面板压在工具条按钮之上时优先命中 Popup。
func TestPopupHitPriority(t *testing.T) {
	tb := Toolbar{Theme: PicSSSTheme()}
	st := ViewState{DPI: 1, ScreenW: 1920, ScreenH: 1080}
	tb.Popup = PopupWidth
	tb.Layout(0, 0, st)
	r := tb.PopupRect()
	if h := tb.At(r.X+r.W/2, r.Y+r.H/2); h.Kind != HitPopup {
		t.Fatalf("want HitPopup, got %v", h.Kind)
	}
}

// TestPopupDrawsTrack 确认弹出面板真的画出了强调色轨道与圆头，而不是一块空白。
func TestPopupDrawsTrack(t *testing.T) {
	tb := Toolbar{Theme: PicSSSTheme()}
	st := ViewState{DPI: 1, Width: 12, Opacity: 1, ScreenW: 800, ScreenH: 600}
	tb.Popup = PopupWidth
	tb.Layout(100, 520, st)
	r := tb.PopupRect()
	im := core.NewImage(r.W, r.H)
	tb.RenderPopup(im, st, nil)

	accent := core.RGB(40, 124, 255)
	n := 0
	for y := 0; y < r.H; y++ {
		for x := 0; x < r.W; x++ {
			if im.At(x, y) == accent {
				n++
			}
		}
	}
	if n < 80 {
		t.Fatalf("accent pixels on popup = %d, want >= 80", n)
	}
}

// TestToneToolbarInline 确认网点工具按钮带内联数值，并在工具条上排出六个图样。
func TestToneToolbarInline(t *testing.T) {
	tb := Toolbar{Theme: PicSSSTheme()}
	pen := ViewState{DPI: 1, Tool: core.ToolPen, Width: 12, ToneScale: 1, ToneDensity: 60, ScreenW: 1920, ScreenH: 1080}
	pen.TonePattern = 2
	tb.Layout(200, 200, pen)

	tone := pen
	tone.Tool = core.ToolTone
	tb.Layout(200, 200, tone)

	if len(tb.patterns) != 6 {
		t.Fatalf("网点图样 %d 个，期望 6", len(tb.patterns))
	}
	n := 0
	for _, b := range tb.Buttons {
		if b.Hit.Kind == HitPattern {
			n++
		}
	}
	if n != 6 {
		t.Fatalf("HitPattern 命中区 %d 个，期望 6", n)
	}
	if tools := toolValueText(core.ToolPen, pen); tools != "12" {
		t.Fatalf("画笔内联值 %q，期望 12", tools)
	}
	if v := toolValueText(core.ToolTone, tone); v != "1.0 60" {
		t.Fatalf("网点内联值 %q，期望 1.0 60", v)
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
func TestParamRowsPerTool(t *testing.T) {
	cases := []struct {
		tool    core.Tool
		rows    int
		firstKey ParamKey
		firstMax float64
	}{
		{core.ToolBucket, 1, ParamBucketTolerance, 0.5},
		{core.ToolLiquify, 2, ParamLiquifyStrength, 1},
		{core.ToolTone, 2, ParamToneScale, 8},
		{core.ToolMosaic, 1, ParamMosaicBlock, 64},
		{core.ToolPen, 0, ParamNone, 0},
	}
	for _, c := range cases {
		rows := ParamRows(ViewState{Tool: c.tool, Width: 12, BucketTolerance: 0.06, LiqStrength: 1, LiqHardness: 0.35, ToneScale: 1, ToneDensity: 60, ToneAngle: 45})
		if len(rows) != c.rows {
			t.Fatalf("%v: rows=%d, want %d", c.tool, len(rows), c.rows)
		}
		if c.rows > 0 {
			if rows[0].Key != c.firstKey || rows[0].Max != c.firstMax {
				t.Fatalf("%v: first row %+v", c.tool, rows[0])
			}
		}
	}
}
