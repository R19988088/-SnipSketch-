package app

import (
	"testing"

	"sketchshot/internal/core"
	"sketchshot/internal/ui"
)

func drawToneForTest(a *App, x, y float64) {
	a.Tool = core.ToolTone
	a.beginAnnotation(core.Pt{X: x, Y: y}, 1, false)
	for i := 1; i <= 8; i++ {
		a.PointerMove(core.Pt{X: x + float64(i)*18, Y: y + float64(i%3)*8}, 1, false)
		a.Commit()
	}
	a.PointerUp(core.Pt{X: x + 144, Y: y}, 1, false)
	a.Commit()
}

func TestToneDensityCanBeAdjustedAfterDrawing(t *testing.T) {
	a := newTestApp(t)
	a.TonePattern = 2
	a.ToneDensity = 25
	a.ToneAngle = 45
	a.ToneScale = 1
	a.ToneDiameter = 24
	a.ToneProfiles[1] = core.ToneProfile{Density: 25, Angle: 45, Scale: 1, Pattern: 2}

	drawToneForTest(a, 620, 400)
	if len(a.Items) != 1 || a.Items[0].Tool != core.ToolTone {
		t.Fatalf("网点没有落笔: %+v", a.Items)
	}
	beforePixels := countOpaque(a.Layer)
	beforePoints := append([]core.Pt(nil), a.Items[0].Points...)
	if beforePixels == 0 {
		t.Fatal("网点没有写入图层")
	}

	a.applyToneProfileValue(ui.ParamToneDensity, 90)
	if a.ToneDensity != 90 || a.ToneProfiles[1].Density != 90 {
		t.Fatalf("密度没有写回: app=%v profile=%v", a.ToneDensity, a.ToneProfiles[1].Density)
	}
	if a.Items[0].ToneDensity != 90 {
		t.Fatalf("已有网点没有重放: item=%v", a.Items[0].ToneDensity)
	}
	if len(a.Items[0].Points) != len(beforePoints) {
		t.Fatal("调密度改动了笔迹几何")
	}
	for i := range beforePoints {
		if a.Items[0].Points[i] != beforePoints[i] {
			t.Fatal("调密度改动了笔迹点")
		}
	}
	afterPixels := countOpaque(a.Layer)
	if afterPixels <= beforePixels {
		t.Fatalf("密度提高后墨量没有增加: before=%d after=%d", beforePixels, afterPixels)
	}
}

func TestToneDensityOnlyRetonesCurrentPattern(t *testing.T) {
	a := newTestApp(t)
	a.ToneDiameter = 20
	a.ToneAngle = 45
	a.ToneScale = 1

	a.TonePattern = 1
	a.ToneDensity = 25
	a.ToneProfiles[0] = core.ToneProfile{Density: 25, Angle: 45, Scale: 1, Pattern: 1}
	drawToneForTest(a, 560, 380)

	a.TonePattern = 2
	a.ToneDensity = 60
	a.ToneProfiles[1] = core.ToneProfile{Density: 60, Angle: 45, Scale: 1, Pattern: 2}
	drawToneForTest(a, 620, 430)

	if len(a.Items) != 2 {
		t.Fatalf("应有两条网点，实际 %d", len(a.Items))
	}
	a.applyToneProfileValue(ui.ParamToneDensity, 85)
	if a.Items[0].ToneDensity != 25 {
		t.Fatalf("图样 1 被误改: %v", a.Items[0].ToneDensity)
	}
	if a.Items[1].ToneDensity != 85 {
		t.Fatalf("图样 2 没被重放: %v", a.Items[1].ToneDensity)
	}
}

func TestToneDensityScrubRetonesExistingStroke(t *testing.T) {
	a := newTestApp(t)
	a.TonePattern = 2
	a.ToneDensity = 60
	a.ToneAngle = 45
	a.ToneScale = 1
	a.ToneDiameter = 24
	a.ToneProfiles[1] = core.ToneProfile{Density: 60, Angle: 45, Scale: 1, Pattern: 2}
	drawToneForTest(a, 620, 400)
	a.UpdateToolbar()

	var hit ui.Hit
	var rect core.Rect
	for _, b := range a.Toolbar.Buttons {
		if b.Hit.Kind == ui.HitScrub && b.Hit.Key == ui.ParamToneDensity {
			hit = b.Hit
			rect = b.Rect
			break
		}
	}
	if rect.Empty() {
		t.Fatal("没有找到网点密度拖动区")
	}
	start := core.Pt{X: float64(rect.X + 6), Y: float64(rect.Y + rect.H/2)}
	a.clickToolbar(hit, start)
	if a.scrubKey != ui.ParamToneDensity {
		t.Fatalf("没有进入密度拖动: %v", a.scrubKey)
	}
	// 4px 一步，拖 40px 后密度应从 60 到 70。
	a.PointerMove(core.Pt{X: start.X + 40, Y: start.Y}, 1, false)
	a.PointerUp(core.Pt{X: start.X + 40, Y: start.Y}, 1, false)
	if a.ToneDensity != 70 {
		t.Fatalf("拖动后密度=%v，期望 70", a.ToneDensity)
	}
	if a.Items[0].ToneDensity != 70 {
		t.Fatalf("拖动后已有网点密度=%v，期望 70", a.Items[0].ToneDensity)
	}
}
