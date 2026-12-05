package core

// 画笔预设：把"很多画笔"拆成可组合的笔头参数，而不是一堆硬编码分支。
// 每种笔头 = 硬度 / 流量 / 间距 / 压力尺寸响应 / 叠加方式 / 颗粒。

type BrushKind int

const (
	BrushBallpoint  BrushKind = iota // 圆珠笔：细、实、几乎不吃压感
	BrushPencil                      // 铅笔：带颗粒，压感同时影响粗细与浓度
	BrushInk                         // 墨水笔：饱满圆头，压感线性
	BrushBrush                       // 毛笔：压力范围大，起收笔收尖
	BrushMarker                      // 马克笔：半透明叠加，恒定宽度
	BrushAirbrush                    // 喷枪：无硬边，低流量，压感控流量
	BrushWatercolor                  // 水彩：湿边，边缘颗粒
	BrushFineliner                   // 针管笔：恒定宽度，硬边
	BrushTone                        // 网点：点阵半调，按 45° 网屏排点
	BrushMixer                       // 混合画笔：每印章读取笔下方画布平均色，按混色参数搅进颜料
	BrushCount
)

// BrushPreset 是一种笔头的完整定义。
// 参数取值参考 picSSS 的 BrushDynamicsSettings（hardness/flow/spacing/grain）
// 与 Clip Studio 一类的笔头手感。
type BrushPreset struct {
	Kind      BrushKind
	Name      string
	Short     string // 工具条上的短标签
	Hardness  float64
	Flow      float64
	Spacing   float64
	MinSize   float64
	SizeGamma float64
	OpacityBy float64 // 压力对不透明度的贡献 0..1
	Accum     bool    // true = 叠加流量（喷枪/马克笔），false = 笔迹内取最大值
	Grain     float64 // 颗粒强度 0..1
	Taper     float64 // 起收笔收尖强度 0..1
	TipScale  float64 // 笔尖相对标称直径的比例
}

var brushPresets = []BrushPreset{
	{
		Kind: BrushBallpoint, Name: "圆珠笔", Short: "圆珠",
		Hardness: 0.88, Flow: 1.0, Spacing: 0.09,
		MinSize: 0.55, SizeGamma: 0.75, OpacityBy: 0.0,
		TipScale: 0.85,
	},
	{
		Kind: BrushPencil, Name: "铅笔", Short: "铅笔",
		Hardness: 0.55, Flow: 0.92, Spacing: 0.07,
		MinSize: 0.22, SizeGamma: 0.85, OpacityBy: 0.55,
		Grain: 0.42, TipScale: 0.92,
	},
	{
		Kind: BrushInk, Name: "墨水笔", Short: "墨水",
		Hardness: 0.78, Flow: 1.0, Spacing: 0.06,
		MinSize: 0.18, SizeGamma: 1.0, OpacityBy: 0.0,
		TipScale: 1.0,
	},
	{
		Kind: BrushBrush, Name: "毛笔", Short: "毛笔",
		Hardness: 0.35, Flow: 0.95, Spacing: 0.055,
		MinSize: 0.08, SizeGamma: 1.15, OpacityBy: 0.35,
		Taper: 0.5, TipScale: 1.05,
	},
	{
		Kind: BrushMarker, Name: "马克笔", Short: "马克",
		Hardness: 0.95, Flow: 0.5, Spacing: 0.035,
		MinSize: 0.9, SizeGamma: 1.0,
		Accum: true, TipScale: 1.15,
	},
	{
		Kind: BrushAirbrush, Name: "喷枪", Short: "喷枪",
		Hardness: 0.0, Flow: 0.18, Spacing: 0.045,
		MinSize: 0.6, SizeGamma: 1.0, OpacityBy: 0.7,
		Accum: true, Grain: 0.3, TipScale: 1.0,
	},
	{
		Kind: BrushWatercolor, Name: "水彩", Short: "水彩",
		Hardness: 0.12, Flow: 0.75, Spacing: 0.06,
		MinSize: 0.3, SizeGamma: 0.95, OpacityBy: 0.5,
		Grain: 0.6, TipScale: 1.1,
	},
	{
		Kind: BrushFineliner, Name: "针管笔", Short: "针管",
		Hardness: 1.0, Flow: 1.0, Spacing: 0.05,
		MinSize: 1.0, SizeGamma: 1.0,
		TipScale: 0.7,
	},
	{
		Kind: BrushTone, Name: "网点", Short: "网点",
		Hardness: 1.0, Flow: 1.0, Spacing: 0.5,
		MinSize: 0.15, SizeGamma: 1.0,
		TipScale: 1.0,
	},
	{
		// 混合画笔：偏软的圆头（硬边会把混色压成一块死色），
		// 压感主要控流量，控制"轻扫多带色、重压多落色"的 SAI 手感。
		Kind: BrushMixer, Name: "混合画笔", Short: "混合",
		Hardness: 0.42, Flow: 1.0, Spacing: 0.08,
		MinSize: 0.35, SizeGamma: 1.0, OpacityBy: 0.35,
		TipScale: 1.0,
	},
}

// Presets 返回全部笔头定义。
func Presets() []BrushPreset { return brushPresets }

// Preset 按类型取笔头。
func Preset(k BrushKind) BrushPreset {
	if int(k) < 0 || int(k) >= len(brushPresets) {
		return brushPresets[0]
	}
	return brushPresets[k]
}

// SizeForPressure 返回压力下的实际直径。
//
// 压力整形只有一处：Stabilizer 里的死区 + SAI 曲线（PressureSettings）。
// 这里只做 0..1 → 1px..标称直径 的幂映射，不再二次切掉一段压力。
// 旧实现额外按 PressureFloor(0.06) 再切一刀，等于同一段低压力被吞两次：
// 0.06~0.15 的笔压几乎不改变笔径，稍一用力又直接跳到中段，看起来就是"压力不稳"。
func (b BrushPreset) SizeForPressure(pressure, base float64) float64 {
	pressure = clampF(pressure, 0, 1)
	if pressure <= 0 {
		return 0
	}
	if b.MinSize >= 1 {
		return base * b.TipScale
	}
	maxW := base * b.TipScale
	if maxW < 1 {
		maxW = 1
	}
	return 1 + (maxW-1)*pow(pressure, b.SizeGamma)
}

// FlowForPressure 返回压力下的单次覆盖率（0..1）。
func (b BrushPreset) FlowForPressure(pressure float64) float64 {
	pressure = clampF(pressure, 0, 1)
	f := b.Flow
	if b.OpacityBy > 0 {
		f *= 1 - b.OpacityBy + b.OpacityBy*pow(pressure, 0.9)
	}
	return clampF(f, 0.01, 1)
}
