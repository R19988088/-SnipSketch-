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
	HitToolParams
	HitPattern
	HitPopup
	HitPalette
	HitBrand
)

// 弹出面板的内容：直径、画笔不透明度、当前工具参数。
const (
	PopupNone = iota
	PopupWidth
	PopupOpacity
	PopupParams
)

// ParamKey 标识面板某一行绑定到哪个参数，app 据此回写。
type ParamKey int

const (
	ParamNone ParamKey = iota
	ParamWidth
	ParamOpacity
	ParamLiquifyStrength
	ParamLiquifyHardness
	ParamToneScale
	ParamToneDensity
	ParamToneAngle
	ParamBucketTolerance
	ParamMosaicBlock
)

// ParamRow 是参数面板的一行：标签、当前值、范围、显示格式、回写键。
type ParamRow struct {
	Label  string
	Value  float64
	Min    float64
	Max    float64
	Format int
	Key    ParamKey
}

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
	// ScreenW/ScreenH 是屏幕逻辑尺寸，用于把弹出面板钳制在屏幕内。
	ScreenW float64
	ScreenH float64
	// 液化、网点、填充的参数，参数面板按当前工具显示对应行。
	LiqStrength float64
	LiqHardness float64
	ToneScale   float64
	ToneDensity float64
	ToneAngle   float64
	BucketTolerance float64
	// MosaicBlock 是马赛克的块边长（px），与画笔直径互相独立。
	MosaicBlock float64
	// TonePattern 是当前选中的网屏图样（1..6）。
	TonePattern int
}

// Toolbar 是单行浮动工具条：工具 | 撤销/复重 | 完成 | 色板 | 直径/不透明度/参数。
type Toolbar struct {
	Bounds  core.Rect
	Buttons []Button
	Theme   Theme
	// SkipShadow 为真时不画投影，由调用方复用缓存好的阴影层。
	SkipShadow bool
	widthRow core.Rect
	opacityRow core.Rect
	patterns  []core.Rect
	// paramAnchor 是当前工具按钮的矩形，参数面板贴着它弹出。
	paramAnchor core.Rect
	titleRow core.Rect
	// Popup 是当前展开的弹出面板（PopupNone/Width/Opacity/Params）。
	Popup     int
	popupRect core.Rect
	// popupS / popupRowH / popupPad 记录弹出面板的行高参数，命中按行号换算。
	popupS    float64
	popupRowH int
	popupPad  int
	popupRowsN int
}

// toolsPerRow 限定一行工具数量，保证 1366 宽屏也能放下。
const toolsPerRow = 13

// Layout 计算工具条尺寸与按钮矩形。x,y 是工具条左上角（屏幕坐标）。
// 对齐 picSSS 的单行 56px 工具条：工具 | 撤销/重做/保存/取消 | 完成 | 色板 | 三个弹出滑块。
func (t *Toolbar) Layout(x, y int, st ViewState) {
	// 当前工具没有专属参数时，参数面板不该存在
	if t.Popup == PopupParams && len(popupRows(t.Popup, st)) == 0 {
		t.Popup = PopupNone
	}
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

	// 工具按钮的宽度按"图标 + 内联数值"算：画笔/铅笔带直径，网点带大小与密度
	toolsW := 0.0
	for i, tool := range core.ToolOrder {
		toolsW += toolPillW(tool, s, btn)
		if i > 0 {
			toolsW += gap
		}
	}
	actionW := 4*btn + 3*gap
	doneW := 62 * s
	colorsW := float64(len(core.Palette))*sw + float64(len(core.Palette)-1)*swg
	patternW := 0.0
	if st.Tool == core.ToolTone {
		patternW = 6*sw + 5*swg + grp
	}
	slidersW := 2*btn + gap

	contentW := toolsW + patternW + grp + actionW + grp + doneW + grp + colorsW + grp + slidersW
	panelW := int(contentW + pad*2)
	panelH := int(btn + pad*2)

	t.Bounds = core.Rect{X: x, Y: y, W: panelW, H: panelH}

	cx := float64(x) + pad
	cy := float64(y) + pad

	for i, tool := range core.ToolOrder {
		w := toolPillW(tool, s, btn)
		r := core.Rect{int(cx), int(cy), int(w), int(btn)}
		t.Buttons = append(t.Buttons, Button{Rect: r, Hit: Hit{Kind: HitTool, Tool: tool}})
		if tool == st.Tool {
			t.paramAnchor = r
		}
		cx += w
		if i < len(core.ToolOrder)-1 {
			cx += gap
		}
	}

	// 网点选中时，六个网屏图样紧跟在工具后面（picSSS 的排法）
	t.patterns = t.patterns[:0]
	sy := cy + (btn-sw)/2
	if st.Tool == core.ToolTone {
		cx += grp - gap
		for i := 0; i < 6; i++ {
			r := core.Rect{int(cx), int(sy), int(sw), int(sw)}
			t.patterns = append(t.patterns, r)
			t.Buttons = append(t.Buttons, Button{Rect: r, Hit: Hit{Kind: HitPattern, Row: i}})
			cx += sw + swg
		}
		cx += grp - swg
	} else {
		cx += grp - gap
	}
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

	// 色板：与工具按钮同样垂直居中，选中色用 3px 深色描边（picSSS 的写法）
	for _, c := range core.Palette {
		t.Buttons = append(t.Buttons, Button{
			Rect: core.Rect{int(cx), int(sy), int(sw), int(sw)},
			Hit:  Hit{Kind: HitColor, Color: c},
		})
		cx += sw + swg
	}
	cx += grp - swg

	// 两个弹出控件：直径 / 画笔不透明度
	t.widthRow = core.Rect{int(cx), int(cy), int(btn), int(btn)}
	t.Buttons = append(t.Buttons, Button{Rect: t.widthRow, Hit: Hit{Kind: HitWidth}})
	cx += btn + gap
	t.opacityRow = core.Rect{int(cx), int(cy), int(btn), int(btn)}
	t.Buttons = append(t.Buttons, Button{Rect: t.opacityRow, Hit: Hit{Kind: HitOpacity}})

	// 弹出面板位置：贴在被点按钮下方，按屏幕宽度钳制
	t.popupRect = core.Rect{}
	if t.Popup != PopupNone {
		anchor := t.widthRow
		pw := int(280 * s)
		ph := int(44 * s)
		switch t.Popup {
		case PopupOpacity:
			anchor = t.opacityRow
		case PopupParams:
			anchor = t.paramAnchor
			if anchor.Empty() {
				anchor = t.widthRow
			}
			// 多行参数：左侧标签 60px + 轨道 + 右侧数值 56px
			pw = int(320 * s)
			ph = int(float64(len(popupRows(t.Popup, st)))*34*s + 12*s)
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
	t.popupRowH = int(34 * s)
	t.popupRowsN = len(popupRows(t.Popup, st))
}

// toolPillW 返回某个工具按钮的宽度：图标之外再留出内联数值的位置。
func toolPillW(t core.Tool, s, btn float64) float64 {
	switch t {
	case core.ToolPen, core.ToolPencil:
		return btn + 24*s
	case core.ToolTone:
		return btn + 48*s
	}
	return btn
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
	for i, pr := range popupRows(t.Popup, st) {
		row := core.FRect{r.X, r.Y + float64(t.popupPad) + float64(i*t.popupRowH), r.W, float64(t.popupRowH)}
		t.drawSliderRow(im, st, txt, row, pr)
	}
}

// drawSliderRow 画一行：左侧标签、中间轨道、右侧数值，全部与 picSSS 的 _popupSlider 同款。
func (t *Toolbar) drawSliderRow(im *core.Image, st ViewState, txt core.TextRenderer, row core.FRect, pr ParamRow) {
	th := t.Theme
	s := st.DPI
	if s <= 0 {
		s = 1
	}
	frac := clamp01((pr.Value - pr.Min) / (pr.Max - pr.Min))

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
	lv := txt.Render(pr.Label, 12*s, false, th.TextColor)
	if lv.Valid() {
		im.Draw(lv, int(row.X+pad), int(row.Y+row.H/2)-lv.H/2)
	}
	val := txt.Render(formatValue(pr.Value, pr.Format), 11.5*s, false, th.Muted)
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

// ParamRows 返回当前工具的专属参数行；没有专属参数时返回 nil。
// 画笔类的直径与不透明度走工具条上两个独立按钮，不重复放进这里。
func ParamRows(st ViewState) []ParamRow {
	switch st.Tool {
	case core.ToolBucket:
		return []ParamRow{
			{Label: "容差", Value: st.BucketTolerance, Min: 0.01, Max: 0.5, Format: formatPct, Key: ParamBucketTolerance},
		}
	case core.ToolLiquify:
		return []ParamRow{
			{Label: "强度", Value: st.LiqStrength, Min: 0.05, Max: 1, Format: formatPct, Key: ParamLiquifyStrength},
			{Label: "硬度", Value: st.LiqHardness, Min: 0, Max: 1, Format: formatPct, Key: ParamLiquifyHardness},
		}
	case core.ToolTone:
		return []ParamRow{
			{Label: "大小", Value: st.ToneScale, Min: 0.1, Max: 8, Format: formatScale, Key: ParamToneScale},
			{Label: "密度", Value: st.ToneDensity, Min: 1, Max: 100, Format: formatRaw, Key: ParamToneDensity},
		}
	case core.ToolMosaic:
		return []ParamRow{
			{Label: "块大小", Value: st.MosaicBlock, Min: 3, Max: 64, Format: formatPx, Key: ParamMosaicBlock},
		}
	}
	return nil
}

// popupRows 返回某个弹出面板要显示的行。
func popupRows(kind int, st ViewState) []ParamRow {
	switch kind {
	case PopupWidth:
		return []ParamRow{{Label: "直径", Value: st.Width, Min: 1, Max: 64, Format: formatPx, Key: ParamWidth}}
	case PopupOpacity:
		return []ParamRow{{Label: "不透明度", Value: st.Opacity, Min: 0.05, Max: 1, Format: formatPct, Key: ParamOpacity}}
	case PopupParams:
		return ParamRows(st)
	}
	return nil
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

// PopupRows 返回当前面板的行数（Layout 时按工具算好）。
func (t *Toolbar) PopupRows() int { return t.popupRowsN }

// PopupRowAt 把面板内的纵坐标换算成行号。
func (t *Toolbar) PopupRowAt(y int) int {
	if t.popupRowH <= 0 || t.popupRowsN <= 0 {
		return 0
	}
	i := (y - t.popupRect.Y - t.popupPad) / t.popupRowH
	if i < 0 {
		i = 0
	}
	if i >= t.popupRowsN {
		i = t.popupRowsN - 1
	}
	return i
}

// PopupSliderAt 返回第 row 行滑块轨道的可拖区域（屏幕坐标）。
func (t *Toolbar) PopupSliderAt(row int) core.Rect {
	if t.Popup == PopupNone || row < 0 || row >= t.popupRowsN {
		return core.Rect{}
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
		// 画笔 / 铅笔 / 网点把当前数值直接写在按钮里（picSSS 的做法）
		iconCx := br.X + br.W/2
		if v := toolValueText(b.Hit.Tool, st); v != "" {
			iconCx = br.X + 18*s + 2*s
		}
		drawToolIcon(im, b.Hit.Tool, iconCx, br.Y+br.H/2, th.IconSize*s, c)
		if txt != nil {
			if v := toolValueText(b.Hit.Tool, st); v != "" {
				label := txt.Render(v, 12.5*s, b.Hit.Tool != core.ToolTone, th.TextColor)
				if label.Valid() {
					im.Draw(label, int(iconCx+th.IconSize*s/2+6*s), int(br.Y+br.H/2)-label.H/2)
				}
			}
		}

	case HitPattern:
		cx, cy := br.X+br.W/2, br.Y+br.H/2
		half := br.W / 2
		im.FillCircle(cx, cy, half-1, core.RGB(255, 255, 255))
		drawToneGlyph(im, cx, cy, half-5*s, b.Hit.Row+1, th.Icon)
		if b.Hit.Row+1 == st.TonePattern {
			im.StrokeCircle(cx, cy, half-1, 3*s, core.RGB(17, 17, 17))
		} else {
			im.StrokeCircle(cx, cy, half-1, 1*s, core.RGB(200, 200, 204))
		}
		if hot {
			im.StrokeCircle(cx, cy, half+1.5*s, 1.5*s, core.RGBA(255, 255, 255, 150))
		}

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
		if b.Hit.Color.IsLight() && st.Color != b.Hit.Color {
			im.StrokeCircle(cx, cy, half-0.5, 1, core.RGBA(0, 0, 0, 60))
		}
		// 选中色：3px 深色描边压在色块边缘，与 picSSS 的 3px 边框一致
		if st.Color == b.Hit.Color {
			im.StrokeCircle(cx, cy, half-1.5, 3*s, core.RGB(17, 17, 17))
		}
		if hot {
			im.StrokeCircle(cx, cy, half+3*s, 1.5*s, core.RGBA(255, 255, 255, 150))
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

	case HitToolParams:
		if hot || t.Popup == PopupParams {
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

// toolValueText 返回工具按钮里内联显示的数值；没有就返回空串。
func toolValueText(t core.Tool, st ViewState) string {
	switch t {
	case core.ToolPen, core.ToolPencil:
		return itoa(int(st.Width + 0.5))
	case core.ToolTone:
		return f1(st.ToneScale) + " " + itoa(int(st.ToneDensity+0.5))
	}
	return ""
}

// f1 保留一位小数。
func f1(v float64) string {
	d := int(v*10 + 0.5)
	if d < 0 {
		d = 0
	}
	return itoa(d/10) + "." + itoa(d%10)
}

// drawToneGlyph 画一个网屏图样缩略图，对应六种预设的视觉差别。
func drawToneGlyph(im *core.Image, cx, cy, r float64, pattern int, c core.Color) {
	switch pattern {
	case 1: // 细点
		for gy := -1; gy <= 1; gy++ {
			for gx := -1; gx <= 1; gx++ {
				im.FillCircle(cx+float64(gx)*r*0.60, cy+float64(gy)*r*0.60, r*0.16, c)
			}
		}
	case 2: // 中点
		for gy := -1; gy <= 1; gy++ {
			for gx := -1; gx <= 1; gx++ {
				im.FillCircle(cx+float64(gx)*r*0.62, cy+float64(gy)*r*0.62, r*0.24, c)
			}
		}
	case 3: // 密点
		for gy := -2; gy <= 2; gy++ {
			for gx := -2; gx <= 2; gx++ {
				im.FillCircle(cx+float64(gx)*r*0.38, cy+float64(gy)*r*0.38, r*0.15, c)
			}
		}
	case 4: // 横线
		for i := -1; i <= 1; i++ {
			im.FillRectF(core.FRect{cx - r, cy + float64(i)*r*0.52 - r*0.09, 2 * r, r * 0.18}, c)
		}
	case 5: // 斜线
		for i := -1; i <= 1; i++ {
			for k := 0; k < 5; k++ {
				x := cx + float64(i)*r*0.55 + (float64(k)-2)*r*0.30
				y := cy + (float64(k)-2)*r*0.30
				im.FillCircle(x, y, r*0.11, c)
			}
		}
	case 6: // 交叉网
		for i := -1; i <= 1; i++ {
			im.FillRectF(core.FRect{cx - r, cy + float64(i)*r*0.52 - r*0.08, 2 * r, r * 0.16}, c)
			im.FillRectF(core.FRect{cx + float64(i)*r*0.52 - r*0.08, cy - r, r * 0.16, 2 * r}, c)
		}
	}
}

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
