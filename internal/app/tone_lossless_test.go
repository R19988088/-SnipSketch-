package app

import (
	"testing"

	"sketchshot/internal/core"
	"sketchshot/internal/ui"
)

func countOpaqueRect(im *core.Image, r core.Rect) int {
	n := 0
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			if im.In(x, y) && im.Pix[y*im.W+x]>>24 != 0 {
				n++
			}
		}
	}
	return n
}

// 数"偏红的像素"：笔迹用红、网点用黑，两色互不混淆。
func countRedPixels(im *core.Image, r core.Rect) int {
	n := 0
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			if !im.In(x, y) {
				continue
			}
			p := im.Pix[y*im.W+x]
			if p>>24 == 0 {
				continue
			}
			if uint8(p>>16) > 120 && uint8(p>>8) < 90 {
				n++
			}
		}
	}
	return n
}

// 网点调参数不能动别的笔迹：先在网点下面压一条笔，再改密度，
// 笔迹必须原样回来（局部重放要能重绘画笔 Item）。
func TestToneAdjustKeepsBrushStrokes(t *testing.T) {
	a := newTestApp(t)
	a.TonePattern = 2
	a.ToneDiameter = 24
	a.ToneDensity = 60
	a.ToneAngle = 45
	a.ToneScale = 1
	a.ToneProfiles[1] = core.ToneProfile{Density: 60, Angle: 45, Scale: 1, Pattern: 2}

	// 先画一条红笔，横穿网点将要覆盖的区域
	a.Tool = core.ToolPen
	a.Width = 10
	a.Pressure = false
	a.Color = core.RGB(200, 30, 30)
	a.beginAnnotation(core.Pt{X: 600, Y: 400}, 1, false)
	for i := 1; i <= 12; i++ {
		a.PointerMove(core.Pt{X: 600 + float64(i)*16, Y: 400 + float64(i)*4}, 1, false)
	}
	a.PointerUp(core.Pt{X: 792, Y: 448}, 1, false)
	a.Commit()

	brushBox := core.Rect{X: 90, Y: 85, W: 240, H: 90}
	before := countRedPixels(a.Layer, brushBox)
	if before == 0 {
		t.Fatal("笔迹没画上")
	}

	// 在笔迹上面叠一条黑网点
	a.Color = core.RGB(0, 0, 0)
	drawToneForTest(a, 620, 400)
	if len(a.Items) != 2 {
		t.Fatalf("应有笔 + 网点两个 Item，实际 %d", len(a.Items))
	}

	preLayer := a.Layer.Clone()
	a.applyToneProfileValue(ui.ParamToneDensity, 90)
	after := countRedPixels(a.Layer, brushBox)
	if after < before*8/10 {
		t.Fatalf("改密度后笔迹被清掉了: before=%d after=%d", before, after)
	}
	// 更强的一条：调网点参数时标注层一个像素都不许变。
	// 旧实现会整层重放，画笔被重新"画"一遍，笔迹会突然多出一层颗粒。
	if d := countDiffPixels(a.Layer, preLayer, brushBox); d > 0 {
		t.Fatalf("调密度把笔迹重画了 %d 个像素（颗粒来源）", d)
	}
}
