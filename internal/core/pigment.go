package core

// 颜料混色：把两支颜色按 Kubelka-Munk 颜料模型搅在一起，查 PhotoCraft 的
// `PM_lut.bin`（38 波段 K/S 响应，32×32×32 色立方，10 段叠在 z 轴）。
//
// 这是 PhotoCraft 的参考实现（crates/paint/src/pigment.rs）的 Go 版：
//   lookup(rgb)  → 38 个波段的 K/S + 颜料浓度，三线性插值读表；
//   mix(a,b,t)   → 两色 K/S 按 t 加权，反算反射率，积分成 XYZ 再回 sRGB；
//   lerp(a,b,t)  → t 很小时就是普通线性混色，t 升高后平滑过渡到颜料混色。
//
// 混合画笔只在"一批印章"调一次色，所以这里不做逐像素预算，也不需要缓存表。

import (
	_ "embed"
	"math"
	"sync"
)

//go:embed assets/PM_lut.bin
var pigmentTable []byte

const (
	pigmentGrid  = 32
	pigmentBands = 10
	pigmentBytes = pigmentGrid * pigmentGrid * pigmentGrid * pigmentBands * 4 * 2
)

// pmCMF 是 CIE 1931 三刺激值，一行一个波段。
var pmCMF = [38][3]float64{
	{6.4692e-05, 1.8443e-06, 0.0003050171},
	{0.0002194099, 6.2053e-06, 0.0010368067},
	{0.0011205744, 3.10096e-05, 0.005313136},
	{0.0037666134, 0.0001047484, 0.017954393},
	{0.011880553, 0.0003536405, 0.057077582},
	{0.023286443, 0.0009514714, 0.11365162},
	{0.034559418, 0.0022822632, 0.17335873},
	{0.03722379, 0.004207329, 0.19620657},
	{0.032418376, 0.0066887984, 0.18608238},
	{0.021233205, 0.009888396, 0.13995047},
	{0.010490991, 0.015249452, 0.08917453},
	{0.0032958376, 0.02141831, 0.04789621},
	{0.0005070352, 0.033422932, 0.028145626},
	{0.0009486742, 0.051310014, 0.016137662},
	{0.006273718, 0.070402084, 0.0077591019},
	{0.016864624, 0.08783871, 0.004296148},
	{0.028689649, 0.094249054, 0.002005509},
	{0.042674812, 0.09795667, 0.0008614711},
	{0.05625475, 0.09415218, 0.0003690387},
	{0.0694704, 0.086781024, 0.0001914287},
	{0.08305315, 0.078856534, 0.0001495556},
	{0.0861261, 0.063526703, 0.0000923109},
	{0.090466134, 0.053741417, 0.0000681349},
	{0.08500387, 0.042646064, 0.0000288264},
	{0.07090667, 0.03161735, 0.0000157672},
	{0.050628892, 0.020885206, 0.0000039406},
	{0.03547396, 0.01386011, 0.000001584},
	{0.021468211, 0.0081026402, 0.0},
	{0.012516457, 0.0046301023, 0.0},
	{0.0068045816, 0.00249138, 0.0},
	{0.0034645658, 0.0012593034, 0.0},
	{0.0014976098, 0.0005416465, 0.0},
	{0.0007697005, 0.0002779529, 0.0},
	{0.0004073681, 0.0001471081, 0.0},
	{0.0001690104, 0.0000610327, 0.0},
	{0.0000952245, 0.0000343873, 0.0},
	{0.000049031, 0.000017706, 0.0},
	{0.00002, 0.000007221, 0.0},
}

var (
	pigmentOnce sync.Once
	pigmentLUT  []float32 // 半精度原始表解码一次，按 float32 读
	pigmentOK   bool
)

func pigmentInit() {
	pigmentOnce.Do(func() {
		if len(pigmentTable) != pigmentBytes {
			return
		}
		pigmentLUT = make([]float32, len(pigmentTable)/2)
		for i := range pigmentLUT {
			b := pigmentTable[i*2 : i*2+2]
			pigmentLUT[i] = halfToFloat(uint16(b[0]) | uint16(b[1])<<8)
		}
		pigmentOK = true
	})
}

// halfToFloat 把 IEEE half 解成 float32（按位拼，1.3M 个值解码只花几毫秒）。
func halfToFloat(h uint16) float32 {
	s := uint32(h&0x8000) << 16
	e := int32((h >> 10) & 0x1f)
	m := uint32(h & 0x3ff)
	if e == 0 {
		if m == 0 {
			return math.Float32frombits(s)
		}
		exp := int32(-14)
		for m&0x400 == 0 {
			m <<= 1
			exp--
		}
		m &= 0x3ff
		return math.Float32frombits(s | uint32(exp+127)<<23 | m<<13)
	}
	if e == 31 {
		return math.Float32frombits(s | 0x7f800000 | m<<13)
	}
	return math.Float32frombits(s | uint32(e-15+127)<<23 | m<<13)
}

// pigmentChannels 返回某个颜色的 38 波段 K/S + 颜料浓度（第 39 个）。
func pigmentChannels(rgb [3]float64) ([38]float64, float64) {
	pigmentInit()
	var ks [38]float64
	if !pigmentOK {
		return ks, 0
	}
	x := [3]float64{clampF(rgb[0], 0, 1) * 31, clampF(rgb[1], 0, 1) * 31, clampF(rgb[2], 0, 1) * 31}
	var lo [3]int
	var f [3]float64
	for i := 0; i < 3; i++ {
		lo[i] = int(math.Floor(x[i]))
		f[i] = x[i] - float64(lo[i])
	}
	var ch [40]float64
	for band := 0; band < pigmentBands; band++ {
		for dz := 0; dz < 2; dz++ {
			for dy := 0; dy < 2; dy++ {
				for dx := 0; dx < 2; dx++ {
					xx := mini(lo[0]+dx, 31)
					yy := mini(lo[1]+dy, 31)
					zz := mini(lo[2]+dz, 31) + band*32
					wx := 1 - f[0]
					if dx == 1 {
						wx = f[0]
					}
					wy := 1 - f[1]
					if dy == 1 {
						wy = f[1]
					}
					wz := 1 - f[2]
					if dz == 1 {
						wz = f[2]
					}
					w := wx * wy * wz
					off := ((zz*pigmentGrid+yy)*pigmentGrid + xx) * 4
					for c := 0; c < 4; c++ {
						if idx := band*4 + c; idx < 38 {
							ch[idx] += float64(pigmentLUT[off+c]) * w
						} else if idx == 38 {
							ch[38] += float64(pigmentLUT[off+c]) * w
						}
					}
				}
			}
		}
	}
	for i := 0; i < 38; i++ {
		v := math.Exp2(ch[i]) - 1
		if v < 0 {
			v = 0
		}
		ks[i] = v
	}
	return ks, clampF(ch[38], 0, 1)
}

// pigmentMix 按 Kubelka-Munk 把 from→to 以 t 混色，返回 sRGB（0..1）。
func pigmentMix(from, to [3]float64, t float64) [3]float64 {
	if t <= 0.000001 {
		return from
	}
	if t >= 0.999999 {
		return to
	}
	a, la := pigmentChannels(from)
	b, lb := pigmentChannels(to)
	wa := (1 - t) * (1 - t) * la
	wb := t * t * lb
	sum := wa + wb
	if sum <= 0.000001 {
		if t < 0.5 {
			return from
		}
		return to
	}
	var xyz [3]float64
	for band := 0; band < 38; band++ {
		ks := (a[band]*wa + b[band]*wb) / sum
		refl := 1 / (1 + ks + math.Sqrt(ks*ks+2*ks))
		xyz[0] += refl * pmCMF[band][0]
		xyz[1] += refl * pmCMF[band][1]
		xyz[2] += refl * pmCMF[band][2]
	}
	r := 3.2409699419*xyz[0] - 1.5373831776*xyz[1] - 0.4986107603*xyz[2]
	g := -0.9692436363*xyz[0] + 1.8759675015*xyz[1] + 0.0415550574*xyz[2]
	bb := 0.0556300797*xyz[0] - 0.2039769589*xyz[1] + 1.0569715142*xyz[2]
	return [3]float64{srgbOf(r), srgbOf(g), srgbOf(bb)}
}

func srgbOf(v float64) float64 {
	if v < 0.0031308 {
		v = math.Max(v, 0)
		return clampF(v*12.92, 0, 1)
	}
	return clampF(1.055*math.Pow(v, 1/2.4)-0.055, 0, 1)
}

// pigmentMixK 和 pigmentMix 一样，只是"落色"那一端的颜料通道由调用方预先算好。
// 混合画笔的笔色整支不变，一次查表就够，不必每批都重算。
func pigmentMixK(from [3]float64, to [3]float64, toKS [38]float64, toLA float64, t float64) [3]float64 {
	if t <= 0.000001 {
		return from
	}
	if t >= 0.999999 {
		return to
	}
	a, la := pigmentChannels(from)
	wa := (1 - t) * (1 - t) * la
	wb := t * t * toLA
	sum := wa + wb
	if sum <= 0.000001 {
		if t < 0.5 {
			return from
		}
		return to
	}
	var xyz [3]float64
	for band := 0; band < 38; band++ {
		ks := (a[band]*wa + toKS[band]*wb) / sum
		refl := 1 / (1 + ks + math.Sqrt(ks*ks+2*ks))
		xyz[0] += refl * pmCMF[band][0]
		xyz[1] += refl * pmCMF[band][1]
		xyz[2] += refl * pmCMF[band][2]
	}
	r := 3.2409699419*xyz[0] - 1.5373831776*xyz[1] - 0.4986107603*xyz[2]
	g := -0.9692436363*xyz[0] + 1.8759675015*xyz[1] + 0.0415550574*xyz[2]
	bb := 0.0556300797*xyz[0] - 0.2039769589*xyz[1] + 1.0569715142*xyz[2]
	return [3]float64{srgbOf(r), srgbOf(g), srgbOf(bb)}
}

// pigmentLerpK 是带预计算落色通道的 pigmentLerp。
func pigmentLerpK(from, to [3]float64, toKS [38]float64, toLA float64, t float64) [3]float64 {
	from = [3]float64{clampF(from[0], 0, 1), clampF(from[1], 0, 1), clampF(from[2], 0, 1)}
	to = [3]float64{clampF(to[0], 0, 1), clampF(to[1], 0, 1), clampF(to[2], 0, 1)}
	t = clampF(t, 0, 1)
	linear := [3]float64{
		from[0] + (to[0]-from[0])*t,
		from[1] + (to[1]-from[1])*t,
		from[2] + (to[2]-from[2])*t,
	}
	if t <= 0.025 {
		return linear
	}
	mixed := pigmentMixK(from, to, toKS, toLA, t)
	gate := smoothstep(0.025, 0.16, t)
	return [3]float64{
		linear[0] + (mixed[0]-linear[0])*gate,
		linear[1] + (mixed[1]-linear[1])*gate,
		linear[2] + (mixed[2]-linear[2])*gate,
	}
}

// pigmentLerp 是 PhotoCraft 的 pm_lerp：低 t 走线性混色，高 t 平滑切到颜料混色。
func pigmentLerp(from, to [3]float64, t float64) [3]float64 {
	from = [3]float64{clampF(from[0], 0, 1), clampF(from[1], 0, 1), clampF(from[2], 0, 1)}
	to = [3]float64{clampF(to[0], 0, 1), clampF(to[1], 0, 1), clampF(to[2], 0, 1)}
	t = clampF(t, 0, 1)
	linear := [3]float64{
		from[0] + (to[0]-from[0])*t,
		from[1] + (to[1]-from[1])*t,
		from[2] + (to[2]-from[2])*t,
	}
	if t <= 0.025 {
		return linear
	}
	mixed := pigmentMix(from, to, t)
	gate := smoothstep(0.025, 0.16, t)
	return [3]float64{
		linear[0] + (mixed[0]-linear[0])*gate,
		linear[1] + (mixed[1]-linear[1])*gate,
		linear[2] + (mixed[2]-linear[2])*gate,
	}
}

// pigmentShare 是颜料落下的份额：一笔覆盖一层的颜料，和下面已有的等厚。
func pigmentShare(t float64) float64 {
	v := clampF(t, 0, 1)
	return v / (1 + v)
}
