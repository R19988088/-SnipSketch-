package ui

import (
	"math"

	"sketchshot/internal/core"
)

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
	HitClear
	HitDone
	HitPressure
	HitWidth
	HitOpacity
	HitToolParams
	HitPattern
	HitPopup
	HitPalette
	HitBrand
	// HitScrub 是工具条上可直接左右拖拽的数值（picSSS 的 _ScrubbableNumber）。
	HitScrub
	// HitLiqMode 是液化模式按钮：0 推动 / 1 膨胀 / 2 收缩。
	HitLiqMode
	// HitBrushTip 是普通画笔笔头小格：Row 0 圆形 / 1 三角，点哪个切哪个。
	HitBrushTip
	// HitBaseFill 是方形底色工具按钮：点一下选中“画白色方块”，再点一下退出。
	HitBaseFill
	// HitHandle 是面板左侧的拖动手把，按住可以把整条工具条拖到别处。
	HitHandle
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
	// 网点与液化在 picSSS 里用的是"尺寸 + 比例"和独立的液化直径。
	ParamToneDiameter
	ParamLiquifyDiameter
	// 混合画笔的笔径与三个混色参数。
	ParamMixWidth
	ParamMixBlend
	ParamMixDilution
	ParamMixPersist
	// ParamBaseOpacity 是方形底色层的透明度（0..100，显示为百分数）。
	ParamBaseOpacity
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
	// Key 是 HitScrub 绑定的参数。
	Key ParamKey
}

// Button 是工具条里一个可命中矩形。
type Button struct {
	Rect core.Rect
	Hit  Hit
}

// ViewState 是工具条绘制需要的应用状态（只读）。
type ViewState struct {
	Tool    core.Tool
	Color   core.Color
	Width   float64
	Opacity float64
	// BrushTip 是普通画笔的笔头形状：0 圆形 / 1 三角。
	BrushTip     int
	Pressure     bool
	CanUndo      bool
	CanRedo      bool
	IsPen        bool
	LastPressure float64
	BrushName    string
	PenSource    string
	DPI          float64
	// ScreenW/ScreenH 是屏幕逻辑尺寸，用于把弹出面板钳制在屏幕内。
	ScreenW float64
	ScreenH float64
	// 液化、网点、填充的参数，参数面板按当前工具显示对应行。
	LiqStrength     float64
	LiqHardness     float64
	ToneScale       float64
	ToneDensity     float64
	ToneAngle       float64
	BucketTolerance float64
	// MosaicBlock 是马赛克的块边长（px），与画笔直径互相独立。
	MosaicBlock float64
	// TonePattern 是当前选中的网屏图样（1..6）。
	TonePattern int
	// ToneDiameter 是网点笔的笔径（px，默认 24）；ToneScale 是网屏比例（倍率，默认 1.00）。
	ToneDiameter float64
	// MixWidth / MixBlend / MixDilution / MixPersist 是混合画笔自己的笔径与混色参数。
	MixWidth    float64
	MixBlend    float64
	MixDilution float64
	MixPersist  float64
	// LiquifyDiameter 是液化笔径（px，默认 120），与画笔直径互相独立。
	LiquifyDiameter float64
	// LiquifyMode 是液化模式：0 推动 / 1 膨胀 / 2 收缩。
	LiquifyMode int
	// BaseFillActive 表示当前是否选中了方形底色工具；
	// BaseFillOpacity 是这支工具画出的白方块透明度（0..1）。
	// 底色是用户手画的白色矩形，只局部遮挡底图，不铺满选区。
	BaseFillActive  bool
	BaseFillOpacity float64
}

// Toolbar 是单行浮动工具条：工具 | 撤销/复重 | 完成 | 色板 | 直径/不透明度/参数。
type Toolbar struct {
	Bounds     core.Rect
	Buttons    []Button
	Theme      Theme
	widthRow   core.Rect
	opacityRow core.Rect
	patterns   []core.Rect
	// selPill 是选中工具连同内联参数整块的灰色胶囊区域。
	selPill core.Rect
	// paramAnchor 是当前工具按钮的矩形，参数面板贴着它弹出。
	paramAnchor core.Rect
	titleRow    core.Rect
	// Popup 是当前展开的弹出面板（PopupNone/Width/Opacity/Params）。
	Popup     int
	popupRect core.Rect
	// popupS / popupRowH / popupPad 记录弹出面板的行高参数，命中按行号换算。
	popupS     float64
	popupRowH  int
	popupPad   int
	popupRowsN int
	// basePill 是工具条尾部“方形底色 + 透明度”整块的胶囊背景。
	basePill core.Rect
	// handle 是左侧拖动手把的命中区域。
	handle core.Rect
}

// toolsPerRow 限定一行工具数量，保证 1366 宽屏也能放下。
const toolsPerRow = 13

// Layout 计算工具条尺寸与按钮矩形。x,y 是工具条左上角（屏幕坐标）。
// 采用 picSSS 画板的排法：工具按钮固定 40，选中工具在按钮右侧就地展开参数
// （灰色圆角胶囊包住图标与数值），数值本身可以左右拖动，没有二级弹窗。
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
	t.popupRect = core.Rect{}
	t.Popup = PopupNone
	t.selPill = core.Rect{}
	t.basePill = core.Rect{}
	t.handle = core.Rect{}
	t.patterns = t.patterns[:0]

	cx := float64(x) + pad
	cy := float64(y) + pad

	// 左侧手把：只占一条窄带，点住它拖整条面板；六个小点提示“可抓”。
	handleW := 22 * s
	t.handle = core.Rect{int(cx), int(cy), int(handleW), int(btn)}
	t.Buttons = append(t.Buttons, Button{
		Rect: t.handle,
		Hit:  Hit{Kind: HitHandle},
	})
	cx += handleW

	for i, tool := range core.ToolOrder {
		var scrubs []scrubSpec
		modes := 0
		tipBtn := false
		if tool == st.Tool {
			scrubs, modes, tipBtn = paramBlock(tool, s)
		}
		w := btn
		for _, sc := range scrubs {
			w += sc.W
		}
		w += float64(modes) * 26 * s
		if tipBtn {
			w += 44 * s
		}
		pill := core.Rect{int(cx), int(cy), int(w), int(btn)}
		if tool == st.Tool {
			t.selPill = pill
			t.paramAnchor = pill
		}

		px := cx + btn
		for _, sc := range scrubs {
			r := core.Rect{int(px), int(cy), int(sc.W), int(btn)}
			t.Buttons = append(t.Buttons, Button{Rect: r, Hit: Hit{Kind: HitScrub, Key: sc.Key}})
			px += sc.W
		}
		if tipBtn {
			// 圆形 / 三角两个小格并排，当前笔头实心、另一个灰着，点哪个切哪个。
			side := 22 * s
			for k := 0; k < 2; k++ {
				r := core.Rect{int(px), int(cy) + int((btn-side)/2), int(side), int(side)}
				t.Buttons = append(t.Buttons, Button{Rect: r, Hit: Hit{Kind: HitBrushTip, Row: k}})
				px += side
			}
		}
		for m := 0; m < modes; m++ {
			side := 24 * s
			r := core.Rect{int(px), int(cy) + int((btn-side)/2), int(side), int(side)}
			t.Buttons = append(t.Buttons, Button{Rect: r, Hit: Hit{Kind: HitLiqMode, Row: m}})
			px += 26 * s
		}
		// 图标命中放最后：数值区跟图标有交叠时优先命数值。
		t.Buttons = append(t.Buttons, Button{
			Rect: core.Rect{int(cx), int(cy), int(btn), int(btn)},
			Hit:  Hit{Kind: HitTool, Tool: tool},
		})
		cx += w
		// 网点选中时，六个网屏图样紧跟网点胶囊之后、填充/液化之前（picSSS 的排法）。
		// 先补 grp-gap，再让循环末尾统一加 gap，净效果是一个组间距。
		if tool == core.ToolTone && st.Tool == core.ToolTone {
			cx += grp - gap
			sy := cy + (btn-sw)/2
			for i := 0; i < 6; i++ {
				r := core.Rect{int(cx), int(sy), int(sw), int(sw)}
				t.patterns = append(t.patterns, r)
				t.Buttons = append(t.Buttons, Button{Rect: r, Hit: Hit{Kind: HitPattern, Row: i}})
				cx += sw + swg
			}
			cx += grp - gap
		}
		if i < len(core.ToolOrder)-1 {
			cx += gap
		}
	}

	// 最后一组工具和色板之间留一个组间距。
	cx += grp - gap

	// 色板：七色固定色，点一下直接切换当前标注颜色。
	sy := cy + (btn-sw)/2
	for i, c := range core.Palette {
		r := core.Rect{int(cx), int(sy), int(sw), int(sw)}
		t.Buttons = append(t.Buttons, Button{Rect: r, Hit: Hit{Kind: HitColor, Color: c, Row: i}})
		cx += sw + swg
	}
	cx += grp - swg

	// 收尾：清空（垃圾桶）与保存
	for _, h := range []HitKind{HitClear, HitSave} {
		t.Buttons = append(t.Buttons, Button{
			Rect: core.Rect{int(cx), int(cy), int(btn), int(btn)},
			Hit:  Hit{Kind: h},
		})
		cx += btn + gap
	}
	cx -= gap

	// 方形底色：在主工具条最右侧，独立成一个“白色方块工具 + 透明度数值”的胶囊。
	// 点方块进入拖画模式，手动画出的白矩形在底图之上、笔触和网点之下。
	cx += grp
	baseNumW := 44 * s
	baseW := btn + baseNumW
	t.basePill = core.Rect{int(cx), int(cy), int(baseW), int(btn)}
	t.Buttons = append(t.Buttons, Button{
		Rect: core.Rect{int(cx), int(cy), int(btn), int(btn)},
		Hit:  Hit{Kind: HitBaseFill},
	})
	t.Buttons = append(t.Buttons, Button{
		Rect: core.Rect{int(cx + btn), int(cy), int(baseNumW), int(btn)},
		Hit:  Hit{Kind: HitScrub, Key: ParamBaseOpacity},
	})
	cx += baseW

	panelW := int(cx + pad - float64(x))
	panelH := int(btn + pad*2)
	t.Bounds = core.Rect{X: x, Y: y, W: panelW, H: panelH}

	t.widthRow = t.paramAnchor
	t.opacityRow = core.Rect{}
	t.popupS = s
	t.popupPad = 0
	t.popupRowH = 0
	t.popupRowsN = 0
}

// scrubSpec 是内联数值的宽度与绑定参数。
type scrubSpec struct {
	Key ParamKey
	W   float64
}

// paramBlock 返回某工具在按钮右侧就地展开的参数：可拖数值、液化模式按钮数量、
// 以及是否要显示普通画笔的笔头切换按钮。
func paramBlock(tool core.Tool, s float64) ([]scrubSpec, int, bool) {
	switch tool {
	case core.ToolPen:
		// 普通画笔：尺寸 + 笔头形状（圆形/三角）直接放在顶部工具条里切换。
		return []scrubSpec{{ParamWidth, 52 * s}}, 0, true
	case core.ToolPencil, core.ToolEraser:
		return []scrubSpec{{ParamWidth, 52 * s}}, 0, false
	case core.ToolMix:
		return []scrubSpec{
			{ParamMixWidth, 52 * s},
			{ParamMixBlend, 44 * s},
			{ParamMixDilution, 44 * s},
			{ParamMixPersist, 44 * s},
		}, 0, false
	case core.ToolTone:
		return []scrubSpec{
			{ParamToneDiameter, 58 * s},
			{ParamToneScale, 46 * s},
			{ParamToneDensity, 50 * s},
		}, 0, false
	case core.ToolBucket:
		return []scrubSpec{{ParamBucketTolerance, 36 * s}}, 0, false
	case core.ToolLiquify:
		return []scrubSpec{{ParamLiquifyDiameter, 52 * s}}, 3, false
	}
	return nil, 0, false
}

// scrubValueText 返回某个内联数值的显示文本，精度按 picSSS 的控件定义。
func scrubValueText(key ParamKey, st ViewState) string {
	switch key {
	case ParamWidth:
		return itoa(int(st.Width + 0.5))
	case ParamToneDiameter:
		return itoa(int(st.ToneDiameter + 0.5))
	case ParamToneScale:
		return f2(st.ToneScale)
	case ParamToneDensity:
		// 第三个内联数值是密度；加“密”前缀，避免和比例/直径混在一起。
		return "密" + itoa(int(st.ToneDensity+0.5))
	case ParamBucketTolerance:
		return itoa(int(st.BucketTolerance*100 + 0.5))
	case ParamLiquifyDiameter:
		return itoa(int(st.LiquifyDiameter + 0.5))
	case ParamMixWidth:
		return itoa(int(st.MixWidth + 0.5))
	case ParamMixBlend:
		return "混" + itoa(int(st.MixBlend*100+0.5))
	case ParamMixDilution:
		return "稀" + itoa(int(st.MixDilution*100+0.5))
	case ParamMixPersist:
		return "持" + itoa(int(st.MixPersist*100+0.5))
	case ParamBaseOpacity:
		return itoa(int(st.BaseFillOpacity*100 + 0.5))
	}
	return ""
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

// ShadowPad 返回面板外需要预留的透明留白（逻辑像素 × DPI）。
// 投影本身只扩散 PanelShadow，额外 2px 给向下的偏移，避免底边被裁掉。
func (t *Toolbar) ShadowPad(dpi float64) int {
	if dpi <= 0 {
		dpi = 1
	}
	return int(math.Ceil(t.Theme.PanelShadow*dpi + 2*dpi))
}

// drawShadow 在面板外侧画一圈柔和的小投影：按到圆角矩形边缘的距离做平方衰减，
// 面板随后以不透明底色盖住内部，只留下外侧渐隐的黑边。
func (t *Toolbar) drawShadow(im *core.Image, r core.FRect, s float64) {
	if im == nil || !im.Valid() {
		return
	}
	pad := t.Theme.PanelShadow * s
	if pad <= 0 {
		return
	}
	radius := t.Theme.PanelRadius * s
	shadow := core.FRect{X: r.X, Y: r.Y + 1.5*s, W: r.W, H: r.H}
	clip := im.ClipRect()
	x0 := int(math.Floor(shadow.X - pad))
	y0 := int(math.Floor(shadow.Y - pad))
	x1 := int(math.Ceil(shadow.Right() + pad))
	y1 := int(math.Ceil(shadow.Bottom() + pad))
	if x0 < clip.X {
		x0 = clip.X
	}
	if y0 < clip.Y {
		y0 = clip.Y
	}
	if x1 > clip.Right() {
		x1 = clip.Right()
	}
	if y1 > clip.Bottom() {
		y1 = clip.Bottom()
	}
	const maxAlpha = 46.0
	for y := y0; y < y1; y++ {
		py := float64(y) + 0.5
		for x := x0; x < x1; x++ {
			px := float64(x) + 0.5
			d := shadowRoundRectDist(px, py, shadow, radius)
			if d <= 0 || d >= pad {
				continue
			}
			f := 1 - d/pad
			im.BlendCoverage(x, y, core.RGBA(0, 0, 0, 255), uint8(f*f*maxAlpha+0.5))
		}
	}
}

// shadowRoundRectDist 返回点到圆角矩形外侧的有符号距离（内部为负）。
func shadowRoundRectDist(px, py float64, r core.FRect, radius float64) float64 {
	cx := r.X + r.W/2
	cy := r.Y + r.H/2
	radius = maxF(0, math.Min(radius, math.Min(r.W, r.H)/2))
	qx := math.Abs(px-cx) - (r.W/2 - radius)
	qy := math.Abs(py-cy) - (r.H/2 - radius)
	mx := maxF(qx, 0)
	my := maxF(qy, 0)
	return math.Sqrt(mx*mx+my*my) + math.Min(maxF(qx, qy), 0) - radius
}

// Draw 绘制整条工具条。hovered 为当前悬停控件（可为 HitNone）。
func (t *Toolbar) Draw(im *core.Image, st ViewState, hovered Hit, txt core.TextRenderer) {
	th := t.Theme
	s := st.DPI
	if s <= 0 {
		s = 1
	}
	r := core.FRect{float64(t.Bounds.X), float64(t.Bounds.Y), float64(t.Bounds.W), float64(t.Bounds.H)}

	// 小投影画在面板外侧的透明留白里，再叠不透明面板；独立窗口按像素 alpha 显示。
	t.drawShadow(im, r, s)
	im.FillRoundRectF(r, th.PanelRadius*s, th.PanelFill)
	// 玻璃高光：只在主题给了非零值时画（picSSS 浅色主题没有这层）
	if th.GlassTint.A > 0 {
		im.FillRoundRectF(core.FRect{r.X + 1, r.Y + 1, r.W - 2, s * 1.2}, th.PanelRadius*s, th.GlassTint)
	}
	im.StrokeRoundRectF(r, th.PanelRadius*s, s, th.PanelStroke)

	// 选中工具与它内联的参数数值共用一个灰色胶囊（picSSS 的 tool-selection-surface）
	if !t.selPill.Empty() {
		pill := core.FRect{float64(t.selPill.X), float64(t.selPill.Y), float64(t.selPill.W), float64(t.selPill.H)}
		im.FillRoundRectF(pill, th.BtnRadius*s, th.SelFill)
	}
	if !t.basePill.Empty() {
		pill := core.FRect{float64(t.basePill.X), float64(t.basePill.Y), float64(t.basePill.W), float64(t.basePill.H)}
		im.FillRoundRectF(pill, th.BtnRadius*s, core.RGB(255, 255, 255))
		im.StrokeRoundRectF(pill, th.BtnRadius*s, s, th.PanelStroke)
	}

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
	case core.ToolMix:
		return []ParamRow{
			{Label: "大小", Value: st.MixWidth, Min: 1, Max: 500, Format: formatPx, Key: ParamMixWidth},
			{Label: "混色", Value: st.MixBlend, Min: 0, Max: 1, Format: formatPct, Key: ParamMixBlend},
			{Label: "稀释", Value: st.MixDilution, Min: 0, Max: 1, Format: formatPct, Key: ParamMixDilution},
			{Label: "持久", Value: st.MixPersist, Min: 0, Max: 1, Format: formatPct, Key: ParamMixPersist},
		}
	}
	return nil
}

// popupRows 返回某个弹出面板要显示的行。
func popupRows(kind int, st ViewState) []ParamRow {
	switch kind {
	case PopupWidth:
		return []ParamRow{{Label: "直径", Value: st.Width, Min: 1, Max: 500, Format: formatPx, Key: ParamWidth}}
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
	case HitHandle:
		if hot {
			im.FillRoundRectF(br, th.BtnRadius*s, th.HoverFill)
		}
		// 右侧一条极淡分隔线，把手把和第一个工具分开。
		im.FillRectF(core.FRect{br.Right() - s, br.Y + 8*s, s, br.H - 16*s}, core.RGBA(0, 0, 0, 18))
		drawGrip(im, br.X+br.W/2-s/2, br.Y+br.H/2, s, hot)

	case HitTool:
		selected := st.Tool == b.Hit.Tool
		if hot && !selected {
			im.FillRoundRectF(br, th.BtnRadius*s, th.HoverFill)
		}
		c := th.Icon
		if !toolUsable(b.Hit.Tool, st) {
			c = th.IconDim
		}
		drawToolIcon(im, b.Hit.Tool, br.X+br.W/2, br.Y+br.H/2, th.IconSize*s, c)

	case HitScrub:
		if hot {
			im.FillRoundRectF(core.FRect{br.X + 1, br.Y + 3*s, br.W - 2, br.H - 6*s}, 6*s, core.RGBA(0, 0, 0, 10))
		}
		if txt != nil {
			v := scrubValueText(b.Hit.Key, st)
			label := txt.Render(v, 12.5*s, false, th.TextColor)
			if label.Valid() {
				im.Draw(label, int(br.X+(br.W-float64(label.W))/2), int(br.Y+(br.H-float64(label.H))/2))
			}
		}

	case HitBaseFill:
		if hot {
			im.FillCircle(br.X+br.W/2, br.Y+br.H/2, br.W/2, th.HoverFill)
		}
		side := br.W * 0.52
		sq := core.FRect{br.X + (br.W-side)/2, br.Y + (br.H-side)/2, side, side}
		// 方形底色固定是白色，不跟画笔颜色走；选中时用主色描边。
		im.FillRectF(sq, core.RGB(255, 255, 255))
		border := th.Icon
		if st.BaseFillActive {
			border = th.Accent
		}
		im.StrokeRoundRectF(sq, 2*s, 1.6*s, border)

	case HitBrushTip:
		active := st.BrushTip == b.Hit.Row
		if hot && !active {
			im.FillCircle(br.X+br.W/2, br.Y+br.H/2, br.W/2, th.HoverFill)
		}
		cx, cy := br.X+br.W/2, br.Y+br.H/2
		c := th.IconDim
		if active {
			c = th.Icon
		}
		if b.Hit.Row == 1 {
			// 三角图标（顶点朝上），和实际落笔的三角笔头对应。
			sz := br.W * 0.30
			im.FillPolygon([]core.Pt{
				{X: cx, Y: cy - sz},
				{X: cx - sz*0.9, Y: cy + sz*0.65},
				{X: cx + sz*0.9, Y: cy + sz*0.65},
			}, c)
		} else {
			im.FillCircle(cx, cy, br.W*0.27, c)
		}

	case HitLiqMode:
		selected := st.LiquifyMode == b.Hit.Row
		if hot || selected {
			fill := th.SelFill
			if selected {
				fill = core.RGB(133, 135, 145)
			}
			im.FillCircle(br.X+br.W/2, br.Y+br.H/2, br.W/2, fill)
		}
		c := th.Icon
		if selected {
			c = core.RGB(255, 255, 255)
		}
		drawLiqModeIcon(im, br.X+br.W/2, br.Y+br.H/2, br.W/2-6*s, b.Hit.Row, c)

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

	case HitUndo, HitRedo, HitCopy, HitPin, HitSave, HitCancel, HitClear:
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
		drawGlyph(im, "line_weight_outlined", br.X+br.W/2, br.Y+br.H/2, th.IconSize*s, th.Icon)

	case HitOpacity:
		if hot || t.Popup == PopupOpacity {
			im.FillRoundRectF(br, th.BtnRadius*s, th.SelFill)
		}
		drawGlyph(im, "opacity_outlined", br.X+br.W/2, br.Y+br.H/2, th.IconSize*s, th.Icon)

	case HitToolParams:
		if hot || t.Popup == PopupParams {
			im.FillRoundRectF(br, th.BtnRadius*s, th.SelFill)
		}
		drawGlyph(im, "tune_outlined", br.X+br.W/2, br.Y+br.H/2, th.IconSize*s, th.Icon)
	}
}

func sameHitRect(a, b Hit) bool { return a.Row == b.Row }

// toolValueText 返回工具按钮里内联显示的数值；没有就返回空串。
func toolValueText(t core.Tool, st ViewState) string {
	switch t {
	case core.ToolPen, core.ToolPencil:
		return itoa(int(st.Width + 0.5))
	case core.ToolMix:
		return itoa(int(st.MixWidth + 0.5))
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

// f2 保留两位小数（网点比例按 picSSS 显示 1.00）。
func f2(v float64) string {
	d := int(v*100 + 0.5)
	if d < 0 {
		d = 0
	}
	return itoa(d/100) + "." + itoa(d/10%10) + itoa(d%10)
}

// drawGrip 画手把上的六个小圆点（两列三行），悬停时加深。
func drawGrip(im *core.Image, cx, cy, s float64, hot bool) {
	c := core.RGBA(52, 52, 58, 110)
	if hot {
		c = core.RGBA(52, 52, 58, 180)
	}
	for row := -1; row <= 1; row++ {
		for col := -1; col <= 1; col += 2 {
			im.FillCircle(cx+float64(col)*2.8*s, cy+float64(row)*4.2*s, 1.3*s, c)
		}
	}
}

// drawLiqModeIcon 画液化模式按钮：0 推动（四向箭头）/ 1 膨胀（向外）/ 2 收缩（向内）。
func drawLiqModeIcon(im *core.Image, cx, cy, r float64, mode int, c core.Color) {
	head := func(x, y, dx, dy float64) {
		// 箭头头部：以 (x,y) 为尖端，朝 (dx,dy) 方向
		px := -dy
		p := 2.4
		tip := core.Pt{X: x, Y: y}
		b1 := core.Pt{X: x - dx*4*p - px*2*p, Y: y - dy*4*p - px*2*p}
		b2 := core.Pt{X: x - dx*4*p + px*2*p, Y: y - dy*4*p + px*2*p}
		im.FillPolygon([]core.Pt{tip, b1, b2}, c)
	}
	shaft := func(x1, y1, x2, y2 float64) {
		im.FillRectF(core.FRect{x1 - 1.2, y1 - 1.2, 2.4, 2.4}, c)
		_ = x2
		_ = y2
	}
	_ = shaft
	switch mode {
	case 0: // 推动：十字四向箭头，两头都带尖
		im.FillRectF(core.FRect{cx - r*0.75, cy - 1.2, r * 1.5, 2.4}, c)
		im.FillRectF(core.FRect{cx - 1.2, cy - r*0.75, 2.4, r * 1.5}, c)
		head(cx+r*0.95, cy, 1, 0)
		head(cx-r*0.95, cy, -1, 0)
		head(cx, cy+r*0.95, 0, 1)
		head(cx, cy-r*0.95, 0, -1)
	case 1: // 膨胀：箭头从中心向外
		for _, d := range [][2]float64{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			head(cx+d[0]*r*0.95, cy+d[1]*r*0.95, d[0], d[1])
			im.FillRectF(core.FRect{cx + d[0]*r*0.25 - 1.0, cy + d[1]*r*0.25 - 1.0, 2.0, 2.0}, c)
		}
	case 2: // 收缩：箭头从外圈朝中心
		for _, d := range [][2]float64{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			head(cx+d[0]*r*0.15, cy+d[1]*r*0.15, -d[0], -d[1])
			im.FillRectF(core.FRect{cx + d[0]*r*0.65 - 1.0, cy + d[1]*r*0.65 - 1.0, 2.0, 2.0}, c)
		}
	}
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

// HandleRect 返回左侧拖动手把的矩形（屏幕坐标）。
func (t *Toolbar) HandleRect() core.Rect { return t.handle }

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
