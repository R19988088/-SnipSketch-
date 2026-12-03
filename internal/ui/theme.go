package ui

import "sketchshot/internal/core"

// Theme 是工具条的全部视觉常量（100% DPI 下的逻辑像素）。
type Theme struct {
	// 面板
	PanelRadius  float64
	PanelPad     float64
	PanelFill    core.Color
	PanelStroke  core.Color
	PanelShadow  float64
	GlassTint    core.Color // 顶部高光
	RowGap       float64
	GroupGap     float64

	// 按钮
	BtnSide   float64
	BtnRadius float64
	BtnGap    float64
	IconSize  float64
	HoverFill core.Color
	PressFill core.Color
	SelFill   core.Color
	Icon      core.Color
	IconDim   core.Color

	// 颜色板
	SwatchSide   float64
	SwatchGap    float64
	SwatchStroke core.Color

	// 文字
	TextColor core.Color
	SubText   core.Color
	Muted     core.Color
	Accent    core.Color
}

// PicSSSTheme 直接对齐 picSSS 画布工具条的 Material 浅色外观：
// 0xf7f7f7f8 面板、圆角 18、图标 0xff34343a、选中 0xffdedee2、28px 色板。
func PicSSSTheme() Theme {
	return Theme{
		PanelRadius: 18,
		PanelPad:    10,
		PanelFill:   core.RGBA(247, 247, 248, 247),
		PanelStroke: core.RGBA(0, 0, 0, 16),
		PanelShadow: 8, // 小投影：只扩散 8px
		GlassTint:   core.RGBA(255, 255, 255, 0),
		RowGap:      8,
		GroupGap:    10,

		BtnSide:   40,
		BtnRadius: 12,
		BtnGap:    2,
		IconSize:  20,
		HoverFill: core.RGBA(0, 0, 0, 14),
		PressFill: core.RGBA(0, 0, 0, 26),
		SelFill:   core.RGB(222, 222, 226),
		Icon:      core.RGB(52, 52, 58),
		IconDim:   core.RGBA(52, 52, 58, 90),

		SwatchSide:   28,
		SwatchGap:    4,
		SwatchStroke: core.RGBA(0, 0, 0, 40),

		TextColor: core.RGB(26, 26, 30),
		SubText:   core.RGBA(26, 26, 30, 170),
		Muted:     core.RGBA(26, 26, 30, 110),
		Accent:    core.RGB(40, 124, 255),
	}
}

// DarkTheme 对齐 SnapClick 的 hudWindow 深色玻璃质感。
func DarkTheme() Theme {
	return Theme{
		PanelRadius: 14,
		PanelPad:    12,
		PanelFill:   core.RGBA(24, 25, 28, 244),
		PanelStroke: core.RGBA(255, 255, 255, 34),
		PanelShadow: 22,
		GlassTint:   core.RGBA(255, 255, 255, 16),
		RowGap:      8,
		GroupGap:    10,

		BtnSide:   36,
		BtnRadius: 8,
		BtnGap:    4,
		IconSize:  20,
		HoverFill: core.RGBA(255, 255, 255, 26),
		PressFill: core.RGBA(255, 255, 255, 44),
		SelFill:   core.RGBA(255, 255, 255, 40),
		Icon:      core.RGB(236, 238, 242),
		IconDim:   core.RGBA(236, 238, 242, 96),

		SwatchSide:   24,
		SwatchGap:    6,
		SwatchStroke: core.RGBA(255, 255, 255, 46),

		TextColor: core.RGB(244, 246, 250),
		SubText:   core.RGBA(244, 246, 250, 170),
		Muted:     core.RGBA(244, 246, 250, 110),
		Accent:    core.RGB(58, 140, 255),
	}
}

// LightTheme 供浅色截图环境使用（UI 主题跟随系统暂未接，先留好接口）。
func LightTheme() Theme {
	t := DarkTheme()
	t.PanelFill = core.RGBA(252, 252, 253, 246)
	t.PanelStroke = core.RGBA(0, 0, 0, 28)
	t.GlassTint = core.RGBA(255, 255, 255, 30)
	t.HoverFill = core.RGBA(0, 0, 0, 18)
	t.PressFill = core.RGBA(0, 0, 0, 32)
	t.SelFill = core.RGBA(0, 0, 0, 26)
	t.Icon = core.RGB(32, 34, 38)
	t.IconDim = core.RGBA(32, 34, 38, 90)
	t.TextColor = core.RGB(24, 26, 30)
	t.SubText = core.RGBA(24, 26, 30, 170)
	t.Muted = core.RGBA(24, 26, 30, 110)
	t.SwatchStroke = core.RGBA(0, 0, 0, 40)
	return t
}
