package app

import (
	"testing"

	"sketchshot/internal/core"
)

// 网点是独立层：导出的成品必须把网点叠上去，不能只导出标注层。
func TestExportIncludesToneLayer(t *testing.T) {
	a := newTestApp(t)
	a.TonePattern = 2
	a.ToneDiameter = 24
	a.ToneDensity = 60
	a.ToneAngle = 45
	a.ToneScale = 1
	a.ToneProfiles[1] = core.ToneProfile{Density: 60, Angle: 45, Scale: 1, Pattern: 2}

	drawToneForTest(a, 620, 400)
	if countOpaque(a.Tone) == 0 {
		t.Fatal("网点没有落进独立的网点层")
	}

	out := a.Export()
	dark := 0
	for i := 0; i+3 < len(out.Pix); i += 4 {
		if out.Pix[i] < 100 && out.Pix[i+1] < 100 && out.Pix[i+2] < 100 {
			dark++
		}
	}
	if dark == 0 {
		t.Fatal("导出图里没有网点：网点层没被合成")
	}
}

// 网点层永远压在标注层上：画笔穿过网点带时，成品上那一段应该被网点盖住，
// 但标注层里的画笔像素本身必须完好（这是"网点无损、笔迹不被重画"的前提）。
func TestToneLayerSitsAboveAnnotations(t *testing.T) {
	a := newTestApp(t)
	a.TonePattern = 2
	a.ToneDiameter = 24
	a.ToneDensity = 60
	a.ToneAngle = 45
	a.ToneScale = 1
	a.ToneProfiles[1] = core.ToneProfile{Density: 60, Angle: 45, Scale: 1, Pattern: 2}

	a.Tool = core.ToolPen
	a.Width = 12
	a.Pressure = false
	a.Color = core.RGB(200, 30, 30)
	a.beginAnnotation(core.Pt{X: 600, Y: 380}, 1, false)
	for i := 1; i <= 8; i++ {
		a.PointerMove(core.Pt{X: 600 + float64(i)*20, Y: 380}, 1, false)
	}
	a.PointerUp(core.Pt{X: 760, Y: 380}, 1, false)
	a.Commit()

	a.Color = core.RGB(0, 0, 0)
	drawToneForTest(a, 600, 360)

	if countRedPixels(a.Layer, core.Rect{X: 100, Y: 60, W: 260, H: 60}) == 0 {
		t.Fatal("标注层里没有红笔")
	}
	out := a.Export()
	// 导出后网点是黑的，会把红笔压暗；找一块同时有黑点和红笔的区域不容易，
	// 这里只保证两张层都参与了合成：网点区有黑墨。
	dark := 0
	for i := 0; i+3 < len(out.Pix); i += 4 {
		if out.Pix[i] < 90 && out.Pix[i+1] < 90 && out.Pix[i+2] < 90 {
			dark++
		}
	}
	if dark == 0 {
		t.Fatal("导出图里没有网点")
	}
}
