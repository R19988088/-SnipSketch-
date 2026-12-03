package app

import (
	"testing"

	"sketchshot/internal/core"
)

func countOpaque(im *core.Image) int {
	n := 0
	for _, p := range im.Pix {
		if p>>24 > 0 {
			n++
		}
	}
	return n
}

func TestStrokeKeepsLayer(t *testing.T) {
	a := newTestApp(t)
	a.Tool = core.ToolPen
	a.Width = 8
	a.beginAnnotation(core.Pt{X: 600, Y: 400}, 0.5, true)
	for i := 0; i < 40; i++ {
		a.PointerMove(core.Pt{X: 600 + float64(i*4), Y: 400 + float64(i%3)}, 0.6, true)
		a.Commit()
	}
	a.PointerUp(core.Pt{X: 760, Y: 400}, 0.4, true)
	a.Commit()
	if len(a.Items) != 1 {
		t.Fatalf("items=%d", len(a.Items))
	}
	if countOpaque(a.Layer) == 0 {
		t.Fatal("layer 上没有笔迹")
	}
}

func TestNumberPlacedIncrementally(t *testing.T) {
	a := newTestApp(t)
	a.Tool = core.ToolNumber
	a.beginAnnotation(core.Pt{X: 700, Y: 500}, 1, false)
	a.Commit()
	if len(a.Items) != 1 {
		t.Fatalf("items=%d", len(a.Items))
	}
	b := core.ItemBounds(&a.Items[0], a.TextR)
	if b.Empty() {
		t.Fatal("序号包围盒为空")
	}
	ok := false
	for y := b.Y; y < b.Bottom() && y < a.Layer.H; y++ {
		for x := b.X; x < b.Right() && x < a.Layer.W; x++ {
			if x >= 0 && y >= 0 && a.Layer.At(x, y).A > 0 {
				ok = true
			}
		}
	}
	if !ok {
		t.Fatal("序号未画到标注层")
	}
}

func TestDragRectClearsPrevious(t *testing.T) {
	a := newTestApp(t)
	a.Tool = core.ToolRect
	// 屏幕坐标 (600,350) 对应标注层 (100,50)
	a.beginAnnotation(core.Pt{X: 600, Y: 350}, 1, false)
	a.PointerMove(core.Pt{X: 800, Y: 500}, 1, false)
	a.Commit()
	// 拖到屏幕 (950,620)，标注层右下角约 (450,320)
	a.PointerMove(core.Pt{X: 950, Y: 620}, 1, false)
	a.Commit()
	if a.Layer.At(450, 185).A == 0 {
		t.Fatal("新边框右边未画上")
	}
	// 旧位置（右边界 300,190）应已被还原为空
	if a.Layer.At(300, 190).A != 0 {
		t.Fatalf("旧边框残留 alpha=%d", a.Layer.At(300, 190).A)
	}
}
