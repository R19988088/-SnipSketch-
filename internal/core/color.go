package core

// Color 是直通 alpha 的 8 位 sRGB 颜色。
type Color struct {
	R, G, B, A uint8
}

// RGB 构造一个不透明颜色。
func RGB(r, g, b uint8) Color { return Color{r, g, b, 255} }

// RGBA 构造带 alpha 的颜色。
func RGBA(r, g, b, a uint8) Color { return Color{r, g, b, a} }

// WithAlpha 返回同一色相的半透明颜色。
func (c Color) WithAlpha(a uint8) Color {
	c.A = a
	return c
}

// Premultiplied 返回 AARRGGBB 形式、通道已按 alpha 预乘的 32 位色。
// 渲染缓冲使用直通 alpha，导出到 Win32 DIB 时再预乘。
func (c Color) AARRGGBB() uint32 {
	return uint32(c.A)<<24 | uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B)
}

// 工具条与标注用的标准色板，对齐 SnapClick 的 AnnotationColorPreset。
var Palette = []Color{
	RGB(0x1C, 0x1C, 0x1E), // 墨黑
	RGB(0xFF, 0xFF, 0xFF), // 白
	RGB(0xE8, 0x3B, 0x3B), // 红
	RGB(0xF5, 0x8B, 0x2A), // 橙
	RGB(0xF4, 0xC4, 0x30), // 黄
	RGB(0x35, 0xB5, 0x6A), // 绿
	RGB(0x2A, 0x7C, 0xF2), // 蓝
	RGB(0x8B, 0x5C, 0xF6), // 紫
	RGB(0x0F, 0xB5, 0xC4), // 青
	RGB(0x8C, 0x8C, 0x92), // 灰
}

// 亮色系判定，用于给色板加描边、决定序号文字的对比色。
func (c Color) Luma() float64 {
	return (0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)) / 255
}

func (c Color) IsLight() bool { return c.Luma() > 0.72 }
