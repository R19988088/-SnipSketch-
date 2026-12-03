package ui

import "sketchshot/internal/core"

// HitKind 是工具条上一次点击/命中落在什么控件上。
type HitKind int

const (
	HitNone HitKind = iota
	HitTool
	HitColor
	HitUndo
	HitRedo
	HitCopy
	HitSave
	HitPin
	HitCancel
	HitDone
	HitPressure
	HitWidth
	HitOpacity
	HitWindowOpacity
	HitToolParams
	HitPopup
	HitPalette
	HitBrand
)

// 弹出面板的内容：直径、画笔不透明度、窗口不透明度、液化参数、网点参数。
const (
	PopupNone = iota
	PopupWidth
	PopupOpacity
	PopupWindowOpacity
	PopupLiquify
	PopupTone
)

// Hit 描述一次命中。
type Hit struct {
	Kind  HitKind
	Tool  core.Tool
	Color core.Color
	Rect  core.Rect
	// Row 是弹出面板里命中的行号（0 起），只有 HitPopup 有意义。
	Row int
}

// Button 是工具条里一个可命中矩形。
type Button struct {
	Rect core.Rect
	Hit  Hit
}

// ViewState 是工具条绘制需要的应用状态（只读）。
type ViewState struct {
	Tool      core.Tool
	Color     core.Color
	Width     float64
	Opacity   float64
	Pressure  bool
	CanUndo   bool
	CanRedo   bool
	IsPen     bool
	LastPressure float64
	BrushName string
	PenSource string
	DPI       float64
	// ScreenW/ScreenH 是屏幕逻辑尺寸，用于把弹出滑块钳制在屏幕内。
	ScreenW float64
	ScreenH float64
	// WindowOpacity 是整窗透明度（1 / 0.8 / 0.6 / 0.4 / 0.2），对齐 picSSS 的预设菜单。
	WindowOpacity float64
	// LiqStrength / LiqHardness 是液化的强度与硬度，ToneScale / ToneDensity / ToneAngle 是网点参数。
	LiqStrength float64
	LiqHardness float64
	ToneScale   float64
	ToneDensity float64
	ToneAngle   float64
}

// Toolbar 是两行式浮动工具条，布局复刻 SnapClick：
// 第一行 工具组 | 撤销/重做 | 复制 保存 贴图 取消 Done，
// 第二行 颜色预设 + 调色盘 + 笔宽滑块 + 压感开关。
type Toolbar struct {
	Bounds  core.Rect
	Buttons []Button
	Theme   Theme
	// SkipShadow 为真时不画投影，由调用方复用缓存好的阴影层。
	SkipShadow bool
	widthRow core.Rect
	opacityRow core.Rect
	windowRow core.Rect
	paramsRow core.Rect
	titleRow core.Rect
	// Popup 是当前展开的弹出面板（PopupNone/Width/Opacity/WindowOpacity/Liquify/Tone）。
	Popup     int
	popupRect core.Rect
	// popupS / popupRowH / popupPad 记录弹出面板的行高参数，命中按行号换算。
	popupS    float64
	popupRowH int
	popupPad  int
}

// toolsPerRow 限定一行工具数量，保证 1366 宽屏也能放下。
const toolsPerRow = 13

// Layout 计算工具条尺寸与按钮矩形。x,y 是工具条左上角（屏幕坐标）。
// 对齐 picSSS 的单行 56px 工具条：工具 | 撤销/重做/保存/取消 | 完成 | 色板 | 三个弹出滑块。
func (t *Toolbar) Layout(x, y int, st ViewState) {
	th := t.Theme
	s := st.DPI
	if s <= 0 {
		s = 1
	}
	btn := th.BtnSide * s
	gap := th.BtnGap * s
	grp := th.GroupGap * s
	pad := th.PanelPad * s
	sw := th.SwatchSide * s
	swg := th.SwatchGap * s

	t.Buttons = t.Buttons[:0]

	toolsW := float64(len(core.ToolOrder))*btn + float64(len(core.ToolOrder)-1)*gap
	actionW := 4*btn + 3*gap
	doneW := 62 * s
	colorsW := float64(len(core.Palette))*sw + float64(len(core.Palette)-1)*swg
	slidersW := 3*btn + 2*gap
	// 液化/网点才有"工具参数"入口，其他工具不显示，避免空按钮
	hasParams := st.Tool == core.ToolLiquify || st.Tool == core.ToolTone
	if hasParams {
		slidersW += btn + gap
	}

	contentW := toolsW + grp + actionW + grp + doneW + grp + colorsW + grp + slidersW
	panelW := int(contentW + pad*2)
	panelH := int(btn + pad*2)

	t.Bounds = core.Rect{X: x, Y: y, W: panelW, H: panelH}

	cx := float64(x) + pad
	cy := float64(y) + pad

	for _, tool := range core.ToolOrder {
		t.Buttons = append(t.Buttons, Button{
			Rect: core.Rect{int(cx), int(cy), int(btn), int(btn)},
			Hit:  Hit{Kind: HitTool, Tool: tool},
		})
		cx += btn + gap
	}
	cx += grp - gap
	for _, h := range []HitKind{HitUndo, HitRedo, HitSave, HitCancel} {
		t.Buttons = append(t.Buttons, Button{
			Rect: core.Rect{int(cx), int(cy), int(btn), int(btn)},
			Hit:  Hit{Kind: h},
		})
		cx += btn + gap
	}
	cx += grp - gap + 2

	t.Buttons = append(t.Buttons, Button{
		Rect: core.Rect{int(cx), int(cy), int(doneW), int(btn)},
		Hit:  Hit{Kind: HitDone},
	})
	cx += doneW + grp

	// 色板与按钮同样垂直居中
	sy := cy + (btn-sw)/2
	for _, c := range core.Palette {
		t.Buttons = append(t.Buttons, Button{
			Rect: core.Rect{int(cx), int(sy), int(sw), int(sw)},
			Hit:  Hit{Kind: HitColor, Color: c},
		})
		cx += sw + swg
	}
	cx += grp - swg

	// 四个弹出控件：直径 / 画笔不透明度 / 窗口不透明度 / 当前工具参数
	t.widthRow = core.Rect{int(cx), int(cy), int(btn), int(btn)}
	t.Buttons = append(t.Buttons, Button{Rect: t.widthRow, Hit: Hit{Kind: HitWidth}})
	cx += btn + gap
	t.opacityRow = core.Rect{int(cx), int(cy), int(btn), int(btn)}
	t.Buttons = append(t.Buttons, Button{Rect: t.opacityRow, Hit: Hit{Kind: HitOpacity}})
	cx += btn + gap
	t.windowRow = core.Rect{int(cx), int(cy), int(btn), int(btn)}
	t.Buttons = append(t.Buttons, Button{Rect: t.windowRow, Hit: Hit{Kind: HitWindowOpacity}})
	t.paramsRow = core.Rect{}
	if hasParams {
		cx += btn + gap
		t.paramsRow = core.Rect{int(cx), int(cy), int(btn), int(btn)}
		t.Buttons = append(t.Buttons, Button{Rect: t.paramsRow, Hit: Hit{Kind: HitToolParams}})
	}

	// 弹出面板位置：贴在被点按钮下方，按屏幕宽度钳制
	t.popupRect = core.Rect{}
	if t.Popup != PopupNone {
		anchor := t.widthRow
		pw := int(280 * s)
		ph := int(44 * s)
		switch t.Popup {
		case PopupOpacity:
			anchor = t.opacityRow
		case PopupWindowOpacity:
			anchor = t.windowRow
			// 窗口不透明度是 5 档列表，面板更高
			pw = int(180 * s)
			ph = int(float64(len(core.WindowOpacityPresets))*34*s + 8*s)
		case PopupLiquify, PopupTone:
			anchor = t.paramsRow
			if anchor.Empty() {
				anchor = t.windowRow
			}
			// 多行滑块：左侧标签 60px + 轨道 + 右侧数值 56px
			pw = int(320 * s)
			ph = int(float64(t.PopupRows())*34*s + 12*s)
		}
		px := anchor.X + anchor.W/2 - pw/2
		if sw := int(st.ScreenW); sw > 0 {
			if px+pw > sw-8 {
				px = sw - pw - 8
			}
			if px < 8 {
				px = 8
			}
		}
		py := t.Bounds.Y + t.Bounds.H + int(8*s)
		if sh := int(st.ScreenH); sh > 0 && py+ph > sh-8 {
			py = t.Bounds.Y - ph - int(8*s)
		}
		t.popupRect = core.Rect{X: px, Y: py, W: pw, H: ph}
	}
	// 行高与内边距按当前面板类型算好，供命中换算复用
	t.popupS = s
	t.popupPad = int(6 * s)
	if t.Popup == PopupWindowOpacity {
		t.popupPad = int(4 * s)
		t.popupRowH = int(34 * s)
	} else {
		t.popupRowH = int(34 * s)
	}
}

// At 返回坐标下的命中（没有则 HitNone）。弹出面板优先。
func (t *Toolbar) At(x, y int) Hit {
	if t.Popup != PopupNone && t.popupRect.Contains(x, y) {
		return Hit{Kind: HitPopup, Row: t.PopupRowAt(y)}
	}
	for _, b := range t.Buttons {
		if b.Rect.Contains(x, y) {
			return b.Hit
		}
	}
	return Hit{Kind: HitNone}
}

// Inside 判断点是否落在面板上。
func (t *Toolbar) Inside(x, y int) bool { return t.Bounds.Contains(x, y) }

// Size 返回面板的推荐尺寸，供定位时先算宽高。
func (t *Toolbar) Measure(st ViewState) {
	t.Layout(0, 0, st)
	t.Bounds.X, t.Bounds.Y = 0, 0
}

// Draw 绘制整条工具条。hovered 为当前悬停控件（可为 HitNone）。
func (t *Toolbar) Draw(im *core.Image, st ViewState, hovered Hit, txt core.TextRenderer) {
	th := t.Theme
	s := st.DPI
	if s <= 0 {
		s = 1
	}
	r := core.FRect{float64(t.Bounds.X), float64(t.Bounds.Y), float64(t.Bounds.W), float64(t.Bounds.H)}

	// 投影不在这里画：Windows 端工具条是独立窗口，由系统 DWM 画小阴影
	im.FillRoundRectF(r, th.PanelRadius*s, th.PanelFill)
	// 玻璃高光：只在主题给了非零值时画（picSSS 浅色主题没有这层）
	if th.GlassTint.A > 0 {
		im.FillRoundRectF(core.FRect{r.X + 1, r.Y + 1, r.W - 2, s * 1.2}, th.PanelRadius*s, th.GlassTint)
	}
	im.StrokeRoundRectF(r, th.PanelRadius*s, s, th.PanelStroke)

	for _, b := range t.Buttons {
		t.drawButton(im, st, b, hovered, txt)
	}
}

// RenderPopup 把展开面板的内容画到一张独立位图上（透明底）。
// 面板的底色、圆角和投影由 popup 窗口负责（系统菜单色 + CS_DROPSHADOW），
// 这里只画滑块与数值，避免自绘底图。
func (t *Toolbar) RenderPopup(im *core.Image, st ViewState, txt core.TextRenderer) {
	if t.Popup == PopupNone || im == nil || !im.Valid() {
		return
	}
	r := core.FRect{0, 0, float64(im.W), float64(im.H)}
	t.drawPopup(im, st, txt, r)
}

// drawPopup 画展开面板的内容：每行一个滑块（标签 + 轨道 + 右侧数值），不画底色。
func (t *Toolbar) drawPopup(im *core.Image, st ViewState, txt core.TextRenderer, r core.FRect) {
	s := st.DPI
	if s <= 0 {
		s = 1
	}
	if t.Popup == PopupWindowOpacity {
		// 窗口不透明度是 5 档预设列表，不走滑块
		t.drawOpacityMenu(im, st, txt, r)
		return
	}
	for i := 0; i < t.PopupRows(); i++ {
		row := core.FRect{r.X, r.Y + float64(t.popupPad) + float64(i*t.popupRowH), r.W, float64(t.popupRowH)}
		t.drawSliderRow(im, st, txt, row, i)
	}
}

// drawSliderRow 画一行：左侧标签、中间轨道、右侧数值，全部与 picSSS 的 _popupSlider 同款。
func (t *Toolbar) drawSliderRow(im *core.Image, st ViewState, txt core.TextRenderer, row core.FRect, i int) {
	th := t.Theme
	s := st.DPI
	if s <= 0 {
		s = 1
	}
	label, value, minV, maxV, format := t.popupRowSpec(st, i)
	frac := clamp01((value - minV) / (maxV - minV))

	labelW := 60 * s
	valueW := 56 * s
	pad := 16 * s
	track := core.FRect{
		row.X + pad + labelW,
		row.Y + row.H/2 - 2*s,
		row.W - pad*2 - labelW - valueW,
		4 * s,
	}
	im.FillRoundRectF(track, 2*s, core.RGBA(0, 0, 0, 26))
	fill := core.FRect{track.X, track.Y, track.W * frac, track.H}
	im.FillRoundRectF(fill, 2*s, th.Accent)
	knobX := track.X + track.W*frac
	im.FillCircle(knobX, track.Y+track.H/2, 8*s, th.Accent)
	im.FillCircle(knobX, track.Y+track.H/2, 2.6*s, core.RGBA(255, 255, 255, 230))

	if txt == nil {
		return
	}
	lv := txt.Render(label, 12*s, false, th.TextColor)
	if lv.Valid() {
		im.Draw(lv, int(row.X+pad), int(row.Y+row.H/2)-lv.H/2)
	}
	val := txt.Render(formatValue(value, format), 11.5*s, false, th.Muted)
	if val.Valid() {
		im.Draw(val, int(row.Right()-pad)-val.W, int(row.Y+row.H/2)-val.H/2)
	}
}

// 数值格式：像素 / 百分比 / 倍率 / 度数。
const (
	formatPx = iota
	formatPct
	formatScale
	formatDeg
	formatRaw
)

// popupRowSpec 返回某行的标签、当前值、范围与格式。
func (t *Toolbar) popupRowSpec(st ViewState, i int) (label string, value, minV, maxV float64, format int) {
	switch t.Popup {
	case PopupWidth:
		return "直径", st.Width, 1, 64, formatPx
	case PopupOpacity:
		return "不透明度", st.Opacity, 0.05, 1, formatPct
	case PopupLiquify:
		if i == 0 {
			return "强度", st.LiqStrength, 0, 1, formatPct
		}
		return "硬度", st.LiqHardness, 0, 1, formatPct
	case PopupTone:
		switch i {
		case 0:
			return "大小", st.ToneScale, 0.1, 8, formatScale
		case 1:
			return "密度", st.ToneDensity, 0, 100, formatRaw
		}
		return "角度", st.ToneAngle, 0, 90, formatDeg
	}
	return "", 0, 0, 1, formatPx
}

func formatValue(v float64, format int) string {
	switch format {
	case formatPct:
		return itoa(int(v*100+0.5)) + "%"
	case formatScale:
		d := int(v*10 + 0.5)
		return itoa(d/10) + "." + itoa(d%10) + "x"
	case formatDeg:
		return itoa(int(v+0.5)) + "°"
	case formatRaw:
		return itoa(int(v + 0.5))
	}
	return itoa(int(v+0.5)) + " px"
}

// drawOpacityMenu 画窗口不透明度的 5 档预设列表，对齐 picSSS 的 PopupMenuButton。
func (t *Toolbar) drawOpacityMenu(im *core.Image, st ViewState, txt core.TextRenderer, r core.FRect) {
	s := st.DPI
	if s <= 0 {
		s = 1
	}
	rowH := 34 * s
	pad := 4 * s
	for i, p := range core.WindowOpacityPresets {
		row := core.FRect{r.X + pad, r.Y + pad + float64(i)*rowH, r.W - pad*2, rowH}
		pct := int(p*100 + 0.5)
		cur := int(st.WindowOpacity*100+0.5) == pct
		if cur {
			im.FillRoundRectF(row, 8*s, t.Theme.SelFill)
		}
		if txt == nil {
			continue
		}
		label := "窗口 " + itoa(pct) + "%"
		v := txt.Render(label, 12*s, cur, t.Theme.TextColor)
		if v.Valid() {
			im.Draw(v, int(row.X+12*s), int(row.Y+row.H/2)-v.H/2)
		}
		if cur {
			mark := txt.Render("✓", 12*s, false, t.Theme.Accent)
			if mark.Valid() {
				im.Draw(mark, int(row.Right()-12*s)-mark.W, int(row.Y+row.H/2)-mark.H/2)
			}
		}
	}
}

// PopupSlider 返回弹出面板里滑块轨道的可拖区域（与绘制时的轨道同宽）。
// PopupRows 返回当前面板的行数：滑块面板每行一个参数，窗口不透明度是 5 档列表。
func (t *Toolbar) PopupRows() int {
	switch t.Popup {
	case PopupLiquify:
		return 2
	case PopupTone:
		return 3
	case PopupWindowOpacity:
		return len(core.WindowOpacityPresets)
	}
	return 1
}

// PopupRowAt 把面板内的纵坐标换算成行号。
func (t *Toolbar) PopupRowAt(y int) int {
	if t.popupRowH <= 0 {
		return 0
	}
	i := (y - t.popupRect.Y - t.popupPad) / t.popupRowH
	if i < 0 {
		i = 0
	}
	if n := t.PopupRows(); i >= n {
		i = n - 1
	}
	return i
}

// PopupRowLabel 返回每行的中文标签（滑块面板多行时需要说明参数含义）。
func (t *Toolbar) PopupRowLabel(i int) string {
	switch t.Popup {
	case PopupWidth:
		return "直径"
	case PopupOpacity:
		return "不透明度"
	case PopupLiquify:
		if i == 0 {
			return "强度"
		}
		return "硬度"
	case PopupTone:
		switch i {
		case 0:
			return "大小"
		case 1:
			return "密度"
		}
		return "角度"
	}
	return ""
}

// PopupSliderAt 返回第 row 行滑块轨道的可拖区域（屏幕坐标）。
func (t *Toolbar) PopupSliderAt(row int) core.Rect {
	if t.Popup == PopupNone || row < 0 || row >= t.PopupRows() {
		return core.Rect{}
	}
	if t.Popup == PopupWindowOpacity {
		return t.popupRect
	}
	s := t.popupS
	if s <= 0 {
		s = 1
	}
	labelW := int(60 * s)
	valueW := int(56 * s)
	pad := int(16 * s)
	return core.Rect{
		X: t.popupRect.X + pad + labelW,
		Y: t.popupRect.Y + t.popupPad + row*t.popupRowH,
		W: t.popupRect.W - pad*2 - labelW - valueW,
		H: t.popupRowH,
	}
}

// PopupSlider 兼容旧调用，等同第一行。
func (t *Toolbar) PopupSlider() core.Rect { return t.PopupSliderAt(0) }

// PopupRect 返回弹出面板的矩形（未展开时为空）。
func (t *Toolbar) PopupRect() core.Rect { return t.popupRect }

// PopupContains 判断点是否落在弹出面板内。
func (t *Toolbar) PopupContains(x, y int) bool {
	return t.Popup != PopupNone && t.popupRect.Contains(x, y)
}

func (t *Toolbar) drawButton(im *core.Image, st ViewState, b Button, hovered Hit, txt core.TextRenderer) {
	th := t.Theme
	s := st.DPI
	if s <= 0 {
		s = 1
	}
	br := core.FRect{float64(b.Rect.X), float64(b.Rect.Y), float64(b.Rect.W), float64(b.Rect.H)}
	hot := hovered.Kind == b.Hit.Kind && hovered.Tool == b.Hit.Tool &&
		hovered.Color == b.Hit.Color && sameHitRect(hovered, b.Hit)

	switch b.Hit.Kind {
	case HitTool:
		selected := st.Tool == b.Hit.Tool
		if hot {
			im.FillRoundRectF(br, th.BtnRadius*s, th.HoverFill)
		}
		if selected {
			im.FillRoundRectF(br, th.BtnRadius*s, th.SelFill)
		}
		c := th.Icon
		if !toolUsable(b.Hit.Tool, st) {
			c = th.IconDim
		}
		drawToolIcon(im, b.Hit.Tool, float64(b.Rect.X)+float64(b.Rect.W)/2,
			float64(b.Rect.Y)+float64(b.Rect.H)/2, th.IconSize*s, c)

	case HitUndo, HitRedo, HitCopy, HitPin, HitSave, HitCancel:
		enabled := true
		switch b.Hit.Kind {
		case HitUndo:
			enabled = st.CanUndo
		case HitRedo:
			enabled = st.CanRedo
		}
		if hot && enabled {
			im.FillRoundRectF(br, th.BtnRadius*s, th.HoverFill)
		}
		c := th.Icon
		if !enabled {
			c = th.IconDim
		}
		drawActionIcon(im, b.Hit.Kind, br.X+br.W/2, br.Y+br.H/2, th.IconSize*s, c, st)

	case HitDone:
		im.FillRoundRectF(br, 16*s, core.RGB(40, 124, 255))
		if hot {
			im.FillRoundRectF(br, 16*s, core.RGBA(90, 158, 255, 120))
		}
		if txt != nil {
			label := txt.Render("完成", 12*s, true, core.RGB(255, 255, 255))
			im.Draw(label, b.Rect.X+(b.Rect.W-label.W)/2, b.Rect.Y+(b.Rect.H-label.H)/2)
		}

	case HitColor:
		cx, cy := br.X+br.W/2, br.Y+br.H/2
		half := br.W / 2
		im.FillCircle(cx, cy, half, b.Hit.Color)
		if b.Hit.Color.IsLight() {
			im.StrokeCircle(cx, cy, half-0.5, 1, core.RGBA(0, 0, 0, 60))
		}
		if st.Color == b.Hit.Color {
			im.StrokeCircle(cx, cy, half+2.5*s, 2*s, th.TextColor)
		}
		if hot {
			im.StrokeCircle(cx, cy, half+2.5*s, 1.5*s, core.RGBA(255, 255, 255, 150))
		}

	case HitPalette:
		if hot {
			im.FillRoundRectF(br, th.BtnRadius*s, th.HoverFill)
		}
		drawPaletteIcon(im, br.X+br.W/2, br.Y+br.H/2, th.IconSize*s, th.Icon)

	case HitPressure:
		on := st.Pressure
		fill := core.RGBA(255, 255, 255, 18)
		if on {
			fill = core.RGBA(58, 140, 255, 74)
		}
		im.FillRoundRectF(br, br.H/2, fill)
		im.StrokeRoundRectF(br, br.H/2, s, core.RGBA(255, 255, 255, 40))
		// 压感符号：一条上升曲线 + 笔尖
		px := br.X + 8*s
		curvePts := []core.Pt{}
		for i := 0; i <= 12; i++ {
			t := float64(i) / 12
			curvePts = append(curvePts, core.Pt{X: px + t*18*s, Y: br.Y + br.H - 6*s - core.PressureCurve(t, 4.24)*11*s})
		}
		cc := th.Icon
		if on {
			cc = core.RGB(160, 205, 255)
		}
		im.StrokePolyline(curvePts, 1.6*s, cc)
		if txt != nil {
			im.Draw(txt.Render("压感", 10.5*s, false, cc), int(br.X+30*s), int(br.Y+(br.H-13*s)/2))
		}

	case HitWidth:
		if hot || t.Popup == PopupWidth {
			im.FillRoundRectF(br, th.BtnRadius*s, th.SelFill)
		}
		c := th.Icon
		// 直径：外圈 + 实心点
		im.StrokeCircle(br.X+br.W/2, br.Y+br.H/2, 7*s, 1.6*s, c)
		im.FillCircle(br.X+br.W/2, br.Y+br.H/2, 3.0*s, c)

	case HitOpacity:
		if hot || t.Popup == PopupOpacity {
			im.FillRoundRectF(br, th.BtnRadius*s, th.SelFill)
		}
		c := th.Icon
		// 不透明度：水滴
		im.FillPolygon([]core.Pt{
			{br.X + br.W/2, br.Y + 5*s},
			{br.X + br.W/2 - 5.4*s, br.Y + 12.4*s},
			{br.X + br.W/2 + 5.4*s, br.Y + 12.4*s},
		}, core.RGBA(c.R, c.G, c.B, 170))
		im.FillCircle(br.X+br.W/2, br.Y+15*s, 4.4*s, core.RGBA(c.R, c.G, c.B, 200))

	case HitWindowOpacity:
		if hot || t.Popup == PopupWindowOpacity {
			im.FillRoundRectF(br, th.BtnRadius*s, th.SelFill)
		}
		// 半透明方块：整窗透明度的图标
		box := core.FRect{br.X + 8*s, br.Y + 8*s, br.W - 16*s, br.H - 16*s}
		im.FillRoundRectF(box, 4*s, core.RGBA(0, 0, 0, 30))
		im.FillRoundRectF(core.FRect{box.X, box.Y, box.W * 0.62, box.H * 0.62}, 4*s, th.Icon)

	case HitToolParams:
		if hot || t.Popup == PopupLiquify || t.Popup == PopupTone {
			im.FillRoundRectF(br, th.BtnRadius*s, th.SelFill)
		}
		// 滑杆组：三条横线，各带一个圆点，表示"当前工具的参数"
		c := th.Icon
		for k := 0; k < 3; k++ {
			yy := br.Y + (11+float64(k)*9)*s
			im.FillRoundRectF(core.FRect{br.X + 8*s, yy - 1*s, br.W - 16*s, 2 * s}, 1*s, core.RGBA(c.R, c.G, c.B, 120))
			x := br.X + 12*s
			switch k {
			case 1:
				x = br.X + 24*s
			case 2:
				x = br.X + 17*s
			}
			im.FillCircle(x, yy, 3*s, c)
		}
	}
}

func sameHitRect(a, b Hit) bool { return true }

// WidthRow 返回笔宽滑块的矩形，供拖动时换算取值。
func (t *Toolbar) WidthRow() core.Rect { return t.widthRow }

// OpacityRow 返回不透明度滑块的矩形。
func (t *Toolbar) OpacityRow() core.Rect { return t.opacityRow }

func toolUsable(t core.Tool, st ViewState) bool { return true }

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	neg := v < 0
	if neg {
		v = -v
	}
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func maxF(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
