package core

import (
	"math"
	"testing"
)

// TestToneScaleChangesOutput 确认网点的 Scale 参数真的改变网屏密度：
// Scale 越大，周期越长、点越少，落墨像素应明显减少。
func TestToneScaleChangesOutput(t *testing.T) {
	pts := []Pt{{X: 10, Y: 50}, {X: 190, Y: 50}}
	widths := []float64{16, 16}
	ink := RGB(0, 0, 0)

	count := func(scale float64) int {
		im := NewImage(200, 100)
		prof := DefaultToneProfile()
		prof.Scale = scale
		ToneApply(im, pts, widths, prof, ink)
		n := 0
		for y := 0; y < 100; y++ {
			for x := 0; x < 200; x++ {
				if im.At(x, y).A > 16 {
					n++
				}
			}
		}
		return n
	}

	fine, coarse := count(0.5), count(4.0)
	if fine <= coarse {
		t.Fatalf("scale 0.5 落墨 %d 像素，scale 4 落墨 %d，应当更密", fine, coarse)
	}
}

// TestToneFollowsInkColor 确认网点用当前笔色落墨，而不是固定黑/白。
func TestToneFollowsInkColor(t *testing.T) {
	im := NewImage(80, 80)
	ToneApply(im, []Pt{{X: 10, Y: 40}, {X: 70, Y: 40}}, []float64{14, 14}, DefaultToneProfile(), RGB(239, 68, 68))

	hit := false
	for y := 0; y < 80 && !hit; y++ {
		for x := 0; x < 80; x++ {
			c := im.At(x, y)
			if c.A > 120 && c.R > 200 && c.G < 120 && c.B < 120 {
				hit = true
				break
			}
		}
	}
	if !hit {
		t.Fatalf("网点没有跟随红色笔色")
	}
}

// TestLiqHardnessChangesOutput 确认液化 hardness 真的改变位移场分布：
// 硬边范围越大，半径内侧的位移越接近中心位移。
func TestLiqHardnessChangesOutput(t *testing.T) {
	src := NewImage(200, 200)
	for y := 0; y < 200; y++ {
		for x := 0; x < 200; x++ {
			src.Set(x, y, RGB(0, 0, 0))
		}
	}

	run := func(hard float64) float64 {
		dst := src.Clone()
		f := NewLiquifyField(200, 200)
		f.Step(src, dst, 100, 100, 40, 40*hard, 8, 0, 1, 0, false)
		// 取半径内侧 r=20 的位移（中心 (100,100)）
		return float64(f.Dx[100*200+120])
	}

	soft, hardV := math.Abs(run(0.0)), math.Abs(run(0.95))
	if soft == hardV {
		t.Fatalf("hardness 0 与 0.95 的位移场一致")
	}
	if hardV <= soft {
		t.Fatalf("hardness 0.95 的 r=20 位移 %.3f 应大于 hardness 0 的 %.3f", hardV, soft)
	}
}
