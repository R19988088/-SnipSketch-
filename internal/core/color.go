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

// 工具条与标注用的标准色板，对齐 picSSS 画布工具条的 7 色。
var Palette = []Color{
	RGB(0x11, 0x11, 0x11), // 黑
	RGB(0xFF, 0xFF, 0xFF), // 白
	RGB(0xEF, 0x44, 0x44), // 红
	RGB(0xF5, 0x9E, 0x0B), // 琥珀
	RGB(0x22, 0xC5, 0x5E), // 绿
	RGB(0x3B, 0x82, 0xF6), // 蓝
	RGB(0x8B, 0x5C, 0xF6), // 紫
}

// WindowOpacityPresets 是整窗透明度的 5 档预设，对齐 picSSS 的窗口不透明度菜单。
var WindowOpacityPresets = []float64{1, 0.8, 0.6, 0.4, 0.2}

// 亮色系判定，用于给色板加描边、决定序号文字的对比色。
func (c Color) Luma() float64 {
	return (0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)) / 255
}

func (c Color) IsLight() bool { return c.Luma() > 0.72 }
