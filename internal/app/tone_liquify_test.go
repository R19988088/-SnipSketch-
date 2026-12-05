package app

import (
	"testing"

	"sketchshot/internal/core"
	"sketchshot/internal/ui"
)

// 数两张图在同一块区域里不同的像素个数。
func countDiffPixels(dst, src *core.Image, r core.Rect) int {
	n := 0
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			if !dst.In(x, y) || !src.In(x, y) {
				continue
			}
			if dst.Pix[y*dst.W+x] != src.Pix[y*src.W+x] {
				n++
			}
		}
	}
	return n
}

// 数"网点黑墨"像素：网点是黑点，红笔被液化拖进来也不该算进去。
func countDarkPixels(im *core.Image, r core.Rect) int {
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
			if uint8(p>>16) < 100 && uint8(p>>8) < 100 && uint8(p) < 100 {
				n++
			}
		}
	}
	return n
}

// 数"原来有墨、现在变了"的像素：网点本身的墨一个都不许被液化改。
func countChangedInkPixels(dst, src *core.Image, r core.Rect) int {
	n := 0
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			if !dst.In(x, y) || !src.In(x, y) {
				continue
			}
			sp := src.Pix[y*src.W+x]
			if sp>>24 == 0 {
				continue
			}
			if dst.Pix[y*dst.W+x] != sp {
				n++
			}
		}
	}
	return n
}

func insetRect(r core.Rect, n int) core.Rect {
	out := core.Rect{X: r.X + n, Y: r.Y + n, W: r.W - 2*n, H: r.H - 2*n}
	if out.W < 1 || out.H < 1 {
		return core.Rect{}
	}
	return out
}

// 网点必须无损：液化不能把网点推成条纹（网点像素要冻住），
// 冻住之后调密度还能按几何重算回来。
func TestLiquifyKeepsToneLossless(t *testing.T) {
	a := newTestApp(t)
	a.TonePattern = 2
	a.ToneDiameter = 24
	a.ToneDensity = 60
	a.ToneAngle = 45
	a.ToneScale = 1
	a.ToneProfiles[1] = core.ToneProfile{Density: 60, Angle: 45, Scale: 1, Pattern: 2}

	// 红笔：放在网点带下方，用来证明液化确实推动了像素（否则测试可能因为液化没生效而假通过）
	a.Tool = core.ToolPen
	a.Width = 10
	a.Pressure = false
	a.Color = core.RGB(200, 30, 30)
	a.beginAnnotation(core.Pt{X: 400, Y: 470}, 1, false)
	for i := 1; i <= 10; i++ {
		a.PointerMove(core.Pt{X: 400 + float64(i)*24, Y: 470}, 1, false)
	}
	a.PointerUp(core.Pt{X: 640, Y: 470}, 1, false)
	a.Commit()

	// 黑网点压在中间
	a.Color = core.RGB(0, 0, 0)
	drawToneForTest(a, 600, 380)
	toneIdx := len(a.Items) - 1
	if a.Items[toneIdx].Tool != core.ToolTone {
		t.Fatalf("最后一个 Item 不是网点: %v", a.Items[toneIdx].Tool)
	}
	band := a.Items[toneIdx].Box
	if band.Empty() {
		t.Fatal("网点没落墨")
	}
	bandBefore := countDarkPixels(a.Layer, band)
	if bandBefore == 0 {
		t.Fatal("网点没落墨")
	}
	pre := a.Layer.Clone()

	// 液化：从下往上穿过网点带和红笔（屏幕 x=620 → 图层 x=120，正压在两者交叉处）
	a.Tool = core.ToolLiquify
	a.LiquifyDiameter = 80
	a.beginAnnotation(core.Pt{X: 620, Y: 540}, 1, false)
	for i := 1; i <= 9; i++ {
		a.PointerMove(core.Pt{X: 620, Y: 540 - float64(i)*24}, 1, false)
	}
	a.PointerUp(core.Pt{X: 620, Y: 324}, 1, false)
	a.Commit()
	if len(a.Items) != 3 {
		t.Fatalf("液化没落 Item，Items=%d", len(a.Items))
	}

	// 1) 网点墨量不许掉
	bandAfter := countDarkPixels(a.Layer, band)
	if bandAfter < bandBefore*95/100 {
		t.Fatalf("液化把网点吃掉了: before=%d after=%d", bandBefore, bandAfter)
	}
	// 2) 网点自身的墨必须逐像素原样（冻住 = 从液化前快照恢复）
	if inner := insetRect(band, 6); !inner.Empty() {
		if d := countChangedInkPixels(a.Layer, pre, inner); d > 0 {
			t.Fatalf("网点墨被液化改了 %d 个像素", d)
		}
	}
	// 3) 证明液化真的干活了：红笔那片区域必须有变化（坐标是图层坐标，不是屏幕坐标）
	redZone := core.ItemBounds(&a.Items[0], a.TextR)
	if redZone.Empty() {
		t.Fatal("红笔包围盒为空")
	}
	if d := countDiffPixels(a.Layer, pre, redZone); d < 10 {
		t.Fatalf("液化没生效，红笔区域只变了 %d 个像素", d)
	}

	// 4) 液化之后再调密度：网点必须按几何重算回标准网屏（旧实现会留下被拉长的条纹）
	a.applyToneProfileValue(ui.ParamToneDensity, 85)
	ref := core.NewImage(a.Layer.W, a.Layer.H)
	itCopy := a.Items[toneIdx]
	core.RenderItem(&itCopy, ref, a.Src, a.TextR)
	refCount := countDarkPixels(ref, band)
	got := countDarkPixels(a.Layer, band)
	if refCount == 0 {
		t.Fatal("参考网点没落墨")
	}
	if got < refCount*9/10 || got > refCount*11/10 {
		t.Fatalf("液化后调密度网点没重算回来: got=%d ref=%d", got, refCount)
	}
}
