package core

import (
	"math"
	"testing"
)

// PM_lut 必须真的读进来（尺寸不对或解码失败时 mixing 会静默退回线性）。
func TestPigmentTableIsLoaded(t *testing.T) {
	pigmentInit()
	if !pigmentOK {
		t.Fatalf("PM_lut.bin 没读进来（%d 字节，应为 %d）", len(pigmentTable), pigmentBytes)
	}
	if len(pigmentLUT) != pigmentBytes/2 {
		t.Fatalf("半精度解码数量不对: %d", len(pigmentLUT))
	}
	ks, la := pigmentChannels([3]float64{0.5, 0.5, 0.5})
	if la <= 0 {
		t.Fatalf("灰色没有任何颜料浓度: %v", la)
	}
	s := 0.0
	for _, v := range ks {
		s += v
	}
	if s <= 0 {
		t.Fatalf("灰色 K/S 全为 0，表没读到")
	}
}

// PhotoCraft 的参考断言：黄 + 蓝 = 绿，线性混色只会得到灰。
func TestPigmentYellowBlueMakesGreen(t *testing.T) {
	yellow := [3]float64{1, 1, 0}
	blue := [3]float64{0, 0, 1}
	half := pigmentLerp(yellow, blue, 0.5)
	if !(half[1] > half[0] && half[1] > half[2]) {
		t.Fatalf("黄+蓝没出绿: %v", half)
	}
	linear := [3]float64{0.5, 0.5, 0.5}
	if math.Abs(half[1]-linear[1]) < 0.02 {
		t.Fatalf("结果和线性混色一样，颜料模型没生效: %v", half)
	}
}

// 低混色量必须还是普通线性混色（faint paint 不跳色），两端要精确。
func TestPigmentLerpEdgesAreExact(t *testing.T) {
	from := [3]float64{0.9, 0.8, 0.1}
	to := [3]float64{0.1, 0.2, 0.9}
	if got := pigmentLerp(from, to, 0); got != from {
		t.Fatalf("t=0 不是起点: %v", got)
	}
	if got := pigmentLerp(from, to, 1); got != to {
		t.Fatalf("t=1 不是终点: %v", got)
	}
	small := pigmentLerp(from, to, 0.01)
	want := [3]float64{from[0] + (to[0]-from[0])*0.01, from[1] + (to[1]-from[1])*0.01, from[2] + (to[2]-from[2])*0.01}
	for i := 0; i < 3; i++ {
		if math.Abs(small[i]-want[i]) > 1e-9 {
			t.Fatalf("t=0.01 不是线性混色: %v vs %v", small, want)
		}
	}
}

// 混合画笔的默认混色必须走颜料模型：黄色笔画压在蓝底上应带出绿味。
func TestMixBrushUsesPigmentModel(t *testing.T) {
	im := NewImage(64, 64)
	im.Fill(RGB(20, 40, 200))
	p := DefaultMixParams()
	p.Blend = 0.45
	p.Persistence = 0
	it := mixItem([]Pt{{16, 32}, {48, 32}}, 16, RGB(240, 230, 30), p)
	MixReplay(im, it)
	c := im.At(32, 32)
	if c.G <= c.B || c.G <= 40 {
		t.Fatalf("黄笔压蓝底没有出绿味: %v", c)
	}
}
