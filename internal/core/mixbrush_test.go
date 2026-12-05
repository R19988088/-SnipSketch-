package core

import (
	"math"
	"testing"
)

func mixItem(pts []Pt, w float64, c Color, p MixParams) *Item {
	it := &Item{
		Tool:        ToolMix,
		Points:      pts,
		Width:       w,
		Color:       c,
		Brush:       BrushMixer,
		Opacity:     1,
		MixBlend:    p.Blend,
		MixDilution: p.Dilution,
		MixPersist:  p.Persistence,
		MixSet:      true,
	}
	for range pts {
		it.Widths = append(it.Widths, w)
		it.Pressures = append(it.Pressures, 1)
	}
	return it
}

// 空画布上混色笔必须落出笔色（不是半透明、不是黑）。
func TestMixOnEmptyCanvasPaintsBrushColor(t *testing.T) {
	im := NewImage(60, 60)
	it := mixItem([]Pt{{20, 30}, {40, 30}}, 12, RGB(220, 40, 40), DefaultMixParams())
	MixReplay(im, it)
	c := im.At(30, 30)
	if c.A < 240 {
		t.Fatalf("空画布上混色笔没落满 alpha: %d", c.A)
	}
	if math.Abs(float64(c.R)-220) > 6 || math.Abs(float64(c.G)-40) > 6 || math.Abs(float64(c.B)-40) > 6 {
		t.Fatalf("空画布上应为纯笔色，得到 %v", c)
	}
}

// 已经有蓝色底的地方，混色笔要把红和蓝搅在一起：PM_lut 的颜料混色
// 结果比线性插值更暗、更"脏"，红蓝会落成偏紫的深色，而不是纯红或纯蓝。
func TestMixPicksUpCanvasColor(t *testing.T) {
	im := NewImage(60, 60)
	im.Fill(RGB(20, 40, 200))
	it := mixItem([]Pt{{18, 30}, {42, 30}}, 14, RGB(220, 40, 40), DefaultMixParams())
	MixReplay(im, it)
	c := im.At(30, 30)
	if c.R < 40 || c.B < 60 {
		t.Fatalf("红蓝没有搅成紫色: %v", c)
	}
	if c.B >= 190 || c.R >= 190 {
		t.Fatalf("还是纯色，没有混色: %v", c)
	}
	// 颜料混色会压暗：结果应比线性混色暗一截。
	if c.B > 150 {
		t.Fatalf("结果不像颜料混色（太亮太蓝）: %v", c)
	}
}

// 混色 0 = 不取画布色，应和普通画笔落笔一样是纯笔色。
func TestMixZeroBlendIsPlainColor(t *testing.T) {
	im := NewImage(60, 60)
	im.Fill(RGB(10, 160, 10))
	p := DefaultMixParams()
	p.Blend = 0
	p.Persistence = 0
	it := mixItem([]Pt{{18, 30}, {42, 30}}, 14, RGB(220, 40, 40), p)
	MixReplay(im, it)
	c := im.At(30, 30)
	if math.Abs(float64(c.R)-220) > 4 || math.Abs(float64(c.G)-40) > 4 || math.Abs(float64(c.B)-40) > 4 {
		t.Fatalf("混色=0 应该只落笔色，得到 %v", c)
	}
}

// 同一支笔重放两次必须逐像素一致（撤销重建靠这一条）。
func TestMixReplayIsDeterministic(t *testing.T) {
	p := DefaultMixParams()
	p.Persistence = 0.7
	it := mixItem([]Pt{{10, 20}, {50, 20}, {50, 45}}, 10, RGB(30, 30, 220), p)

	a := NewImage(64, 64)
	a.Fill(RGB(240, 240, 240))
	MixReplay(a, it)

	b := NewImage(64, 64)
	b.Fill(RGB(240, 240, 240))
	MixReplay(b, it)

	for i := range a.Pix {
		if a.Pix[i] != b.Pix[i] {
			t.Fatalf("同一条混合笔画两次结果不同: 像素 %d: %08x vs %08x", i, a.Pix[i], b.Pix[i])
		}
	}
}

// 持久 0 时，笔画颜色只由当前画布决定；持久高时颜料会"拖"着上一批的颜色走。
func TestMixPersistenceCarriesPigment(t *testing.T) {
	base := NewImage(120, 60)
	base.Fill(RGB(250, 250, 250))

	mk := func(persist float64) *Image {
		im := base.Clone()
		p := DefaultMixParams()
		p.Persistence = persist
		it := mixItem([]Pt{{20, 30}, {100, 30}}, 16, RGB(20, 120, 240), p)
		MixReplay(im, it)
		return im
	}
	low := mk(0)
	high := mk(0.85)
	// 高持久的笔头会把前一段的颜料带到后段，后段颜色应更接近笔色蓝。
	cl := low.At(90, 30)
	ch := high.At(90, 30)
	if float64(ch.B) <= float64(cl.B)-2 {
		t.Fatalf("持久没把颜料拖过去: 低持久 %v 高持久 %v", cl, ch)
	}
}
