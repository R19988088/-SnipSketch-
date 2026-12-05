package core

import "testing"

// 三角笔头：顶点朝下、底宽 1.8r、高 1.6r。
// 中心必须实心，顶点附近在形内，越出顶点/底边必须为 0。
func TestTriangleCoverageShape(t *testing.T) {
	const r = 20.0
	if c := triangleCoverage(0, 0, r, 1); c < 0.99 {
		t.Fatalf("三角中心没盖满: %v", c)
	}
	if c := triangleCoverage(0, r-1, r, 1); c <= 0 {
		t.Fatalf("顶点内侧应有覆盖: %v", c)
	}
	if c := triangleCoverage(0, r+3, r, 1); c != 0 {
		t.Fatalf("顶点外侧不该有覆盖: %v", c)
	}
	if c := triangleCoverage(0, -0.6*r-3, r, 1); c != 0 {
		t.Fatalf("底边外侧不该有覆盖: %v", c)
	}
	if c := triangleCoverage(0.8*r, -0.5*r, r, 1); c <= 0 {
		t.Fatalf("底角内侧应有覆盖: %v", c)
	}
	if c := triangleCoverage(1.2*r, -0.5*r, r, 1); c != 0 {
		t.Fatalf("底角外侧不该有覆盖: %v", c)
	}
}

func TestTipTrianglePointsLoop(t *testing.T) {
	pts := TipTrianglePoints(Pt{X: 10, Y: 20}, 10)
	if len(pts) != 4 {
		t.Fatalf("三角轮廓应是 4 点闭环: %d", len(pts))
	}
	if pts[0] != pts[3] {
		t.Fatalf("轮廓没闭合: %v vs %v", pts[0], pts[3])
	}
	if pts[0].Y <= pts[1].Y || pts[0].Y <= pts[2].Y {
		t.Fatalf("顶点应朝下（Y 最大）: %v", pts)
	}
}

// 宽三角笔 + 高频小步（每步 3px、小于落章间距）也必须一路落墨。
// 旧实现 steps=floor(dist/step)=0 时直接返回空，lastStamp 还每帧前移，
// 笔迹会停在起笔处——这正是宽笔"画着画着断了/只剩一个角"的来源。
func TestTriangleShortSegmentsStillPaint(t *testing.T) {
	im := NewImage(600, 400)
	it := Item{Tool: ToolPen, Brush: BrushInk, Color: RGB(0, 0, 0), Width: 232, Opacity: 1, Tip: 1}
	it.Points = append(it.Points, Pt{X: 100, Y: 200})
	it.Widths = append(it.Widths, 232)
	it.Pressures = append(it.Pressures, 1)
	for i := 1; i <= 100; i++ {
		it.Points = append(it.Points, Pt{X: 100 + float64(i)*3, Y: 200})
		it.Widths = append(it.Widths, 232)
		it.Pressures = append(it.Pressures, 1)
	}
	RenderItem(&it, im, nil, nil)
	if im.At(250, 200).A == 0 {
		t.Fatal("宽三角笔的小步移动没有落墨（笔迹断在起笔处）")
	}
	if im.At(300, 200).A == 0 {
		t.Fatal("宽三角笔的小步移动没有走到中段")
	}
}

// 重绘的起始章必须用第一个节点的宽度。起笔压力是 0.01 时第一颗章很细，
// 若用最后一个节点的宽度重建，撤销后起笔会突然变成整条粗笔。
func TestWetReplayUsesFirstWidth(t *testing.T) {
	im := NewImage(200, 200)
	it := Item{Tool: ToolPen, Brush: BrushInk, Color: RGB(0, 0, 0), Width: 200, Opacity: 1, Tip: 0}
	it.Points = []Pt{{100, 100}, {100, 100}}
	it.Widths = []float64{2, 200}
	it.Pressures = []float64{0.01, 1}
	WetReplay(im, &it)
	if im.At(100, 90).A != 0 {
		t.Fatal("重绘起始章用了最后一个节点的宽度，起笔被放大")
	}
}
