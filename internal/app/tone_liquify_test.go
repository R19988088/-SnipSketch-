package app

import (
	"testing"
	"time"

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
// 液化拖动期、还没松手时，网点就必须是"按当前位移场几何重画"的清晰图样，
// 不能先用双线性把网点像素搬过去、等提笔再还原重画。否则用户看到的是
// 先糊/先扭一下再跳回清晰图样，和 picSSS 的 0 延迟不一致。
func TestLiquifyTonePreviewIsGeometricBeforePointerUp(t *testing.T) {
	a := newTestApp(t)
	a.TonePattern = 2
	a.ToneDiameter = 24
	a.ToneDensity = 60
	a.ToneAngle = 45
	a.ToneScale = 1
	a.ToneProfiles[1] = core.ToneProfile{Density: 60, Angle: 45, Scale: 1, Pattern: 2}

	drawToneForTest(a, 620, 380)
	if len(a.Items) == 0 || a.Items[len(a.Items)-1].Tool != core.ToolTone {
		t.Fatal("测试网点没画出来")
	}

	a.Tool = core.ToolLiquify
	a.LiquifyDiameter = 90
	a.beginAnnotation(core.Pt{X: 620, Y: 520}, 1, false)
	a.PointerMove(core.Pt{X: 620, Y: 470}, 1, false)
	a.PointerMove(core.Pt{X: 620, Y: 420}, 1, false)

	// 拖动中：预览几何必须至少有一条网点动了
	if len(a.liqTonePreview) == 0 {
		t.Fatal("拖动期没有网点几何预览")
	}

	// 按拖动期的映射几何全量重建一份参考图，拖动中的 Tone 必须逐像素等于它。
	warp := a.toneWarpMap()
	if warp == nil {
		warp = make(map[uint64][]core.Pt)
	}
	for seq, pts := range a.liqTonePreview {
		warp[seq] = pts
	}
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
		t.Fatalf("拖动期网点不是几何重画：和当前映射全量重建差 %d 像素（还是双线性预览）", d)
	}

	// 松手后不允许再靠"还原快照"把网点改回来：此时 Tone 必须仍然等于同一张几何图。
	a.PointerUp(core.Pt{X: 620, Y: 380}, 1, false)
	a.Commit()
	full2 := core.NewImage(a.Tone.W, a.Tone.H)
	warp2 := a.toneWarpMap()
	for i := range a.Items {
		it := a.Items[i]
		if it.Tool != core.ToolTone {
			continue
		}
		pts := it.Points
		if m, ok := warp2[it.Seq]; ok && len(m) == len(it.Points) {
			pts = m
		}
		cp := it
		cp.Points = pts
		core.RenderItem(&cp, full2, a.Src, a.TextR)
	}
	if d := countDiffPixels(a.Tone, full2, a.Tone.Bounds()); d != 0 {
		t.Fatalf("松手后网点和几何重建差 %d 像素", d)
	}
}

func TestLiquifyToneSecondPassStartsFromFirstResult(t *testing.T) {
	a := newTestApp(t)
	a.TonePattern = 2
	a.ToneDiameter = 24
	a.ToneDensity = 60
	a.ToneAngle = 45
	a.ToneScale = 1
	a.ToneProfiles[1] = core.ToneProfile{Density: 60, Angle: 45, Scale: 1, Pattern: 2}
	drawToneForTest(a, 620, 380)

	// 第一笔液化：把网点推到中间位置并提交。
	a.Tool = core.ToolLiquify
	a.LiquifyDiameter = 120
	a.beginAnnotation(core.Pt{X: 620, Y: 420}, 1, false)
	a.PointerMove(core.Pt{X: 620, Y: 390}, 1, false)
	a.PointerUp(core.Pt{X: 620, Y: 380}, 1, false)
	a.Commit()
	prior := a.toneWarpMap()
	if len(prior) == 0 {
		t.Fatal("第一笔液化没有记录网点几何")
	}

	// 第二笔液化刚拖第一步时，网点必须从第一笔的结果继续，不能先回到原始位置。
	a.Tool = core.ToolLiquify
	a.LiquifyDiameter = 120
	a.beginAnnotation(core.Pt{X: 620, Y: 400}, 1, false)
	a.PointerMove(core.Pt{X: 620, Y: 360}, 1, false)

	full := core.NewImage(a.Tone.W, a.Tone.H)
	for i := range a.Items {
		it := a.Items[i]
		if it.Tool != core.ToolTone {
			continue
		}
		base := it.Points
		if m, ok := prior[it.Seq]; ok && len(m) == len(it.Points) {
			base = m
		}
		pts := make([]core.Pt, len(base))
		for k := range base {
			pts[k] = a.liquifyField.MapPoint(base[k])
		}
		cp := it
		cp.Points = pts
		core.RenderItem(&cp, full, a.Src, a.TextR)
	}
	if d := countDiffPixels(a.Tone, full, a.Tone.Bounds()); d != 0 {
		t.Fatalf("第二笔液化第一步和「第一笔结果 + 新位移场」差 %d 像素（网点跳回了最早位置）", d)
	}
}

func TestLiquifyTonePreviewFrameCost(t *testing.T) {
	a := newTestApp(t)
	a.TonePattern = 2
	a.ToneDiameter = 24
	a.ToneDensity = 60
	a.ToneAngle = 45
	a.ToneScale = 1
	a.ToneProfiles[1] = core.ToneProfile{Density: 60, Angle: 45, Scale: 1, Pattern: 2}
	a.Tone = core.NewImage(a.Layer.W, a.Layer.H)
	for s := 0; s < 10; s++ {
		var pts []core.Pt
		widths := make([]float64, 0, 40)
		for k := 0; k < 40; k++ {
			pts = append(pts, core.Pt{X: 120 + float64(s)*90, Y: 100 + float64(k)*12})
			widths = append(widths, 28)
		}
		a.Items = append(a.Items, core.Item{
			Tool:        core.ToolTone,
			Points:      pts,
			Widths:      widths,
			Color:       core.RGB(0, 0, 0),
			ToneSet:     true,
			TonePattern: 2,
			ToneDensity: 60,
			ToneAngle:   45,
			ToneScale:   1,
			Seq:         uint64(s + 1),
		})
		it := &a.Items[len(a.Items)-1]
		it.Box = core.ToneBounds(it)
	}
	a.renderToneLayer()
	a.Tool = core.ToolLiquify
	a.LiquifyDiameter = 463
	a.LiqStrength = 1
	a.LiquifyMode = 0
	a.beginAnnotation(core.Pt{X: 560, Y: 600}, 1, false)
	const n = 24
	start := time.Now()
	var moveTotal, commitTotal time.Duration
	for i := 0; i < n; i++ {
		t0 := time.Now()
		a.PointerMove(core.Pt{X: 560 + float64(i)*8, Y: 600 - float64(i)*20}, 1, false)
		moveTotal += time.Since(t0)
		t0 = time.Now()
		a.Commit()
		commitTotal += time.Since(t0)
	}
	per := time.Since(start) / n
	t.Logf("网点液化预览 %d 帧：平均 %v（PointerMove %v，Commit %v）", n, per, moveTotal/n, commitTotal/n)
	if per > 30*time.Millisecond {
		t.Errorf("网点液化预览平均 %v，超过 30ms", per)
	}
	// 拖动到最后一帧、还没松手：整层必须等于当前预览几何全量重建。
	// 多笔网点、长距离拖动时会跨很多 256px 瓦片，漏掉任何一块都会在图上留方形缺口。
	warp := a.toneWarpMap()
	if warp == nil {
		warp = make(map[uint64][]core.Pt)
	}
	for seq, pts := range a.liqTonePreview {
		warp[seq] = pts
	}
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
		t.Fatalf("长距离拖动后网点预览和几何重建差 %d 像素（tile 缺口）", d)
	}
}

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
