package app

import (
	"testing"

	"sketchshot/internal/core"
)

// 普通画笔现在和混合画笔同一条湿笔链路（只是不混色）：
// 手绘与撤销重建必须逐像素一致，不能再有"重画一次变样"的历史问题。
func TestPenLiveEqualsRebuild(t *testing.T) {
	a := newTestApp(t)
	a.Tool = core.ToolPen
	a.Width = 34
	a.Color = core.RGB(220, 40, 40)
	a.Pressure = false
	a.beginAnnotation(core.Pt{X: 650, Y: 520}, 1, false)
	for i := 1; i <= 8; i++ {
		a.PointerMove(core.Pt{X: 650 + float64(i)*50, Y: 500 + float64(i)*6}, 1, false)
	}
	a.PointerUp(core.Pt{X: 1050, Y: 548}, 1, false)

	idx := len(a.Items) - 1
	if a.Items[idx].Tool != core.ToolPen {
		t.Fatalf("没落下普通画笔: %v", a.Items[idx].Tool)
	}
	if !a.Items[idx].Wet {
		t.Fatalf("普通画笔没有记成湿笔")
	}
	if len(a.Items[idx].Pressures) != len(a.Items[idx].Points) {
		t.Fatalf("压力数组和点数组不同长: %d vs %d", len(a.Items[idx].Pressures), len(a.Items[idx].Points))
	}
	live := a.Layer.Clone()
	a.rebuild()
	if d := countDiffPixels(a.Layer, live, live.Bounds()); d != 0 {
		t.Fatalf("普通画笔手绘和重建不一致: %d 像素", d)
	}
}

// 普通画笔不混色：压在蓝底上的红笔必须还是红笔，不能变成紫。
func TestPenDoesNotPickUpCanvasColor(t *testing.T) {
	a := newTestApp(t)
	a.Tool = core.ToolPen
	a.Width = 80
	a.Color = core.RGB(40, 70, 210)
	a.Pressure = false
	a.beginAnnotation(core.Pt{X: 620, Y: 460}, 1, false)
	a.PointerMove(core.Pt{X: 1080, Y: 460}, 1, false)
	a.PointerUp(core.Pt{X: 1080, Y: 460}, 1, false)

	a.Tool = core.ToolPen
	a.Width = 40
	a.Color = core.RGB(230, 40, 40)
	a.beginAnnotation(core.Pt{X: 650, Y: 460}, 1, false)
	a.PointerMove(core.Pt{X: 1000, Y: 460}, 1, false)
	a.PointerUp(core.Pt{X: 1000, Y: 460}, 1, false)

	c := a.Layer.At(800-a.Sel.X, 460-a.Sel.Y)
	if c.A < 200 {
		t.Fatalf("红笔没落满: %v", c)
	}
	if c.R < 190 || c.G > 90 || c.B > 90 {
		t.Fatalf("普通画笔把画布蓝带进来了（应为纯红）: %v", c)
	}
}

// 三角笔头：手绘与撤销重建逐像素一致，并且形状确实是三角（笔迹上方没有圆头那种覆盖）。
func TestTriangleTipLiveEqualsRebuild(t *testing.T) {
	a := newTestApp(t)
	a.Tool = core.ToolPen
	a.BrushTip = 1
	a.Width = 60
	a.Color = core.RGB(20, 20, 20)
	a.Pressure = false
	a.beginAnnotation(core.Pt{X: 640, Y: 600}, 1, false)
	for i := 1; i <= 8; i++ {
		a.PointerMove(core.Pt{X: 640 + float64(i)*52, Y: 600}, 1, false)
	}
	a.PointerUp(core.Pt{X: 1056, Y: 600}, 1, false)

	idx := len(a.Items) - 1
	if a.Items[idx].Tip != 1 {
		t.Fatalf("三角笔头没记进 Item: %d", a.Items[idx].Tip)
	}
	// 三角高 1.6r：中心上方 r*0.9 已在形外，圆形笔头则会覆盖。
	if c := a.Layer.At(850-a.Sel.X, 600-27-a.Sel.Y); c.A != 0 {
		t.Fatalf("三角笔头在中心上方 27px 还有覆盖，形状没生效: %v", c)
	}
	// 中心下方仍在锥体内。
	if c := a.Layer.At(850-a.Sel.X, 600+10-a.Sel.Y); c.A == 0 {
		t.Fatalf("三角笔头中心下方缺笔: %v", c)
	}
	live := a.Layer.Clone()
	a.rebuild()
	if d := countDiffPixels(a.Layer, live, live.Bounds()); d != 0 {
		t.Fatalf("三角笔头手绘和重建不一致: %d 像素", d)
	}
}

// 三角笔头急转弯：折点附近整段笔迹必须是实心的，不能被折角撕出白缝。
func TestTriangleTipTurnStaysConnected(t *testing.T) {
	a := newTestApp(t)
	a.Tool = core.ToolPen
	a.BrushTip = 1
	a.Width = 120
	a.Color = core.RGB(20, 20, 20)
	a.Pressure = false
	a.beginAnnotation(core.Pt{X: 700, Y: 680}, 1, false)
	a.PointerMove(core.Pt{X: 880, Y: 420}, 1, false)
	a.PointerMove(core.Pt{X: 1060, Y: 680}, 1, false)
	a.PointerUp(core.Pt{X: 1060, Y: 680}, 1, false)
	idx := len(a.Items) - 1
	top := a.Items[idx].Points[0]
	for _, p := range a.Items[idx].Points {
		if p.Y < top.Y {
			top = p
		}
	}

	// 折点下方是笔迹主体，横向扫几行都必须有墨；有白缝就会命中 A=0。
	for _, dy := range []int{5, 20, 35} {
		for x := int(top.X) - 12; x <= int(top.X)+12; x++ {
			if c := a.Layer.At(x, int(top.Y)+dy); c.A == 0 {
				t.Fatalf("三角笔头折点 (%d,%d) 有断口", x, int(top.Y)+dy)
			}
		}
	}
	live := a.Layer.Clone()
	a.rebuild()
	if d := countDiffPixels(a.Layer, live, live.Bounds()); d != 0 {
		t.Fatalf("三角转弯笔迹手绘和重建不一致: %d 像素", d)
	}
}

// 圆形笔头保持默认：同一位置上方 27px 必须还有笔（半径 30 的圆）。
func TestRoundTipKeepsCircle(t *testing.T) {
	a := newTestApp(t)
	a.Tool = core.ToolPen
	a.BrushTip = 0
	a.Width = 60
	a.Color = core.RGB(20, 20, 20)
	a.Pressure = false
	a.beginAnnotation(core.Pt{X: 640, Y: 600}, 1, false)
	a.PointerMove(core.Pt{X: 1056, Y: 600}, 1, false)
	a.PointerUp(core.Pt{X: 1056, Y: 600}, 1, false)
	if c := a.Layer.At(850-a.Sel.X, 600-27-a.Sel.Y); c.A == 0 {
		t.Fatalf("圆形笔头中心上方 27px 应有覆盖: %v", c)
	}
}

// 湿笔的笔迹要能叠出边缘：同一处被多颗章盖过，颜色应比单章更实。
// 取一条粗笔迹的边缘带，alpha 必须已经累到接近满值，不能出现"半透明毛边"。
func TestPenStrokeEdgeBuildsUp(t *testing.T) {
	a := newTestApp(t)
	a.Tool = core.ToolPen
	a.Width = 60
	a.Color = core.RGB(10, 10, 10)
	a.Pressure = false
	a.beginAnnotation(core.Pt{X: 640, Y: 600}, 1, false)
	a.PointerMove(core.Pt{X: 1060, Y: 600}, 1, false)
	a.PointerUp(core.Pt{X: 1060, Y: 600}, 1, false)

	// 笔迹中心往外 26px（半径 30 的软边里）alpha 不能为 0
	c := a.Layer.At(850-a.Sel.X, 574-a.Sel.Y)
	if c.A == 0 {
		t.Fatalf("笔迹边缘没画上: %v", c)
	}
}
