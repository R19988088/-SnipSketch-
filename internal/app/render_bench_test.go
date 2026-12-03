package app

import (
	"testing"
	"time"

	"sketchshot/internal/core"
)

type stubText struct{}

func (stubText) Measure(s string, size float64, bold bool) (int, int) {
	w := int(float64(len(s))*size*0.62) + 2
	h := int(size * 1.5)
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	return w, h
}

func (stubText) Render(s string, size float64, bold bool, c core.Color) *core.Image {
	w, h := stubText{}.Measure(s, size, bold)
	im := core.NewImage(w, h)
	px := uint32(0xFF000000) | uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B)
	for i := range im.Pix {
		im.Pix[i] = px
	}
	return im
}

func newTestApp(t *testing.T) *App {
	t.Helper()
	screen := core.NewImage(1986, 1076)
	for i := range screen.Pix {
		y := i / 1986
		screen.Pix[i] = 0xFF000000 | uint32(80+y%100)<<16 | uint32(120)<<8 | 160
	}
	a := New(screen, 0, 0, 96)
	a.TextR = stubText{}
	a.Sel = core.Rect{X: 500, Y: 300, W: 1100, H: 640}
	a.HasSel = true
	a.Mode = ModeEdit
	a.resetLayer()
	a.UpdateToolbar()
	out := core.NewImage(screen.W, screen.H)
	a.Prepare(out)
	a.Commit()
	return a
}

func TestPaintStrokeFrameCost(t *testing.T) {
	a := newTestApp(t)
	a.Tool = core.ToolPen
	a.Width = 6
	a.beginAnnotation(core.Pt{X: 620, Y: 420}, 0.5, true)

	const n = 240
	start := time.Now()
	var last core.Rect
	for i := 0; i < n; i++ {
		x := 620 + float64(i)*2.2
		y := 420 + float64((i*7)%120)
		a.PointerMove(core.Pt{X: x, Y: y}, 0.6, true)
		last = a.Commit()
	}
	el := time.Since(start)
	per := el / n
	t.Logf("笔迹帧 %d 次：总 %v，平均 %v，末帧脏区 %dx%d", n, el, per, last.W, last.H)
	if per > 6*time.Millisecond {
		t.Errorf("笔迹帧平均 %v 超过 6ms 预算", per)
	}
}

func TestToolbarRebuildCost(t *testing.T) {
	a := newTestApp(t)
	const n = 20
	start := time.Now()
	for i := 0; i < n; i++ {
		a.Width = 2 + float64(i)
		a.toolbarChanged()
		a.Commit()
	}
	el := time.Since(start)
	t.Logf("工具条重建 %d 次：总 %v，平均 %v", n, el, el/n)
	if el/n > 18*time.Millisecond {
		t.Errorf("工具条重建平均 %v 过慢", el/n)
	}
}

func TestSelectionDragCost(t *testing.T) {
	a := newTestApp(t)
	a.Mode = ModeSelect
	a.Sel = core.Rect{}
	a.HasSel = false
	a.PointerDown(core.Pt{X: 200, Y: 150}, 1, false)
	const n = 60
	start := time.Now()
	for i := 0; i < n; i++ {
		a.PointerMove(core.Pt{X: 200 + float64(i)*12, Y: 150 + float64(i)*7}, 1, false)
		a.Commit()
	}
	el := time.Since(start)
	t.Logf("选区拖拽 %d 帧：总 %v，平均 %v", n, el, el/n)
	if el/n > 14*time.Millisecond {
		t.Errorf("选区拖拽平均 %v 过慢", el/n)
	}
}
