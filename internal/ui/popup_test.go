package ui

import (
	"testing"

	"sketchshot/internal/core"
)

// TestPopupLayoutAndDraw 确认三个弹出滑块都能在屏幕内定位并完整绘制。
func TestPopupLayoutAndDraw(t *testing.T) {
	tb := Toolbar{Theme: PicSSSTheme()}
	st := ViewState{
		DPI:         1,
		Width:       12,
		Opacity:     0.8,
		Tool:        core.ToolTone,
		ToneScale:   1.5,
		LiqHardness: 0.4,
		ScreenW:     1920,
		ScreenH:     1080,
	}
	for _, p := range []int{PopupWidth, PopupOpacity, PopupDetail} {
		tb.Popup = p
		tb.Layout(1400, 900, st)
		r := tb.PopupRect()
		if r.Empty() {
			t.Fatalf("popup %d: empty rect", p)
		}
		if r.X+r.W > 1920 || r.Y+r.H > 1080 {
			t.Fatalf("popup %d out of screen: %+v", p, r)
		}
		if slider := tb.PopupSlider(); slider.W <= 0 {
			t.Fatalf("popup %d: slider width %d", p, slider.W)
		}
		im := core.NewImage(1920, 1080)
		tb.Draw(im, st, Hit{Kind: HitNone}, nil)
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
	im := core.NewImage(800, 600)
	tb.Draw(im, st, Hit{Kind: HitNone}, nil)

	accent := core.RGB(40, 124, 255)
	n := 0
	for y := 0; y < 600; y++ {
		for x := 0; x < 800; x++ {
			if im.At(x, y) == accent {
				n++
			}
		}
	}
	if n < 80 {
		t.Fatalf("accent pixels on popup = %d, want >= 80", n)
	}
}
