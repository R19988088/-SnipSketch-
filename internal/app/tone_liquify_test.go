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

// 网点必须能被无损液化：液化只改网点的几何、按网屏重画，
// 所以液化后的网点层必须"逐像素等于用映射后的几何重新渲染"的结果——
// 只要有一个像素对不上，就说明网点被采样过（那就是条纹/颗粒）。
func TestLiquifyKeepsToneLossless(t *testing.T) {
	a := newTestApp(t)
	a.TonePattern = 2
	a.ToneDiameter = 24
	a.ToneDensity = 60
	a.ToneAngle = 45
	a.ToneScale = 1
	a.ToneProfiles[1] = core.ToneProfile{Density: 60, Angle: 45, Scale: 1, Pattern: 2}

	// 红笔横线：local y≈170，横跨 x 60..360；液化在 local x≈120 竖直穿过
	a.Tool = core.ToolPen
	a.Width = 10
	a.Pressure = false
	a.Color = core.RGB(200, 30, 30)
	a.beginAnnotation(core.Pt{X: 560, Y: 470}, 1, false)
	for i := 1; i <= 12; i++ {
		a.PointerMove(core.Pt{X: 560 + float64(i)*25, Y: 470}, 1, false)
	}
	a.PointerUp(core.Pt{X: 860, Y: 470}, 1, false)
	a.Commit()

	// 黑网点点带压在笔迹上方一点：local x 120..264、y≈80
	a.Color = core.RGB(0, 0, 0)
	drawToneForTest(a, 620, 380)
	toneIdx := len(a.Items) - 1
	if a.Items[toneIdx].Tool != core.ToolTone {
		t.Fatalf("最后一个 Item 不是网点: %v", a.Items[toneIdx].Tool)
	}
	seq := a.Items[toneIdx].Seq
	if seq == 0 {
		t.Fatal("网点没有拿到稳定编号")
	}
	origPts := append([]core.Pt(nil), a.Items[toneIdx].Points...)
	preLayer := a.Layer.Clone()

	// 液化：从下往上穿过网点带和红笔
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

	// 1) 网点必须是"被液化"了：几何被位移场映射过
	mapped := a.toneWarpMap()[seq]
	if len(mapped) != len(origPts) {
		t.Fatalf("网点映射长度不对: %d vs %d", len(mapped), len(origPts))
	}
	moved := false
	for i := range mapped {
		if mapped[i] != origPts[i] {
			moved = true
		}
	}
	if !moved {
		t.Fatal("网点没有被液化（几何没动）")
	}

	// 2) 无损：网点层必须和"按映射几何重新渲染"一模一样
	ref := core.NewImage(a.Tone.W, a.Tone.H)
	itCopy := a.Items[toneIdx]
	itCopy.Points = mapped
	core.RenderItem(&itCopy, ref, a.Src, a.TextR)
	if d := countDiffPixels(a.Tone, ref, itCopy.Box); d > 0 {
		t.Fatalf("网点层被采样污染了 %d 个像素（液化不是无损）", d)
	}

	// 3) 液化真的推动了标注层
	redZone := core.ItemBounds(&a.Items[0], a.TextR)
	if redZone.Empty() {
		t.Fatal("红笔包围盒为空")
	}
	if d := countDiffPixels(a.Layer, preLayer, redZone); d < 10 {
		t.Fatalf("液化没生效，红笔区域只变了 %d 个像素", d)
	}

	// 4) 液化完再调密度：网点必须仍然等于新参数下的几何重渲染
	a.applyToneProfileValue(ui.ParamToneDensity, 85)
	mapped2 := a.toneWarpMap()[seq]
	ref2 := core.NewImage(a.Tone.W, a.Tone.H)
	itCopy2 := a.Items[toneIdx]
	itCopy2.Points = mapped2
	core.RenderItem(&itCopy2, ref2, a.Src, a.TextR)
	if d := countDiffPixels(a.Tone, ref2, itCopy2.Box); d > 0 {
		t.Fatalf("液化后调密度网点没按几何重算，差 %d 个像素", d)
	}
}

// 稀疏节点的网点（稳定器在快速划动时只落几个点、段很长）液化后也不能有糊边/破洞：
// 只给端点附近的瓦片重画是不够的，段中间的网点同样被推动。
func TestLiquifyToneSparseSegmentsStayLossless(t *testing.T) {
	a := newTestApp(t)
	a.TonePattern = 2
	a.ToneDiameter = 26
	a.ToneDensity = 60
	a.ToneAngle = 0
	a.ToneScale = 1
	a.ToneProfiles[1] = core.ToneProfile{Density: 60, Angle: 0, Scale: 1, Pattern: 2}

	// 手动塞一条只有 3 个点的超长网点带（每段 400px）
	a.Items = append(a.Items, core.Item{
		Tool:        core.ToolTone,
		Points:      []core.Pt{{X: 80, Y: 200}, {X: 480, Y: 200}, {X: 880, Y: 200}},
		Widths:      []float64{26, 26, 26},
		Color:       core.RGB(0, 0, 0),
		ToneSet:     true,
		TonePattern: 2,
		ToneDensity: 60,
		ToneAngle:   0,
		ToneScale:   1,
		Seq:         7,
		Box:         core.Rect{X: 60, Y: 170, W: 840, H: 60},
	})
	a.Tone = core.NewImage(a.Layer.W, a.Layer.H)
	a.renderToneLayer()

	a.Tool = core.ToolLiquify
	a.LiquifyDiameter = 60
	a.beginAnnotation(core.Pt{X: 300, Y: 320}, 1, false)
	for i := 1; i <= 10; i++ {
		a.PointerMove(core.Pt{X: 300 + float64(i)*30, Y: 320 - float64(i)*24}, 1, false)
	}
	a.PointerUp(core.Pt{X: 600, Y: 80}, 1, false)
	a.Commit()

	warp := a.toneWarpMap()
	full := core.NewImage(a.Tone.W, a.Tone.H)
	for i := range a.Items {
		it := a.Items[i]
		if it.Tool != core.ToolTone {
			continue
		}
		pts := it.Points
		if m, ok := warp[it.Seq]; ok && len(m) == len(it.Points) {
			pts = m
		}
		cp := it
		cp.Points = pts
		core.RenderItem(&cp, full, a.Src, a.TextR)
	}
	if d := countDiffPixels(a.Tone, full, a.Tone.Bounds()); d != 0 {
		t.Fatalf("稀疏网点液化后和全量重建差 %d 像素（糊边/破洞）", d)
	}
}

// 斜穿瓦片角的长段：精确的"线段到矩形距离"必须把每个被胶囊碰到的瓦片都标上，
// 否则提笔后那些瓦片会留下拖动期的糊边（网点破损）。
func TestToneTileMaskSegmentCoversDiagonal(t *testing.T) {
	m := newToneTileMask(2000, 2000)
	a := core.Pt{X: 10, Y: 10}
	b := core.Pt{X: 1990, Y: 1500}
	r := 2.0
	m.markSegment(a, b, r)
	for i := 0; i <= 20000; i++ {
		tf := float64(i) / 20000
		x := a.X + (b.X-a.X)*tf
		y := a.Y + (b.Y-a.Y)*tf
		tx := int(x) / toneTileSize
		ty := int(y) / toneTileSize
		if tx >= m.cols {
			tx = m.cols - 1
		}
		if ty >= m.rows {
			ty = m.rows - 1
		}
		if !m.bits[ty*m.cols+tx] {
			t.Fatalf("线段上的点 (%v,%v) 所在瓦片没被标记", x, y)
		}
	}
}

// 稀疏节点 + 斜向长段：液化提笔后的网点层必须和全量几何重建一致。
func TestLiquifyToneDiagonalSparseLossless(t *testing.T) {
	a := newTestApp(t)
	a.TonePattern = 2
	a.ToneDiameter = 14
	a.ToneDensity = 70
	a.ToneAngle = 30
	a.ToneScale = 1
	a.ToneProfiles[1] = core.ToneProfile{Density: 70, Angle: 30, Scale: 1, Pattern: 2}

	a.Items = append(a.Items, core.Item{
		Tool:        core.ToolTone,
		Points:      []core.Pt{{X: 100, Y: 100}, {X: 500, Y: 420}, {X: 900, Y: 740}},
		Widths:      []float64{14, 14, 14},
		Color:       core.RGB(0, 0, 0),
		ToneSet:     true,
		TonePattern: 2,
		ToneDensity: 70,
		ToneAngle:   30,
		ToneScale:   1,
		Seq:         9,
		Box:         core.Rect{X: 90, Y: 90, W: 820, H: 660},
	})
	a.Tone = core.NewImage(a.Layer.W, a.Layer.H)
	a.renderToneLayer()

	a.Tool = core.ToolLiquify
	a.LiquifyDiameter = 50
	a.beginAnnotation(core.Pt{X: 700, Y: 900}, 1, false)
	for i := 1; i <= 12; i++ {
		a.PointerMove(core.Pt{X: 700 - float64(i)*20, Y: 900 - float64(i)*45}, 1, false)
	}
	a.PointerUp(core.Pt{X: 460, Y: 360}, 1, false)
	a.Commit()

	warp := a.toneWarpMap()
	full := core.NewImage(a.Tone.W, a.Tone.H)
	for i := range a.Items {
		it := a.Items[i]
		if it.Tool != core.ToolTone {
			continue
		}
		pts := it.Points
		if m, ok := warp[it.Seq]; ok && len(m) == len(it.Points) {
			pts = m
		}
		cp := it
		cp.Points = pts
		core.RenderItem(&cp, full, a.Src, a.TextR)
	}
	if d := countDiffPixels(a.Tone, full, a.Tone.Bounds()); d != 0 {
		t.Fatalf("斜向稀疏网点液化后和全量重建差 %d 像素（糊边/破洞）", d)
	}
}

// 液化提笔后网点只重画被推动的那一小块，结果必须和整层重建逐像素一致：
// 否则没被推动的网点边上会出现接缝（局部重画漏了/多了一颗点）。
func TestLiquifyTonePartialRebuildMatchesFull(t *testing.T) {
	a := newTestApp(t)
	a.TonePattern = 2
	a.ToneDiameter = 24
	a.ToneDensity = 60
	a.ToneAngle = 45
	a.ToneScale = 1
	a.ToneProfiles[1] = core.ToneProfile{Density: 60, Angle: 45, Scale: 1, Pattern: 2}

	a.Color = core.RGB(0, 0, 0)
	drawToneForTest(a, 620, 380) // 会被液化推到的带
	drawToneForTest(a, 620, 760) // 远处的带，不能被碰
	preTone := a.Tone.Clone()
	far := a.Items[1].Box

	a.Tool = core.ToolLiquify
	a.LiquifyDiameter = 80
	a.beginAnnotation(core.Pt{X: 620, Y: 500}, 1, false)
	for i := 1; i <= 6; i++ {
		a.PointerMove(core.Pt{X: 620, Y: 500 - float64(i)*24}, 1, false)
	}
	a.PointerUp(core.Pt{X: 620, Y: 356}, 1, false)
	a.Commit()

	// 1) 远处的网点一个像素都不能动
	if d := countDiffPixels(a.Tone, preTone, far.Expand(6)); d != 0 {
		t.Fatalf("液化碰到了没被推动的网点: %d 像素", d)
	}

	// 2) 整层必须等于"按映射几何全量重建"的结果
	warp := a.toneWarpMap()
	full := core.NewImage(a.Tone.W, a.Tone.H)
	for i := range a.Items {
		it := a.Items[i]
		if it.Tool != core.ToolTone {
			continue
		}
		pts := it.Points
		if m, ok := warp[it.Seq]; ok && len(m) == len(it.Points) {
			pts = m
		}
		cp := it
		cp.Points = pts
		core.RenderItem(&cp, full, a.Src, a.TextR)
	}
	if d := countDiffPixels(a.Tone, full, a.Tone.Bounds()); d != 0 {
		t.Fatalf("局部重画和整层重建不一致: %d 像素（会有接缝）", d)
	}
}
