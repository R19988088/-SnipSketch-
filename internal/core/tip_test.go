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
