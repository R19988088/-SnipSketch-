package core

import (
	"math"
	"testing"
	"time"
)

// 真实笔最轻一档只有 0.02~0.05，不能被死区吞成不出墨；
// 大笔径下它也必须落到 1px，而不是 6~10px。
func TestTinyPressureStaysVisible(t *testing.T) {
	for _, kind := range []BrushKind{BrushInk, BrushPencil} {
		m := NewMask(80, 64)
		dst := NewImage(80, 64)
		s := NewStroke(m, dst, 0, 0, kind, RGBA(0, 0, 0, 255), 60, DefaultPressureSettings(), 11)
		s.Begin(Pt{40, 32}, 0.02, 0)
		// 允许极小的取整误差：目标是"看起来就是 1px"，不是数学上的 1.000
		if s.LastDiameter() > 1.02 {
			t.Fatalf("%s 最轻压力笔径 %.3f，应为 1px", Preset(kind).Name, s.LastDiameter())
		}
		visible := false
		for _, v := range dst.Pix {
			if v>>24 != 0 {
				visible = true
				break
			}
		}
		if !visible {
			t.Fatalf("%s 最轻压力完全不出墨", Preset(kind).Name)
		}
	}
}

// 大跳跃曾经让一次 Move 盖几千个章、几千万像素，消息队列直接卡死。
// 这里用极端坐标守住"单事件像素预算"。
func TestHugeJumpStaysCheap(t *testing.T) {
	m := NewMask(1920, 1080)
	dst := NewImage(1920, 1080)
	s := NewStroke(m, dst, 0, 0, BrushInk, RGBA(255, 0, 0, 255), 40, DefaultPressureSettings(), 7)
	s.Begin(Pt{0, 0}, 1, 0)

	start := time.Now()
	s.Move(Pt{5000, 5000}, 1, 10)
	elapsed := time.Since(start)
	if elapsed > 30*time.Millisecond {
		t.Fatalf("一次大跳跃耗时 %v，超过预算", elapsed)
	}
	if dst.Pix[0]>>24 == 0 {
		t.Fatal("落笔点应该被画上")
	}
}

// NaN/Inf 坐标或压力不能进循环，也不能 panic。
func TestNonFiniteInputIsIgnored(t *testing.T) {
	m := NewMask(64, 64)
	s := NewStroke(m, NewImage(64, 64), 0, 0, BrushPencil, RGBA(0, 0, 0, 255), 10, DefaultPressureSettings(), 1)
	s.Begin(Pt{10, 10}, 1, 0)
	s.Move(Pt{math.NaN(), 10}, 0.5, 5)
	s.Move(Pt{math.Inf(1), math.Inf(-1)}, math.NaN(), 6)
	s.Move(Pt{20, 20}, math.Inf(1), 7)
	s.End(nil, 0, 8)
}

// 正常移动仍然要连续，不能因为限步而断线。
func TestNormalStrokeStaysContinuous(t *testing.T) {
	m := NewMask(256, 64)
	dst := NewImage(256, 64)
	s := NewStroke(m, dst, 0, 0, BrushInk, RGBA(0, 0, 0, 255), 6, DefaultPressureSettings(), 3)
	s.Begin(Pt{10, 32}, 0.5, 0)
	for i := 0; i < 8; i++ {
		s.Move(Pt{200, 32}, 0.9, int64(20+i*8))
	}
	// 起笔处有收尖（taper），从 20px 之后检查连续性
	for x := 20; x < 198; x++ {
		if dst.Pix[32*dst.W+x]>>24 == 0 {
			vals := ""
			for xx := maxInt(16, x-4); xx <= x+4 && xx < m.W; xx++ {
				vals += itoa(xx) + ":" + itoa(int(dst.Pix[32*dst.W+xx]>>24)) + " "
			}
			t.Fatalf("x=%d 处断线了 (%s)", x, vals)
		}
	}
}

// 压力一路升上去，笔径只能跟着变粗：中间不能因为两级压力地板叠加而回落。
func TestStrokeDiameterRisesWithPressure(t *testing.T) {
	m := NewMask(700, 120)
	s := NewStroke(m, NewImage(700, 120), 0, 0, BrushInk, RGBA(0, 0, 0, 255), 30, DefaultPressureSettings(), 3)
	s.Begin(Pt{10, 60}, 0.02, 0)
	prev := s.LastDiameter()
	for i := 1; i <= 40; i++ {
		p := 0.02 + 0.9*float64(i)/40
		s.Move(Pt{10 + float64(i)*15, 60}, p, int64(i))
		d := s.LastDiameter()
		if d < prev-0.6 {
			t.Fatalf("压力升到 %.2f 时笔径回落: %.2f < %.2f", p, d, prev)
		}
		prev = d
	}
	if prev < 18 {
		t.Fatalf("接近满压时笔径只有 %.2f，压力没有真正生效", prev)
	}
}

// 压力不变、笔在移动时，笔径必须稳：不允许中间突然变细再变粗。
func TestStrokeDiameterStableAtConstantPressure(t *testing.T) {
	m := NewMask(700, 120)
	s := NewStroke(m, NewImage(700, 120), 0, 0, BrushInk, RGBA(0, 0, 0, 255), 30, DefaultPressureSettings(), 5)
	s.Begin(Pt{10, 60}, 0.5, 0)
	minD, maxD := 1e9, 0.0
	for i := 1; i <= 40; i++ {
		s.Move(Pt{10 + float64(i)*15, 60}, 0.5, int64(i))
		if i < 10 {
			continue // 前几拍是滤波器从起笔值收敛的过程
		}
		d := s.LastDiameter()
		if d < minD {
			minD = d
		}
		if d > maxD {
			maxD = d
		}
	}
	if maxD-minD > 0.6 {
		t.Fatalf("恒定压力下笔径在 %.2f~%.2f 之间抖动", minD, maxD)
	}
}

// 20% 压力不能被两道地板吞成 1px：这是"压力不稳 / 压力无效"的核心回归点。
func TestModeratePressureIsNotSwallowed(t *testing.T) {
	m := NewMask(120, 120)
	s := NewStroke(m, NewImage(120, 120), 0, 0, BrushInk, RGBA(0, 0, 0, 255), 30, DefaultPressureSettings(), 9)
	s.Begin(Pt{60, 60}, 0.2, 0)
	if d := s.LastDiameter(); d < 1.8 {
		t.Fatalf("30px 笔在 20%% 压力下只有 %.2fpx", d)
	}
}
