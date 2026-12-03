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
	HitPalette
	HitBrand
)

// Hit 描述一次命中。
type Hit struct {
	Kind  HitKind
	Tool  core.Tool
	Color core.Color
	Rect  core.Rect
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
	titleRow core.Rect
}

// toolsPerRow 限定一行工具数量，保证 1366 宽屏也能放下。
const toolsPerRow = 13

// Layout 计算工具条尺寸与按钮矩形。x,y 是工具条左上角（屏幕坐标）。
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
	rowGap := th.RowGap * s

	t.Buttons = t.Buttons[:0]

	// 第一行：8 个工具 + 分隔 + 撤销/重做 + 分隔 + 保存/取消 + Done
	toolsW := float64(len(core.ToolOrder))*btn + float64(len(core.ToolOrder)-1)*gap
	sepW := grp
	undoW := 2*btn + gap
	actW := 2*btn + gap
	doneW := 62 * s
	total1 := toolsW + sepW + undoW + sepW + actW + gap + doneW

	// 第二行：7 色 + 直径滑块 + 不透明度滑块
	colorsW := float64(len(core.Palette))*sw + float64(len(core.Palette)-1)*swg
	sliderW := 118 * s
	second := colorsW + grp + sliderW + 14*s + sliderW

	contentW := maxF(total1, second)
	panelW := int(contentW + pad*2)
	row1H := btn
	row2H := maxF(btn, sw)
	panelH := int(pad*2 + row1H + rowGap + row2H)

	t.Bounds = core.Rect{X: x, Y: y, W: panelW, H: panelH}

	// --- 第一行 ---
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
	for _, h := range []HitKind{HitUndo, HitRedo} {
		t.Buttons = append(t.Buttons, Button{
			Rect: core.Rect{int(cx), int(cy), int(btn), int(btn)},
			Hit:  Hit{Kind: h},
		})
		cx += btn + gap
	}
	cx += grp - gap
	for _, h := range []HitKind{HitSave, HitCancel} {
		t.Buttons = append(t.Buttons, Button{
			Rect: core.Rect{int(cx), int(cy), int(btn), int(btn)},
			Hit:  Hit{Kind: h},
		})
		cx += btn + gap
	}
	cx += 2
	t.Buttons = append(t.Buttons, Button{
		Rect: core.Rect{int(cx), int(cy), int(doneW), int(btn)},
		Hit:  Hit{Kind: HitDone},
	})

	// --- 第二行 ---
	rx := float64(x) + pad
	ry := float64(y) + pad + row1H + rowGap + (row2H-sw)/2
	for i, c := range core.Palette {
		t.Buttons = append(t.Buttons, Button{
			Rect: core.Rect{int(rx), int(ry), int(sw), int(sw)},
			Hit:  Hit{Kind: HitColor, Color: c},
		})
		rx += sw + swg
		_ = i
	}
	rx += grp - swg

	// 直径滑块
	t.widthRow = core.Rect{int(rx), int(ry + sw/2 - 10*s), int(sliderW), int(20 * s)}
	t.Buttons = append(t.Buttons, Button{Rect: t.widthRow, Hit: Hit{Kind: HitWidth}})
	rx += sliderW + 14*s

	// 不透明度滑块
	t.opacityRow = core.Rect{int(rx), int(ry + sw/2 - 10*s), int(sliderW), int(20 * s)}
	t.Buttons = append(t.Buttons, Button{Rect: t.opacityRow, Hit: Hit{Kind: HitOpacity}})
}

// At 返回坐标下的命中（没有则 HitNone）。
func (t *Toolbar) At(x, y int) Hit {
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

	// 投影 + 面板 + 顶部高光
	if !t.SkipShadow {
		im.DropShadow(r, th.PanelRadius*s, th.PanelShadow*s, 150)
	}
	im.FillRoundRectF(r, th.PanelRadius*s, th.PanelFill)
	// 玻璃高光：上沿一条弱渐变带
	im.FillRoundRectF(core.FRect{r.X + 1, r.Y + 1, r.W - 2, s * 1.2}, th.PanelRadius*s, th.GlassTint)
	im.StrokeRoundRectF(r, th.PanelRadius*s, s, th.PanelStroke)

	for _, b := range t.Buttons {
		t.drawButton(im, st, b, hovered, txt)
	}

	// 右下角显示当前笔头与线宽（参考 picSSS 工具条上的笔头名 + "12"）
	if txt != nil {
		label := st.BrushName
		if label == "" {
			label = st.Tool.Name()
		}
		text := label + "   " + itoa(int(st.Width+0.5)) + " px   " + itoa(int(st.Opacity*100+0.5)) + "%"
		if st.PenSource != "" {
			text += "   ·   " + st.PenSource
		}
		img := txt.Render(text, 11.5*s, false, th.Muted)
		if img.Valid() {
			im.Draw(img,
				t.Bounds.X+t.Bounds.W-int(14*s)-img.W,
				t.widthRow.Y+t.widthRow.H/2-img.H/2)
		}
	}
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
			im.StrokeRoundRectF(br, th.BtnRadius*s, s, core.RGBA(58, 140, 255, 150))
		}
		c := th.Icon
		if selected {
			c = core.RGB(120, 180, 255)
		} else if !toolUsable(b.Hit.Tool, st) {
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
			im.StrokeCircle(cx, cy, half+2.5*s, 2*s, core.RGB(58, 140, 255))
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
		trackY := br.Y + br.H/2
		track := core.FRect{br.X, trackY - 2*s, br.W, 4 * s}
		im.FillRoundRectF(track, 2*s, core.RGBA(255, 255, 255, 30))
		frac := clamp01((st.Width - 1) / 63)
		knobX := br.X + 10*s + frac*(br.W-20*s)
		im.FillCircle(knobX, trackY, 8*s, core.RGB(58, 140, 255))
		im.FillCircle(knobX, trackY, 2.5*s, core.RGBA(255, 255, 255, 220))

	case HitOpacity:
		trackY := br.Y + br.H/2
		track := core.FRect{br.X, trackY - 2*s, br.W, 4 * s}
		im.FillRoundRectF(track, 2*s, core.RGBA(255, 255, 255, 30))
		frac := clamp01((st.Opacity - 0.05) / 0.95)
		knobX := br.X + 10*s + frac*(br.W-20*s)
		im.FillCircle(knobX, trackY, 8*s, core.RGB(245, 158, 11))
		im.FillCircle(knobX, trackY, 2.5*s, core.RGBA(255, 255, 255, 220))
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
