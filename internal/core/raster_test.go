package core

import (
	"math"
	"testing"
)

func TestStrokeRectKeepsInteriorClean(t *testing.T) {
	im := NewImage(200, 200)
	im.Fill(RGB(255, 255, 255))
	red := RGB(220, 40, 40)
	im.StrokeRoundRectF(FRect{20, 20, 160, 120}, 0, 3, red)

	// 边框上应命中红色
	if c := im.At(20, 80); c.R < 200 || c.G > 80 {
		t.Fatalf("左边框颜色不对: %+v", c)
	}
	// 内部应保持白色
	if c := im.At(100, 80); c.R < 250 || c.G < 250 || c.B < 250 {
		t.Fatalf("内部被填充了: %+v", c)
	}
	// 外部也应保持白色
	if c := im.At(5, 80); c.R < 250 || c.G < 250 {
		t.Fatalf("外部被污染: %+v", c)
	}
}

func TestFillCircleAA(t *testing.T) {
	im := NewImage(100, 100)
	im.Fill(RGB(0, 0, 0))
	im.FillCircle(50, 50, 30, RGB(255, 255, 255))
	if c := im.At(50, 50); c.R < 250 {
		t.Fatalf("圆心应为白色: %+v", c)
	}
	if c := im.At(5, 5); c.R > 5 {
		t.Fatalf("圆外应为黑色: %+v", c)
	}
}

func TestFillContoursKeepsHoles(t *testing.T) {
	im := NewImage(100, 100)
	im.Fill(RGB(255, 255, 255))
	outer := []Pt{{20, 20}, {80, 20}, {80, 80}, {20, 80}}
	inner := []Pt{{40, 40}, {40, 60}, {60, 60}, {60, 40}}
	im.FillContours([][]Pt{outer, inner}, RGB(0, 0, 0))

	if c := im.At(30, 50); c.R > 20 {
		t.Fatalf("外环应被填充: %+v", c)
	}
	if c := im.At(50, 50); c.R < 240 {
		t.Fatalf("内孔不应被填充: %+v", c)
	}
	if c := im.At(10, 50); c.R < 240 {
		t.Fatalf("轮廓外不应被填充: %+v", c)
	}
}

func TestPressureCurveMonotonic(t *testing.T) {
	last := -1.0
	for i := 0; i <= 100; i++ {
		v := PressureCurve(float64(i)/100, 4.24)
		if v < last-1e-9 {
			t.Fatalf("压力曲线不单调: p=%.2f v=%.3f last=%.3f", float64(i)/100, v, last)
		}
		last = v
	}
	if PressureCurve(1, 4.24) != 1 || PressureCurve(0, 4.24) != 0 {
		t.Fatal("压力曲线端点错误")
	}
}

func TestStabilizerSmoothsCoordinates(t *testing.T) {
	s := NewStabilizer(DefaultPressureSettings())
	out := s.Begin(RawSample{P: Pt{0, 0}, Pressure: 1})
	if len(out) != 1 {
		t.Fatal("首点应立即输出")
	}
	var lastX float64
	jitter := 0.0
	for i := 1; i <= 60; i++ {
		x := float64(i) + jitter
		jitter = -jitter + 0.9
		out := s.Push(RawSample{P: Pt{x, 0}, Pressure: 0.5})
		for _, o := range out {
			if o.P.X < lastX-0.01 {
				t.Fatalf("平滑后的坐标不应回退: %.2f < %.2f", o.P.X, lastX)
			}
			lastX = o.P.X
		}
	}
}

func TestPressureAffectsWidth(t *testing.T) {
	p := Preset(BrushInk)
	w1 := p.SizeForPressure(0.15, 20)
	w2 := p.SizeForPressure(0.95, 20)
	if !(w1 < w2) {
		t.Fatalf("压力应使笔迹变宽: %.2f vs %.2f", w1, w2)
	}
	if math.Abs(p.SizeForPressure(1, 20)-20*p.TipScale) > 1e-9 {
		t.Fatal("满压应达到标称直径")
	}
}

// 整条链路：设备最轻一档（0.05）→ 稳定器死区 → 1px 笔径。
// 死区只在稳定器里做一次，SizeForPressure 不再二次切压力。
func TestLightPressureReachesOnePixel(t *testing.T) {
	st := NewStabilizer(DefaultPressureSettings())
	nodes := st.Begin(RawSample{P: Pt{0, 0}, Pressure: 0.05})
	if len(nodes) != 1 {
		t.Fatal("首点应立即输出")
	}
	for _, kind := range []BrushKind{BrushInk, BrushPencil} {
		p := Preset(kind)
		for _, base := range []float64{10, 35.6, 60} {
			w := p.SizeForPressure(nodes[0].Pressure, base)
			if w < 1 || w > 1.05 {
				t.Fatalf("%s base=%.1f 最轻压力笔径 %.4f，应贴 1px", p.Name, base, w)
			}
			if p.SizeForPressure(1, base) < 1 {
				t.Fatalf("%s 满压笔径小于 1px", p.Name)
			}
		}
	}
}

// 尺寸映射必须严格单调、连续：0.06 附近不能再出现平台。
func TestSizeForPressureSmooth(t *testing.T) {
	p := Preset(BrushInk)
	prev := 0.0
	for i := 1; i <= 100; i++ {
		w := p.SizeForPressure(float64(i)/100, 40)
		if w <= prev {
			t.Fatalf("压力 %.2f 处笔径没有变大: %.4f <= %.4f", float64(i)/100, w, prev)
		}
		if prev > 0 && w-prev > 1.2 {
			t.Fatalf("压力 %.2f 处笔径跳变 %.2fpx", float64(i)/100, w-prev)
		}
		prev = w
	}
}

func TestMosaicCopiesAverageColor(t *testing.T) {
	src := NewImage(60, 60)
	src.Fill(RGB(10, 10, 10))
	for y := 0; y < 30; y++ {
		for x := 0; x < 30; x++ {
			src.Set(x, y, RGB(250, 250, 250))
		}
	}
	layer := NewImage(60, 60)
	item := Item{Tool: ToolMosaic, Start: Pt{0, 0}, End: Pt{60, 60}, Width: 8}
	drawMosaic(layer, src, &item)
	if c := layer.At(10, 10); c.R < 200 {
		t.Fatalf("马赛克应保留左上角亮块: %+v", c)
	}
	if c := layer.At(45, 45); c.R > 60 {
		t.Fatalf("马赛克应保留右下角暗块: %+v", c)
	}
}
