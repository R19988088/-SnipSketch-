package app

import (
	"image"
	"image/png"
	"math"
	"math/rand"
	"os"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"sketchshot/internal/core"
	"sketchshot/internal/ui"
)

type Mode int

// DimKeepPercent 是选区外保留的亮度百分比：88 表示只压暗 12%，看着仍是"变暗一点点"。
// 想更暗就调小（如 80），想更亮就调大（如 92）。
const DimKeepPercent = 88

const (
	ModeSelect Mode = iota
	ModeEdit
)

// TextInput 由平台层实现：弹出原生输入框，支持中文 IME。
type TextInput interface {
	Ask(prompt, initial string, onDone func(text string))
}

type App struct {
	Screen  *core.Image // 虚拟桌面截图
	OriginX int         // 虚拟桌面原点（多显示器可能为负）
	OriginY int
	DPI     float64

	Mode     Mode
	Sel      core.Rect // 选区（屏幕图像坐标）
	DragFrom core.Pt
	DragTo   core.Pt
	Dragging bool
	HasSel   bool

	Layer *core.Image // 标注层
	Src   *core.Image // 选区原图（马赛克取样）
	Items []core.Item
	Redo  []core.Item
	// layerEmpty 表示标注层还没有任何非透明像素；此时 paintRect 直接跳过合成，
	// 省掉 4K 全屏 800 万像素的逐像素 alpha 扫描。
	layerEmpty bool

	NumberN int

	Tool core.Tool
	// lastBrush 记住最后一次选中的画笔（画笔/混合画笔/铅笔），
	// 其他工具下按 B 直接切回它；画笔模式下按 B 则依次换下一支画笔。
	lastBrush core.Tool
	Color     core.Color
	Width     float64
	Opacity   float64
	// BaseFillOpacity 是方形底色工具当前透明度（0..1）；拖工具条右侧数值改它。
	// 方形底色是独立 BasePatch 层：白色实心矩形局部遮挡底图，位于笔触与网点之下。
	BaseFillOpacity float64
	BasePatch       *core.Image
	basePrevTool    core.Tool
	// BrushTip 是基础画笔的笔头形状：0 圆形（默认）/ 1 三角。
	BrushTip int
	// ToolbarOnSeparateWindow 为 true 时工具条由独立窗口显示，
	// 主覆盖层不再合成它；这样投影交给系统 DWM 画。
	ToolbarOnSeparateWindow bool
	// ToneScale 是网点比例（0.1..8）；ToneDiameter 是网点笔径（px）。
	ToneScale    float64
	ToneDiameter float64
	// LiquifyDiameter 是液化笔径（px，默认 120），与画笔直径独立；LiquifyMode 0 推动 / 1 膨胀 / 2 收缩。
	LiquifyDiameter float64
	LiquifyMode     int
	LiqHardness     float64
	// LiqStrength 是液化笔刷强度（0..1，rust 默认 1.0）；
	// ToneDensity/ToneAngle 是网点密度（0..100）与角度（0..90）。
	LiqStrength float64
	ToneDensity float64
	ToneAngle   float64
	// BucketTolerance 是油漆桶的颜色容差（0.01..0.5）。
	BucketTolerance float64
	// MosaicBlock 是马赛克块边长（px），与画笔直径互相独立。
	MosaicBlock float64
	// TonePattern 是网屏图样（1..6），与 core.TonePresets 对应。
	TonePattern int
	// ToneProfiles 是六种网屏各自的参数；拖动密度/比例/角度时只改当前图样这一份。
	// 已画好的同图样网点会按新参数原地重放，不需要重新画。
	ToneProfiles [6]core.ToneProfile
	// MixWidth / MixBlend / MixDilution / MixPersist 是混合画笔（ToolMix）的参数，
	// 和普通画笔的 Width 完全独立：切到混合画笔时用它自己的笔径。
	MixWidth    float64
	MixBlend    float64
	MixDilution float64
	MixPersist  float64
	// mixTouched 表示本进程真的改过混色参数：没改过就不把混色写回设置文件，
	// 免得设置页刚改完、工具条随手改个笔宽又把它盖回去。
	mixTouched bool
	Pressure   bool
	PS         core.PressureSettings
	// PenSource 是当前压感链路，显示在 HUD 和笔尖旁，方便确认走的 WinTab 还是 Windows Ink。
	PenSource string

	stroke  *core.Stroke
	mask    *core.Mask
	curItem *core.Item
	// Tone 是独立的网点层：网点只落在这里，永远叠在标注层之上。
	// 对齐 picSSS 的 tone 纸（tone 掩码与 raster 分开存）：液化只推标注层，
	// 网点一个像素都不会被采样；调密度/角度只是重算这张层，别的笔迹原样不动。
	Tone *core.Image
	// toneSeq 给网点发稳定编号：撤销/擦除会让 Items 下标变，编号不会。
	// 液化的几何映射按编号记，网点被液化后仍然能按几何重算。
	toneSeq uint64
	// toneBox 是网点层当前的总包围盒，液化拖动时用它算失效区。
	toneBox core.Rect
	// liqDirty 是本次液化真正改过的区域：提笔提交只在这块里重采样。
	liqDirty core.Rect
	// liqTonePreview 是拖动期每一条网点当前已画到屏幕上的几何。
	// 网点不走像素双线性：每步按当前位移场把几何重画成清晰网屏，
	// 旧位置和新位置一起清掉重画，所以松手不需要再还原/跳一次。
	liqTonePreview map[uint64][]core.Pt
	// 网点也走同一套压感稳定器：压力→笔径只有一条链路。
	toneStab    *core.Stabilizer
	toneLast    core.Pt
	toneLastW   float64
	widthDrag   bool
	opacityDrag bool
	popupDrag   int // 0 无；ui.PopupWidth/Opacity/Params 表示正在操作哪个弹出面板
	popupRow    int // 正在拖的行号（多行滑块面板）
	pressDrag   bool
	// scrubKey 非零表示正在左右拖工具条上的内联数值；scrubRemainder 累计不足 4px 的位移。
	scrubKey       ui.ParamKey
	scrubValue     float64
	scrubRemainder float64
	scrubLastX     float64
	// 液化期间的快照与位移场：一次拖动一套，收笔即释放。
	liquifySnap  *core.Image
	liquifyField *core.LiquifyField
	// popupBox 记录上次画出的滑块面板区域，收起/移动时用来涂回背景。
	popupBox core.Rect

	// labelImg/hudImg 缓存文字位图：选区拖动一次会刷十几条边缘，
	// 每条都重新排版整段文字是 4K 下选区卡顿的主要来源之一。
	labelKey string
	labelImg *core.Image
	hudKey   string
	hudImg   *core.Image

	TextR  core.TextRenderer
	TextIn TextInput

	Hover       ui.Hit
	Toolbar     ui.Toolbar
	ShowToolbar bool
	// 面板被手把拖动过之后记住绝对位置，后续切工具/改参数不再自动跳回选区旁。
	tbManual     bool
	tbX, tbY     int
	tbDrag       bool
	tbGrab       core.Pt
	Cursor       core.Pt
	PenActive    bool
	LastPressure float64
	Message      string

	OnDone   func(img *image.RGBA)
	OnCancel func()
	OnCopy   func(img *image.RGBA)
	OnPin    func(img *image.RGBA)
	OnSave   func(img *image.RGBA)
	OnText   func(prompt, initial string, onDone func(string))

	// 增量渲染：Out 指向窗口后台缓冲，Base 是只压暗一点点的底图，
	// Program 是工具条的离屏缓存，dirty 记录待重绘区域。
	Out     *core.Image
	Base    *core.Image
	Program *core.Image
	progX   int
	progY   int
	// ProgVersion 每次工具条位图重建时递增，独立窗口据此判断是否需要重新上传。
	ProgVersion int
	tbDirty     bool
	// PopupImg 是弹出面板的内容图（透明底），ppVer 是它的版本号。
	PopupImg *core.Image
	ppVer    int
	ppDirty  bool
	// dirtyRects 是本次待重绘的多个独立矩形。不能合并成一个包围盒：
	// 光标在左上、工具条在下方时，包围盒会变成整屏，4K 下每笔都会卡一下。
	dirtyRects []core.Rect

	preDrag   *core.Image // 拖动标注前标注层的副本
	preTone   *core.Image // 同上，网点层的副本（移动工具要连网点一起搬）
	preBase   *core.Image // 同上，方形底色层的副本（移动工具要连底色一起搬）
	dragBox   core.Rect
	magBox    core.Rect
	cursorBox core.Rect
	hudBox    core.Rect
}

// TraceEnter / TraceLog 由 Windows 后端注入（--trace 时打开），未注入时为零开销。
var (
	TraceEnter func(string) func()
	TraceLog   func(string, ...any)
)

func enterPhase(name string) func() {
	if TraceEnter == nil {
		return func() {}
	}
	return TraceEnter(name)
}

func logPhase(format string, args ...any) {
	if TraceLog != nil {
		TraceLog(format, args...)
	}
}

func New(screen *core.Image, originX, originY int, dpi float64) *App {
	a := &App{
		Screen:          screen,
		OriginX:         originX,
		OriginY:         originY,
		DPI:             dpi,
		Mode:            ModeSelect,
		Tool:            core.ToolPen,
		lastBrush:       core.ToolPen,
		Color:           core.Palette[0],
		Width:           defaultWidth(),
		Opacity:         defaultOpacity(),
		BaseFillOpacity: defaultBaseOpacity(),
		ToneScale:       defaultToneScale(),
		ToneDiameter:    defaultToneDiameter(),
		LiqHardness:     0, // picSSS 的液化硬度固定 0
		LiqStrength:     defaultLiqStrength(),
		LiquifyDiameter: defaultLiquifyDiameter(),
		LiquifyMode:     defaultLiquifyMode(),
		ToneDensity:     defaultToneDensity(),
		ToneAngle:       defaultToneAngle(),
		BucketTolerance: defaultBucketTolerance(),
		MosaicBlock:     defaultMosaicBlock(),
		TonePattern:     defaultTonePattern(),
		BrushTip:        defaultBrushTip(),
		MixWidth:        defaultMixWidth(),
		Pressure:        true,
		PS:              core.DefaultPressureSettings(),
		NumberN:         1,
		Toolbar:         ui.Toolbar{Theme: ui.PicSSSTheme()},
		ShowToolbar:     false,
		PenSource:       "Ink",
	}
	for i := range a.ToneProfiles {
		if i < len(core.TonePresets) {
			a.ToneProfiles[i] = core.TonePresets[i]
		}
	}
	mp := defaultMixParams()
	a.MixBlend = mp.Blend
	a.MixDilution = mp.Dilution
	a.MixPersist = mp.Persistence
	// 旧设置只记录当前图样的一份参数；启动时把它覆盖到对应图样，其余图样保持默认。
	if idx := a.TonePattern - 1; idx >= 0 && idx < len(a.ToneProfiles) {
		a.ToneProfiles[idx].Density = a.ToneDensity
		a.ToneProfiles[idx].Angle = a.ToneAngle
		a.ToneProfiles[idx].Scale = a.ToneScale
	}
	return a
}

func (a *App) Scale() float64 {
	if a.DPI <= 0 {
		return 1
	}
	return a.DPI / 96
}

func nowMillis() int64 { return time.Now().UnixNano() / int64(time.Millisecond) }

// View 生成工具条绘制所需的只读状态。
func (a *App) View() ui.ViewState {
	brush := ""
	if a.Tool.IsBrush() {
		brush = core.Preset(a.Tool.BrushKind()).Name
	}
	return ui.ViewState{
		Tool:            a.Tool,
		Color:           a.Color,
		Width:           a.Width,
		Opacity:         a.Opacity,
		BaseFillActive:  a.Tool == core.ToolBase,
		BaseFillOpacity: a.BaseFillOpacity,
		BrushTip:        a.BrushTip,
		ScreenW:         float64(a.Screen.W),
		ScreenH:         float64(a.Screen.H),
		LiqStrength:     a.LiqStrength,
		LiqHardness:     a.LiqHardness,
		ToneScale:       a.ToneScale,
		ToneDiameter:    a.ToneDiameter,
		LiquifyDiameter: a.LiquifyDiameter,
		LiquifyMode:     a.LiquifyMode,
		ToneDensity:     a.ToneDensity,
		ToneAngle:       a.ToneAngle,
		BucketTolerance: a.BucketTolerance,
		MosaicBlock:     a.MosaicBlock,
		TonePattern:     a.TonePattern,
		MixWidth:        a.MixWidth,
		MixBlend:        a.MixBlend,
		MixDilution:     a.MixDilution,
		MixPersist:      a.MixPersist,
		Pressure:        a.Pressure,
		CanUndo:         len(a.Items) > 0,
		CanRedo:         len(a.Redo) > 0,
		IsPen:           a.PenActive,
		LastPressure:    a.LastPressure,
		PenSource:       a.PenSource,
		BrushName:       brush,
		DPI:             a.Scale(),
	}
}

// UpdateToolbar 依据选区重新定位工具条：优先选区下方，其次上方，最后选区内部。
func (a *App) UpdateToolbar() {
	old := a.progRect()
	if a.Mode != ModeEdit || a.Sel.Empty() {
		a.ShowToolbar = false
		a.tbDirty = false
		a.Program = nil
		a.Invalidate(old)
		return
	}
	a.Toolbar.Layout(0, 0, a.View())
	w := a.Toolbar.Bounds.W
	h := a.Toolbar.Bounds.H
	s := a.Scale()
	gap := int(12 * s)
	edge := a.Toolbar.ShadowPad(s)

	x := a.Sel.X + (a.Sel.W-w)/2
	x = clampInt(x, edge, a.Screen.W-w-edge)
	y := a.Sel.Bottom() + gap
	// 选区一旦伸到屏幕下半段，优先放到选区上方。部分 DPI/多屏环境里
	// Screen.H 和实际可见窗口高度不一致，单靠“y+h 超界”会把工具条算到屏幕外。
	if a.Sel.Bottom() > a.Screen.H/2 || y+h > a.Screen.H-edge {
		y = a.Sel.Y - h - gap
	}
	if y < edge {
		y = a.Sel.Bottom() - h - gap
	}
	if y < edge {
		y = a.Sel.Bottom() - h
	}
	// 手把拖过之后固定用用户放的位置，只做屏幕内钳制，不再跟着选区跑。
	if a.tbManual {
		x = clampInt(a.tbX, edge, a.Screen.W-w-edge)
		y = clampInt(a.tbY, edge, a.Screen.H-h-edge)
	}
	y = clampInt(y, edge, a.Screen.H-h-edge)
	a.tbX, a.tbY = x, y
	a.Toolbar.Layout(x, y, a.View())
	a.ShowToolbar = true
	a.tbDirty = true
	a.ppDirty = true
	a.Invalidate(old)
	a.Invalidate(a.progRect())
}

// beginToolbarDrag 记录指针相对面板左上角的抓取偏移，按在手把上开始拖。
func (a *App) beginToolbarDrag(p core.Pt) {
	b := a.Toolbar.Bounds
	if b.Empty() {
		return
	}
	a.tbGrab = core.Pt{X: p.X - float64(b.X), Y: p.Y - float64(b.Y)}
	a.tbDrag = true
}

// moveToolbar 把手把拖到当前指针位置；整条面板（含展开的滑块面板）一起移动。
func (a *App) moveToolbar(p core.Pt) {
	b := a.Toolbar.Bounds
	if b.Empty() {
		return
	}
	x := int(p.X - a.tbGrab.X)
	y := int(p.Y - a.tbGrab.Y)
	edge := a.Toolbar.ShadowPad(a.Scale())
	x = clampInt(x, edge, a.Screen.W-b.W-edge)
	y = clampInt(y, edge, a.Screen.H-b.H-edge)
	if x == b.X && y == b.Y {
		return
	}
	old := a.progRect()
	a.tbManual = true
	a.tbX, a.tbY = x, y
	a.Toolbar.Layout(x, y, a.View())
	// 只是整块面板平移，面板内部的像素完全不变：复用已烤好的 Program，
	// 只更新它在屏幕上的原点，拖手把时不用每帧重画投影和整条工具条。
	box := a.programBox()
	a.progX, a.progY = box.X, box.Y
	if a.Program == nil {
		a.tbDirty = true
	}
	a.ppDirty = true
	a.Invalidate(old)
	a.Invalidate(box)
}

// ---------- 指针输入 ----------

func (a *App) PointerDown(p core.Pt, pressure float64, isPen bool) {
	done := enterPhase("PointerDown")
	defer done()
	a.PenActive = isPen
	if isPen {
		a.LastPressure = pressure
	}
	a.Cursor = p
	a.SetMessage("")
	a.invalidateCursor()

	if a.Mode == ModeSelect || !a.HasSel {
		a.Mode = ModeSelect
		a.DragFrom = p
		a.DragTo = p
		a.Dragging = true
		return
	}

	// 弹出的滑块面板优先于画布：点面板内拖滑块，点面板外收起并继续正常操作
	if a.ShowToolbar && a.Toolbar.Popup != ui.PopupNone {
		if a.Toolbar.PopupContains(int(p.X), int(p.Y)) {
			a.popupRow = a.Toolbar.PopupRowAt(int(p.Y))
			a.popupDrag = a.Toolbar.Popup
			a.applyPopupValue()
			return
		}
		// 工具条上方再留 8px 容差：笔尖点工具按钮时经常偏出一两像素，
		// 不该因此把已经展开的面板收掉（picSSS 里切换工具不会关面板）。
		slack := int(8 * a.Scale())
		near := core.Rect{
			X: a.Toolbar.Bounds.X - slack, Y: a.Toolbar.Bounds.Y - slack,
			W: a.Toolbar.Bounds.W + slack*2, H: a.Toolbar.Bounds.H + slack*2,
		}
		if !near.Contains(int(p.X), int(p.Y)) {
			a.Toolbar.Popup = ui.PopupNone
			a.popupDrag = 0
			a.toolbarChanged()
		}
	}

	if a.ShowToolbar && a.Toolbar.Inside(int(p.X), int(p.Y)) {
		h := a.Toolbar.At(int(p.X), int(p.Y))
		if h.Kind == ui.HitHandle {
			a.beginToolbarDrag(p)
			return
		}
		a.clickToolbar(h, p)
		return
	}

	// 标注状态下点到选区外：不重新开选区，只收面板。
	// 否则笔尖/鼠标在工具条附近偏出一格，就会"面板没了，还又拉了一次选框"。
	if !a.Sel.Contains(int(p.X), int(p.Y)) {
		if a.Mode == ModeEdit {
			if a.Toolbar.Popup != ui.PopupNone {
				a.Toolbar.Popup = ui.PopupNone
				a.popupDrag = 0
				a.toolbarChanged()
			}
			return
		}
		a.Mode = ModeSelect
		a.HasSel = false
		a.magBox = core.Rect{}
		a.cursorBox = core.Rect{}
		a.DragFrom = p
		a.DragTo = p
		a.Dragging = true
		return
	}

	// 同一次接触的重复 down 不能再 beginAnnotation：上一次的 stroke 还在，
	// 再进来会重置 mask、在同一位置重新起一笔，首帧就会多叠一层。
	if a.stroke != nil {
		return
	}
	a.beginAnnotation(p, pressure, isPen)
}

func (a *App) PointerMove(p core.Pt, pressure float64, isPen bool) {
	done := enterPhase("PointerMove")
	defer done()
	// 放大镜和笔头预览会移动，先把它们上次占的地方标记为脏
	a.Invalidate(a.magBox)
	a.Invalidate(a.cursorBox)
	a.magBox = core.Rect{}
	a.cursorBox = core.Rect{}

	if isPen {
		a.PenActive = true
		a.LastPressure = pressure
	}
	a.Cursor = p

	// 手把拖动优先于画笔：工具条跟着指针走，松手前不落笔。
	if a.tbDrag {
		a.moveToolbar(p)
		return
	}

	// 工具条内联数值的水平拖动：每 4 逻辑像素走一步（picSSS 的 _ScrubbableNumber）
	if a.scrubKey != 0 {
		dx := p.X - a.scrubLastX
		a.scrubLastX = p.X
		a.scrubRemainder += dx
		q := 4 * a.Scale()
		if q <= 0 {
			q = 4
		}
		if n := int(a.scrubRemainder / q); n != 0 {
			a.scrubRemainder -= float64(n) * q
			a.scrubValue = scrubClamp(a.scrubKey, a.scrubValue+float64(n)*scrubStep(a.scrubKey))
			a.applyScrub(a.scrubKey, a.scrubValue)
		}
		return
	}

	if a.Dragging {
		old := normalizeRect(a.DragFrom, a.DragTo)
		a.DragTo = p
		nb := normalizeRect(a.DragFrom, a.DragTo)
		a.invalidateSelectionDrag(old, nb)
		return
	}
	if a.popupDrag != 0 {
		a.applyPopupValue()
		return
	}
	if a.widthDrag {
		a.Width = a.widthFromX(float64(a.Toolbar.WidthRow().X), float64(a.Toolbar.WidthRow().W))
		a.toolbarChanged()
		return
	}
	if a.opacityDrag {
		a.Opacity = a.opacityFromX(float64(a.Toolbar.OpacityRow().X), float64(a.Toolbar.OpacityRow().W))
		a.toolbarChanged()
		return
	}
	if a.curItem != nil && a.curItem.Tool == core.ToolLiquify {
		a.updateLiquify(p)
		return
	}
	if a.curItem != nil && a.curItem.Tool == core.ToolTone {
		a.updateTone(p, pressure)
		return
	}
	if a.curItem != nil && a.curItem.Tool == core.ToolEraser {
		a.updateEraser(p, pressure)
		return
	}
	if a.ShowToolbar {
		x, y := int(p.X), int(p.Y)
		nh := ui.Hit{Kind: ui.HitNone}
		if a.Toolbar.Inside(x, y) {
			nh = a.Toolbar.At(x, y)
		}
		if nh.Kind != a.Hover.Kind || nh.Tool != a.Hover.Tool || nh.Color != a.Hover.Color {
			a.Hover = nh
			a.tbDirty = true
			a.ppDirty = true
			a.Invalidate(a.progRect())
		}
	}
	if a.stroke != nil {
		loc := a.toLocal(p)
		d := enterPhase("stroke.Move")
		rects := a.stroke.MoveRects(loc, pressure, nowMillis())
		for _, dirty := range rects {
			if !dirty.Empty() {
				a.InvalidateRaw(dirty.Add(a.Sel.X, a.Sel.Y, 0, 0))
			}
		}
		d()
		if a.stroke.LastSteps > 120 {
			logPhase("steps=%d dirtyRects=%v", a.stroke.LastSteps, a.dirtyRects)
		}
		// 湿笔（普通画笔 / 混合画笔）的节点由 Stroke 自己记（稳定器输出），
		// 收笔时一次性填进 Item：手绘和撤销重绘必须用同一串节点，颜料才落得一样。
		if a.stroke.Mix == nil {
			a.appendStrokePointP(loc, a.stroke.LastDiameter(), pressure)
		}
		return
	}
	if a.curItem != nil && a.curItem.Tool.NeedsDrag() {
		a.updateDragItem(p)
	}
}

func (a *App) PointerUp(p core.Pt, pressure float64, isPen bool) {
	done := enterPhase("PointerUp")
	defer done()
	a.Cursor = p
	a.invalidateCursor()
	if a.tbDrag {
		a.tbDrag = false
		return
	}
	if a.scrubKey != 0 {
		a.scrubKey = 0
		a.saveSettings()
		return
	}
	if a.popupDrag != 0 {
		a.popupDrag = 0
		a.saveWidth()
		a.saveOpacity()
		return
	}
	if a.opacityDrag {
		a.opacityDrag = false
		a.saveOpacity()
		return
	}
	if a.widthDrag {
		a.widthDrag = false
		a.saveWidth()
		return
	}
	if a.Dragging {
		a.Dragging = false
		r := normalizeRect(a.DragFrom, a.DragTo)
		if r.W >= 4 && r.H >= 4 {
			a.Sel = r
			a.HasSel = true
			a.Mode = ModeEdit
			a.magBox = core.Rect{}
			a.resetLayer()
			a.UpdateToolbar()
			// 拖选过程只补边缘，落定后再整体刷一次，清掉任何残留条带。
			a.Invalidate(a.Sel)
		}
		return
	}
	if a.stroke != nil {
		// 笔迹是增量写进标注层的，收笔只需补最后一段，不必重放全部历史
		if dirty := a.stroke.End(core.PtPtr(a.toLocal(p)), pressure, nowMillis()); !dirty.Empty() {
			a.Invalidate(dirty.Add(a.Sel.X, a.Sel.Y, 0, 0))
		}
		if a.curItem != nil && a.stroke != nil && a.stroke.Mix != nil {
			a.fillMixItem(a.stroke)
		}
		if a.curItem != nil && len(a.curItem.Points) > 0 {
			a.Items = append(a.Items, *a.curItem)
			a.Redo = nil
		}
		a.stroke = nil
		a.curItem = nil
		a.preDrag = nil
		a.cursorBox = core.Rect{}
		return
	}
	if a.curItem != nil {
		if a.curItem.Tool == core.ToolTone {
			// 收笔：把稳定器里最后一段补上再落 Item。
			// 单击也要提交，否则那一颗网点留在图层上、却撤销不掉。
			a.updateTone(p, pressure)
			a.toneStab = nil
			a.toneSeq++
			a.curItem.Seq = a.toneSeq
			a.Items = append(a.Items, *a.curItem)
			a.Redo = nil
			a.curItem = nil
			a.dragBox = core.Rect{}
			return
		}
		if a.curItem.Tool == core.ToolLiquify {
			if len(a.curItem.Points) >= 2 {
				// 先把"这支液化把已有网点推到哪儿"记下来，再落 Item：
				// 网点不参与像素采样，靠这份几何映射被无损液化。
				var toneWarp []core.ToneWarpEntry
				var toneTiles *toneTileMask
				if !a.liqDirty.Empty() {
					toneWarp, toneTiles = a.captureToneWarp()
					a.curItem.ToneWarp = toneWarp
				}
				// 提笔提交：拖动期是廉价的双线性预览，这里用最终位移场把整段
				// 液化区域从开始时的快照重画一遍（Catmull-Rom），成品只留这一份。
				if a.liquifySnap != nil && a.liquifyField != nil && !a.liqDirty.Empty() {
					if box := a.liquifyField.WarpRect(a.liquifySnap, a.Layer, a.liqDirty); !box.Empty() {
						a.Invalidate(box.Add(a.Sel.X, a.Sel.Y, 0, 0))
					}
				}
				a.Items = append(a.Items, *a.curItem)
				a.Redo = nil
				// 网点在拖动期已经按几何清晰重画到最终位置，这里只补
				// captureToneWarp 标出的瓦片，不再把预览还原成快照。
				if a.Tone != nil && a.Tone.Valid() && toneTiles != nil {
					if box := a.renderToneTiles(toneTiles); !box.Empty() {
						a.toneBox = a.toneUnionBox()
						a.Invalidate(box.Add(a.Sel.X, a.Sel.Y, 0, 0))
					}
				}
			}
			a.curItem = nil
			a.dragBox = core.Rect{}
			a.liqDirty = core.Rect{}
			a.liquifySnap = nil
			a.liquifyField = nil
			a.liqTonePreview = nil
			return
		}
		if a.curItem.Tool == core.ToolSelect {
			dx := a.curItem.End.X - a.curItem.Start.X
			dy := a.curItem.End.Y - a.curItem.Start.Y
			if absF(dx) > 1 || absF(dy) > 1 {
				for i := range a.Items {
					a.Items[i].Translate(dx, dy)
				}
			}
			// 标注层与网点层已在拖动中整体平移，无需重建
			a.curItem = nil
			a.preDrag = nil
			a.preTone = nil
			a.preBase = nil
			a.dragBox = core.Rect{}
			return
		}
		if a.curItem.Tool.NeedsDrag() {
			a.updateDragItem(p)
		}
		if a.validCurItem() {
			a.Items = append(a.Items, *a.curItem)
			canvasInvalidate := core.ItemBounds(a.curItem, a.TextR).Add(a.Sel.X, a.Sel.Y, 0, 0)
			a.Invalidate(canvasInvalidate)
			a.Redo = nil
		} else if a.curItem.Tool == core.ToolBase && a.preBase != nil && !a.dragBox.Empty() && a.BasePatch != nil {
			// 方块拖得太小：把试画的底色块擦回原样。
			a.BasePatch.CopyRectFrom(a.preBase, a.dragBox)
			a.Invalidate(a.dragBox.Add(a.Sel.X, a.Sel.Y, 0, 0))
		} else if a.preDrag != nil && !a.dragBox.Empty() {
			// 拖得太小，把试画的痕迹擦掉
			a.Layer.CopyRectFrom(a.preDrag, a.dragBox)
			if a.preTone != nil && a.Tone != nil {
				a.Tone.CopyRectFrom(a.preTone, a.dragBox)
			}
			a.Invalidate(a.dragBox.Add(a.Sel.X, a.Sel.Y, 0, 0))
		}
		a.curItem = nil
		a.preDrag = nil
		a.preTone = nil
		a.preBase = nil
		a.dragBox = core.Rect{}
	}
}

// toolbarChanged 在参数变化时重建工具条缓存，并把展开的滑块面板一起刷新。
func (a *App) toolbarChanged() {
	a.tbDirty = true
	a.ppDirty = true
	a.Invalidate(a.progRect())
	if !a.popupBox.Empty() {
		a.Invalidate(a.popupBox)
	}
	a.UpdateToolbar()
	a.popupBox = a.Toolbar.PopupRect()
	if !a.popupBox.Empty() {
		a.Invalidate(a.popupBox)
	}
}

func (a *App) toLocal(p core.Pt) core.Pt {
	return core.Pt{X: p.X - float64(a.Sel.X), Y: p.Y - float64(a.Sel.Y)}
}

func (a *App) resetLayer() {
	a.Sel = a.Sel.Intersect(core.Rect{0, 0, a.Screen.W, a.Screen.H})
	a.Layer = core.NewImage(a.Sel.W, a.Sel.H)
	a.Tone = core.NewImage(a.Sel.W, a.Sel.H)
	a.BasePatch = core.NewImage(a.Sel.W, a.Sel.H)
	a.mask = core.NewMask(a.Sel.W, a.Sel.H)
	a.Src = a.Screen.SubImage(a.Sel)
	a.Items = nil
	a.Redo = nil
	a.NumberN = 1
	a.layerEmpty = true
}

func (a *App) rebuild() {
	if a.Layer == nil || a.Layer.W != a.Sel.W || a.Layer.H != a.Sel.H {
		a.Layer = core.NewImage(a.Sel.W, a.Sel.H)
	}
	if a.Tone == nil || a.Tone.W != a.Sel.W || a.Tone.H != a.Sel.H {
		a.Tone = core.NewImage(a.Sel.W, a.Sel.H)
	}
	if a.BasePatch == nil || a.BasePatch.W != a.Sel.W || a.BasePatch.H != a.Sel.H {
		a.BasePatch = core.NewImage(a.Sel.W, a.Sel.H)
	}
	a.Layer.Clear()
	a.Tone.Clear()
	a.BasePatch.Clear()
	a.layerEmpty = len(a.Items) == 0
	if a.Src == nil || a.Src.W != a.Sel.W || a.Src.H != a.Sel.H {
		a.Src = a.Screen.SubImage(a.Sel)
	}
	a.replayItems(core.Rect{})
	a.dragBox = core.Rect{}
	a.InvalidateAll()
}

// replayItems 按原顺序把 Items 画回图层：其余图元进标注层，
// 网点单独进网点层（并在最后整层重算，这样液化记录的几何映射能一次生效）。
func (a *App) replayItems(clip core.Rect) {
	for i := range a.Items {
		it := &a.Items[i]
		if it.Tool == core.ToolTone {
			continue
		}
		if !clip.Empty() && core.ItemBounds(it, a.TextR).Intersect(clip).Empty() {
			continue
		}
		if it.Tool == core.ToolBase {
			// 局部重放（改网屏参数等）只负责标注层，底色层本来就没错，不能
			// 在已有 BasePatch 上再叠一遍——半透明白块叠两次会变浓。
			if !clip.Empty() {
				continue
			}
			// 方形底色单独进 BasePatch，不能混进标注层：它要压在笔触下面、
			// 且不参与液化。液化只克隆 Layer，BasePatch 自然推不动。
			it.Opacity = a.BaseFillOpacity
			if a.BasePatch != nil {
				core.RenderItem(it, a.BasePatch, a.Src, a.TextR)
			}
			continue
		}
		core.RenderItem(it, a.Layer, a.Src, a.TextR)
	}
	if clip.Empty() {
		a.renderToneLayer()
		return
	}
	// 只重画重放区域附近的网点，不要整层重建
	a.renderToneBox(clip.Expand(int(a.maxToneRadius()) + 4))
}

// toneWarpMap 汇总所有液化记录：网点编号 → 映射后的几何（后画的液化自动覆盖先画的）。
func (a *App) toneWarpMap() map[uint64][]core.Pt {
	var m map[uint64][]core.Pt
	for i := range a.Items {
		it := &a.Items[i]
		if it.Tool != core.ToolLiquify || len(it.ToneWarp) == 0 {
			continue
		}
		if m == nil {
			m = make(map[uint64][]core.Pt)
		}
		for _, w := range it.ToneWarp {
			m[w.Seq] = w.Points
		}
	}
	return m
}

// renderToneLayer 整层重算网点（撤销/重建/改网屏参数时用）。
// 网点永远按几何重画，所以无损；整层按 256px 瓦片并行，4K 下不再一条一条笔迹等。
func (a *App) renderToneLayer() core.Rect {
	if a.Tone == nil || !a.Tone.Valid() {
		return core.Rect{}
	}
	warp := a.toneWarpMap()
	draw := a.toneDrawList(warp)
	a.Tone.Clear()
	a.toneParallel(toneAllTiles(a.Tone.W, a.Tone.H), draw, false)
	var box core.Rect
	for _, d := range draw {
		box = unionBox(box, d.box)
	}
	return box
}

// renderToneBox 只重算 area 这一块网点：先清掉这块，再把所有网点按当前几何
// 裁剪到这块重画。液化提笔后网点只动了一小块，整层重建等于白白重画全图——
// 这就是"液化网点部分很卡"的根。
func (a *App) renderToneBox(area core.Rect) core.Rect {
	return a.renderToneArea(area, a.toneDrawList(a.toneWarpMap()))
}

// toneDraw 是一条网点 Item 在"当前映射几何"下的绘制数据：点、包围盒都算好一次，
// 分瓦片重画时不再重复算 Bounds / 查映射（一屏几千个点，重复算就是几千倍）。
type toneDraw struct {
	it  *core.Item
	pts []core.Pt
	box core.Rect
}

func (a *App) toneDrawList(warp map[uint64][]core.Pt) []toneDraw {
	var list []toneDraw
	for i := range a.Items {
		it := &a.Items[i]
		if it.Tool != core.ToolTone || len(it.Points) == 0 {
			continue
		}
		pts := it.Points
		if mapped, ok := warp[it.Seq]; ok && len(mapped) == len(it.Points) {
			pts = mapped
		}
		copyIt := *it
		copyIt.Points = pts
		it.Box = core.ToneBounds(&copyIt)
		list = append(list, toneDraw{it: it, pts: pts, box: it.Box})
	}
	return list
}

// toneDrawTile 在一个瓦片里重放所有相交的网点。瓦片之间像素不重叠，
// 所以多个瓦片可以并行画（picSSS 的液化也是丢到 worker 线程上做）。
func (a *App) toneDrawTile(tile core.Rect, draw []toneDraw) {
	for _, d := range draw {
		if d.box.Intersect(tile).Empty() {
			continue
		}
		core.ToneApplyClip(a.Tone, d.pts, d.it.Widths, core.ItemToneProfile(d.it), d.it.Color, tile)
	}
}

// toneParallel 按瓦片并行重画网点：每个瓦片先清空（clear=true）再重放。
func (a *App) toneParallel(tiles []core.Rect, draw []toneDraw, clear bool) {
	if a.Tone == nil || len(tiles) == 0 {
		return
	}
	workers := runtime.GOMAXPROCS(0)
	if workers > 8 {
		workers = 8
	}
	if workers > len(tiles) {
		workers = len(tiles)
	}
	if workers <= 1 {
		for _, t := range tiles {
			if clear {
				a.Tone.ClearRect(t)
			}
			a.toneDrawTile(t, draw)
		}
		return
	}
	jobs := make(chan core.Rect)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for t := range jobs {
				if clear {
					a.Tone.ClearRect(t)
				}
				a.toneDrawTile(t, draw)
			}
		}()
	}
	for _, t := range tiles {
		jobs <- t
	}
	close(jobs)
	wg.Wait()
}

// toneAllTiles 返回整层按 256px 切出来的瓦片（整层重建用）。
func toneAllTiles(w, h int) []core.Rect {
	const size = 256
	cols := (w + size - 1) / size
	rows := (h + size - 1) / size
	tiles := make([]core.Rect, 0, cols*rows)
	for ty := 0; ty < rows; ty++ {
		for tx := 0; tx < cols; tx++ {
			r := core.Rect{X: tx * size, Y: ty * size, W: size, H: size}.Intersect(core.Rect{X: 0, Y: 0, W: w, H: h})
			if !r.Empty() {
				tiles = append(tiles, r)
			}
		}
	}
	return tiles
}

// renderToneArea 是 renderToneBox 的本体，draw 由调用方算好，避免多块重画时反复扫 Items。
func (a *App) renderToneArea(area core.Rect, draw []toneDraw) core.Rect {
	if a.Tone == nil || !a.Tone.Valid() || area.Empty() {
		return core.Rect{}
	}
	area = area.Intersect(a.Tone.Bounds())
	if area.Empty() {
		return core.Rect{}
	}
	a.Tone.ClearRect(area)
	for _, d := range draw {
		if d.box.Intersect(area).Empty() {
			continue
		}
		core.ToneApplyClip(a.Tone, d.pts, d.it.Widths, core.ItemToneProfile(d.it), d.it.Color, area)
	}
	return area
}

// toneTileSize 是网点局部重画的瓦片尺寸。液化一次拖动只碰一条窄带，
// 按瓦片重画能跳过包围盒里大片没动过的网点。
const toneTileSize = 128

type toneTileMask struct {
	w, h       int
	cols, rows int
	bits       []bool
}

func newToneTileMask(w, h int) *toneTileMask {
	cols := (w + toneTileSize - 1) / toneTileSize
	rows := (h + toneTileSize - 1) / toneTileSize
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}
	return &toneTileMask{w: w, h: h, cols: cols, rows: rows, bits: make([]bool, cols*rows)}
}

// mark 把以 (cx,cy) 为心、半径 r 的方块覆盖到的瓦片都打上标记。
// 网点点被推到新位置后，旧位置和新位置两侧都要重画（清掉旧墨、补上新墨）。
func (m *toneTileMask) mark(cx, cy, r float64) {
	if m == nil {
		return
	}
	x0 := int(math.Floor((cx - r) / toneTileSize))
	x1 := int(math.Floor((cx + r) / toneTileSize))
	y0 := int(math.Floor((cy - r) / toneTileSize))
	y1 := int(math.Floor((cy + r) / toneTileSize))
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 >= m.cols {
		x1 = m.cols - 1
	}
	if y1 >= m.rows {
		y1 = m.rows - 1
	}
	for ty := y0; ty <= y1; ty++ {
		for tx := x0; tx <= x1; tx++ {
			m.bits[ty*m.cols+tx] = true
		}
	}
}

// markSegment 把一条线段胶囊（半径 r）碰到的所有瓦片都打上标记。
// 只标端点是不够的：稳定器节点可能隔得很远，段中间的网点被推走时，
// 端点附近的瓦片没被标到，提笔后那些瓦片还留着拖动期的双线性糊边——看起来就是"网点破损"。
// 这里按瓦片做精确的"线段到矩形距离"判断，斜穿瓦片角的情况也不会漏。
func (m *toneTileMask) markSegment(a, b core.Pt, r float64) {
	if m == nil {
		return
	}
	x0 := int(math.Floor((math.Min(a.X, b.X) - r) / toneTileSize))
	x1 := int(math.Floor((math.Max(a.X, b.X) + r) / toneTileSize))
	y0 := int(math.Floor((math.Min(a.Y, b.Y) - r) / toneTileSize))
	y1 := int(math.Floor((math.Max(a.Y, b.Y) + r) / toneTileSize))
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 >= m.cols {
		x1 = m.cols - 1
	}
	if y1 >= m.rows {
		y1 = m.rows - 1
	}
	for ty := y0; ty <= y1; ty++ {
		for tx := x0; tx <= x1; tx++ {
			tr := core.Rect{X: tx * toneTileSize, Y: ty * toneTileSize, W: toneTileSize, H: toneTileSize}
			if segmentRectDistance(a, b, tr) <= r {
				m.bits[ty*m.cols+tx] = true
			}
		}
	}
}

// segmentRectDistance 返回线段 ab 到矩形 r 的最短距离（相交为 0）。
func segmentRectDistance(a, b core.Pt, r core.Rect) float64 {
	x0, y0 := float64(r.X), float64(r.Y)
	x1, y1 := float64(r.X+r.W), float64(r.Y+r.H)
	if segmentHitsRect(a, b, x0, y0, x1, y1) {
		return 0
	}
	best := math.Inf(1)
	for _, c := range []core.Pt{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}} {
		if d := pointSegmentDistance(c, a, b); d < best {
			best = d
		}
	}
	if d := pointRectDistance(a, x0, y0, x1, y1); d < best {
		best = d
	}
	if d := pointRectDistance(b, x0, y0, x1, y1); d < best {
		best = d
	}
	return best
}

func segmentHitsRect(a, b core.Pt, x0, y0, x1, y1 float64) bool {
	dx, dy := b.X-a.X, b.Y-a.Y
	t0, t1 := 0.0, 1.0
	clip := func(p, q float64) bool {
		if p == 0 {
			return q >= 0
		}
		t := q / p
		if p < 0 {
			if t > t1 {
				return false
			}
			if t > t0 {
				t0 = t
			}
		} else {
			if t < t0 {
				return false
			}
			if t < t1 {
				t1 = t
			}
		}
		return true
	}
	return clip(-dx, a.X-x0) && clip(dx, x1-a.X) && clip(-dy, a.Y-y0) && clip(dy, y1-a.Y)
}

func pointSegmentDistance(p, a, b core.Pt) float64 {
	dx, dy := b.X-a.X, b.Y-a.Y
	l := dx*dx + dy*dy
	if l <= 1e-12 {
		return p.Dist(a)
	}
	t := ((p.X-a.X)*dx + (p.Y-a.Y)*dy) / l
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	return p.Dist(core.Pt{X: a.X + dx*t, Y: a.Y + dy*t})
}

func pointRectDistance(p core.Pt, x0, y0, x1, y1 float64) float64 {
	dx := 0.0
	if p.X < x0 {
		dx = x0 - p.X
	} else if p.X > x1 {
		dx = p.X - x1
	}
	dy := 0.0
	if p.Y < y0 {
		dy = y0 - p.Y
	} else if p.Y > y1 {
		dy = p.Y - y1
	}
	return math.Hypot(dx, dy)
}

func (m *toneTileMask) empty() bool {
	if m == nil {
		return true
	}
	for _, on := range m.bits {
		if on {
			return false
		}
	}
	return true
}

func (m *toneTileMask) rectAt(i int) core.Rect {
	tx := i % m.cols
	ty := i / m.cols
	r := core.Rect{X: tx * toneTileSize, Y: ty * toneTileSize, W: toneTileSize, H: toneTileSize}
	return r.Intersect(core.Rect{X: 0, Y: 0, W: m.w, H: m.h})
}

// renderToneTiles 只重画被标记的瓦片：液化提笔时这是"网点部分"的主要开销路径。
// 瓦片丢给多个 worker 并行画（像素互不重叠），4K 下网点多的场景能快几倍。
func (a *App) renderToneTiles(m *toneTileMask) core.Rect {
	return a.renderToneTilesWithWarp(m, a.toneWarpMap())
}

// renderToneTilesWithWarp 用调用方给的几何映射重画瓦片。
// 拖动期的液化 Item 还没落进 Items，toneWarpMap 看不到它当前这一步的映射，
// 所以预览必须把"已提交映射 + 本步预览映射"一起传进来。
func (a *App) renderToneTilesWithWarp(m *toneTileMask, warp map[uint64][]core.Pt) core.Rect {
	if m == nil || m.empty() {
		return core.Rect{}
	}
	draw := a.toneDrawList(warp)
	var tiles []core.Rect
	for i, on := range m.bits {
		if on {
			tiles = append(tiles, m.rectAt(i))
		}
	}
	a.toneParallel(tiles, draw, true)
	var box core.Rect
	for _, t := range tiles {
		box = unionBox(box, t)
	}
	return box
}

// maxToneRadius 返回所有网点里最大的点半径，用来给"只重画一块"的裁剪区留边。
func (a *App) maxToneRadius() float64 {
	rad := 0.0
	for i := range a.Items {
		it := &a.Items[i]
		if it.Tool != core.ToolTone {
			continue
		}
		if it.Width/2 > rad {
			rad = it.Width / 2
		}
		for _, w := range it.Widths {
			if w/2 > rad {
				rad = w / 2
			}
		}
	}
	return rad
}

// toneUnionBox 返回当前所有网点 Item 的包围盒并集。
func (a *App) toneUnionBox() core.Rect {
	var box core.Rect
	for i := range a.Items {
		if a.Items[i].Tool != core.ToolTone {
			continue
		}
		box = unionBox(box, a.Items[i].Box)
	}
	return box
}

// captureToneWarp 把当前液化位移场记到每颗已有网点的几何上。
// 同时返回"真正被推动的那些网点点"的包围盒——液化只重画这一小块，
// 而不是拿整段液化区域去重画网点（那是主要耗时）。
func (a *App) captureToneWarp() ([]core.ToneWarpEntry, *toneTileMask) {
	if a.liquifyField == nil || a.Tone == nil {
		return nil, nil
	}
	warp := a.toneWarpMap()
	var out []core.ToneWarpEntry
	var tiles *toneTileMask
	if a.Tone.Valid() {
		tiles = newToneTileMask(a.Tone.W, a.Tone.H)
	}
	anyMoved := false
	for i := range a.Items {
		it := &a.Items[i]
		if it.Tool != core.ToolTone || len(it.Points) == 0 {
			continue
		}
		base := it.Points
		if mapped, ok := warp[it.Seq]; ok && len(mapped) == len(it.Points) {
			base = mapped
		}
		pts := make([]core.Pt, len(base))
		moved := make([]bool, len(base))
		any := false
		for k := range base {
			pts[k] = a.liquifyField.MapPoint(base[k])
			if pts[k] != base[k] {
				any = true
				moved[k] = true
				anyMoved = true
				r := it.Width / 2
				if k < len(it.Widths) && it.Widths[k] > 0 {
					r = it.Widths[k] / 2
				}
				tiles.mark(base[k].X, base[k].Y, r+2+toneTileSize)
				tiles.mark(pts[k].X, pts[k].Y, r+2+toneTileSize)
			}
		}
		// 段中间也可能被推动：端点任意一个动过，整条段的胶囊都要标上。
		for k := 1; k < len(base); k++ {
			if !moved[k-1] && !moved[k] {
				continue
			}
			r := it.Width / 2
			if k-1 < len(it.Widths) && it.Widths[k-1] > 0 {
				r = it.Widths[k-1] / 2
			}
			if k < len(it.Widths) && it.Widths[k] > 0 && it.Widths[k]/2 > r {
				r = it.Widths[k] / 2
			}
			tiles.markSegment(base[k-1], base[k], r+2+toneTileSize)
			tiles.markSegment(pts[k-1], pts[k], r+2+toneTileSize)
		}
		if !any {
			continue
		}
		out = append(out, core.ToneWarpEntry{Seq: it.Seq, Points: pts})
	}
	if !anyMoved {
		return nil, nil
	}
	return out, tiles
}

// previewToneLiquify 在液化拖动的一步之后，按当前位移场把网点几何直接重画到屏幕。
// 不采样网点像素：每个点从原始几何 MapPoint 到新位置，旧位置和新位置所在的瓦片
// 一起清掉重画。这样拖动期就是最终清晰图样，松手不需要还原或再跳一次。
func (a *App) previewToneLiquify() core.Rect {
	if a.Tone == nil || !a.Tone.Valid() || a.liquifyField == nil || a.Tone.W != a.liquifyField.W || a.Tone.H != a.liquifyField.H {
		return core.Rect{}
	}
	// prior 是本次液化开始前已经生效的几何（可能来自之前的多次液化）。
	// 这一笔的新位移场必须叠在它上面，不能从 Item 的原始 Points 重新映射，
	// 否则每次重新开始液化，网点都会先跳回最早未液化的位置。
	prior := a.toneWarpMap()
	warp := make(map[uint64][]core.Pt)
	for seq, pts := range prior {
		warp[seq] = pts
	}
	if a.liqTonePreview == nil {
		a.liqTonePreview = make(map[uint64][]core.Pt)
	}
	for seq, pts := range a.liqTonePreview {
		warp[seq] = pts
	}
	mask := newToneTileMask(a.Tone.W, a.Tone.H)
	for i := range a.Items {
		it := &a.Items[i]
		if it.Tool != core.ToolTone || len(it.Points) == 0 {
			continue
		}
		base := it.Points
		if mapped, ok := prior[it.Seq]; ok && len(mapped) == len(it.Points) {
			base = mapped
		}
		old, ok := a.liqTonePreview[it.Seq]
		if !ok || len(old) != len(it.Points) {
			old = base
		}
		pts := make([]core.Pt, len(it.Points))
		changed := false
		for k, p := range base {
			q := a.liquifyField.MapPoint(p)
			pts[k] = q
			if q != old[k] {
				changed = true
				r := it.Width / 2
				if k < len(it.Widths) && it.Widths[k] > 0 {
					r = it.Widths[k] / 2
				}
				mask.mark(old[k].X, old[k].Y, r+3+toneTileSize)
				mask.mark(q.X, q.Y, r+3+toneTileSize)
			}
		}
		if !changed {
			continue
		}
		// 段中间也会跟着端点动：整条旧段和新段按胶囊覆盖的瓦片都要清掉重画。
		for k := 1; k < len(pts); k++ {
			r := it.Width / 2
			if k-1 < len(it.Widths) && it.Widths[k-1] > 0 {
				r = it.Widths[k-1] / 2
			}
			if k < len(it.Widths) && it.Widths[k] > 0 && it.Widths[k]/2 > r {
				r = it.Widths[k] / 2
			}
			mask.markSegment(old[k-1], old[k], r+3+toneTileSize)
			mask.markSegment(pts[k-1], pts[k], r+3+toneTileSize)
		}
		warp[it.Seq] = pts
		a.liqTonePreview[it.Seq] = pts
	}
	if mask.empty() {
		return core.Rect{}
	}
	return a.renderToneTilesWithWarp(mask, warp)
}

func (a *App) beginAnnotation(p core.Pt, pressure float64, isPen bool) {
	done := enterPhase("beginAnnotation")
	defer done()
	if a.Tool != core.ToolSelect && a.Tool != core.ToolBase {
		a.layerEmpty = false
	}
	loc := a.toLocal(p)
	switch a.Tool {
	case core.ToolSelect:
		a.curItem = &core.Item{Tool: core.ToolSelect, Start: loc, End: loc}
		a.preDrag = a.Layer.Clone()
		if a.Tone != nil {
			a.preTone = a.Tone.Clone()
		}
		if a.BasePatch != nil {
			a.preBase = a.BasePatch.Clone()
		}
		a.dragBox = core.Rect{}
	case core.ToolNumber:
		item := core.Item{
			Tool:     core.ToolNumber,
			Start:    loc,
			End:      loc,
			Color:    a.Color,
			Width:    a.Width,
			FontSize: a.numberSize(),
			Number:   a.numberNext(),
		}
		a.Items = append(a.Items, item)
		a.Redo = nil
		it := &a.Items[len(a.Items)-1]
		core.RenderItem(it, a.Layer, a.Src, a.TextR)
		a.Invalidate(core.ItemBounds(it, a.TextR).Add(a.Sel.X, a.Sel.Y, 0, 0))
		a.NumberN = a.numberNext()
	case core.ToolText:
		loc2 := loc
		if a.OnText != nil {
			a.OnText("文字", "", func(s string) {
				if s == "" {
					return
				}
				a.Items = append(a.Items, core.Item{
					Tool:     core.ToolText,
					Start:    loc2,
					End:      loc2,
					Color:    a.Color,
					Width:    a.Width,
					Text:     s,
					FontSize: a.textSize(),
				})
				a.Redo = nil
				it := &a.Items[len(a.Items)-1]
				core.RenderItem(it, a.Layer, a.Src, a.TextR)
				a.Invalidate(core.ItemBounds(it, a.TextR).Add(a.Sel.X, a.Sel.Y, 0, 0))
			})
		}
	case core.ToolMix:
		// 混合画笔：自己的笔径、自己的混色参数，Item 里记下来供撤销重绘用。
		item := &core.Item{
			Tool:        core.ToolMix,
			Start:       loc,
			End:         loc,
			Color:       a.Color,
			Width:       a.MixWidth,
			Brush:       core.BrushMixer,
			Seed:        rand.Uint32(),
			Opacity:     a.Opacity,
			MixBlend:    a.MixBlend,
			MixDilution: a.MixDilution,
			MixPersist:  a.MixPersist,
			MixSet:      true,
		}
		a.curItem = item
		if a.mask == nil || a.mask.W != a.Sel.W || a.mask.H != a.Sel.H {
			a.mask = core.NewMask(a.Sel.W, a.Sel.H)
		}
		a.mask.Reset(a.Sel.W, a.Sel.H)
		a.stroke = core.NewStroke(a.mask, a.Layer, 0, 0, core.BrushMixer, a.Color, a.MixWidth, a.pressureSettings(), item.Seed)
		a.stroke.Opacity = a.Opacity
		a.stroke.SetMix(core.MixParams{Blend: a.MixBlend, Dilution: a.MixDilution, Persistence: a.MixPersist})
		d := enterPhase("stroke.Begin")
		if beginDirty := a.stroke.Begin(loc, pressure, nowMillis()); !beginDirty.Empty() {
			a.Invalidate(beginDirty.Add(a.Sel.X, a.Sel.Y, 0, 0))
		}
		d()
		// 节点由 Stroke 自己记（稳定器输出），收笔时一次性填进 Item：
		// 手绘和撤销重绘必须用同一串节点，混色结果才对得上。
	case core.ToolPen, core.ToolPencil, core.ToolAirbrush, core.ToolMarker, core.ToolWatercolor, core.ToolFineliner:
		item := &core.Item{
			Tool:    a.Tool,
			Start:   loc,
			End:     loc,
			Color:   a.Color,
			Width:   a.Width,
			Brush:   a.Tool.BrushKind(),
			Seed:    rand.Uint32(),
			Opacity: a.Opacity,
			// 普通画笔走湿笔链路（和混合画笔同一套落章，只是不混色）。
			Wet: a.Tool == core.ToolPen,
			Tip: a.BrushTip,
		}
		if a.Tool != core.ToolPen {
			item.Tip = 0
		}
		a.curItem = item
		if a.mask == nil || a.mask.W != a.Sel.W || a.mask.H != a.Sel.H {
			a.mask = core.NewMask(a.Sel.W, a.Sel.H)
		}
		a.mask.Reset(a.Sel.W, a.Sel.H)
		a.stroke = core.NewStroke(a.mask, a.Layer, 0, 0, a.Tool.BrushKind(), a.Color, a.Width, a.pressureSettings(), item.Seed)
		a.stroke.Opacity = a.Opacity
		a.stroke.Tip = core.TipShape(item.Tip)
		d := enterPhase("stroke.Begin")
		if beginDirty := a.stroke.Begin(loc, pressure, nowMillis()); !beginDirty.Empty() {
			a.Invalidate(beginDirty.Add(a.Sel.X, a.Sel.Y, 0, 0))
		}
		d()
		logPhase("brush begin steps=%d", a.stroke.LastSteps)
		item.Points = append(item.Points, loc)
		item.Widths = append(item.Widths, a.stroke.LastDiameter())
	case core.ToolEraser:
		a.curItem = &core.Item{
			Tool:   core.ToolEraser,
			Start:  loc,
			End:    loc,
			Width:  a.Width,
			Points: []core.Pt{loc},
		}
		a.Redo = nil
		a.dragBox = core.Rect{}
		a.erasedSegment(loc, loc, a.eraserRadius(pressure))
	case core.ToolBucket:
		a.Items = append(a.Items, core.Item{
			Tool:      core.ToolBucket,
			Start:     loc,
			End:       loc,
			Color:     a.Color,
			Width:     a.Width,
			Opacity:   a.Opacity,
			BucketTol: a.BucketTolerance,
			BucketSet: true,
		})
		a.Redo = nil
		it := &a.Items[len(a.Items)-1]
		core.RenderItem(it, a.Layer, a.Src, a.TextR)
		a.Invalidate(it.Box.Add(a.Sel.X, a.Sel.Y, 0, 0))
		a.curItem = nil
	case core.ToolLiquify:
		a.curItem = &core.Item{
			Tool:        core.ToolLiquify,
			Start:       loc,
			End:         loc,
			Color:       a.Color,
			Width:       a.LiquifyDiameter,
			Opacity:     a.Opacity,
			Points:      []core.Pt{loc},
			LiqHardness: 0,
			LiqStrength: a.LiqStrength,
			LiqSet:      true,
			LiqMode:     a.LiquifyMode,
		}
		// picSSS 的液化以"液化开始时的画面"为源，跨整次拖动累积一张位移场
		a.liquifySnap = a.Layer.Clone()
		a.liquifyField = core.NewLiquifyField(a.Layer.W, a.Layer.H)
		a.toneBox = a.toneUnionBox()
		// 网点拖动期按几何实时重画，不使用像素快照。
		a.liqTonePreview = nil
		// 拖动期的预览会一直覆盖 Layer，提笔才按快照重画一次。
		a.liqDirty = core.Rect{}
	case core.ToolTone:
		// 网点走和画笔同一条链路：稳定器出压力 → 同一个 SizeForPressure 换笔径。
		// 旧实现直接拿 a.Width（画笔直径）落段，工具条的「直径」只作用于第一个点，
		// 拖动起来的每一段都是画笔宽度——这就是"网点尺寸无效"的根。
		a.toneStab = core.NewStabilizer(a.pressureSettings())
		a.toneLastW = a.toneWidth(pressure)
		a.toneLast = loc
		if nodes := a.toneStab.Begin(core.RawSample{P: loc, Pressure: pressure, Time: nowMillis()}); len(nodes) > 0 {
			a.toneLast = nodes[0].P
			a.toneLastW = a.toneWidth(nodes[0].Pressure)
		}
		box := core.ToneApplySegment(a.Tone, a.toneLast, a.toneLast, a.toneLastW/2, a.toneLastW/2, a.toneProfile(), a.Color)
		a.curItem = &core.Item{
			Tool:        core.ToolTone,
			Start:       a.toneLast,
			End:         a.toneLast,
			Color:       a.Color,
			Width:       a.toneLastW,
			Opacity:     a.Opacity,
			Points:      []core.Pt{a.toneLast},
			Widths:      []float64{a.toneLastW},
			ToneScale:   a.ToneScale,
			ToneDensity: a.ToneDensity,
			ToneAngle:   a.ToneAngle,
			TonePattern: a.TonePattern,
			ToneSet:     true,
			Box:         box,
		}
		a.Invalidate(box.Add(a.Sel.X, a.Sel.Y, 0, 0))
		a.dragBox = box
	case core.ToolBase:
		// 方形底色：一笔独立的白色实心矩形，画在 BasePatch 上。
		// 颜色固定白，透明度取工具条右侧那格；不碰画笔颜色。
		a.curItem = &core.Item{
			Tool:    core.ToolBase,
			Start:   loc,
			End:     loc,
			Color:   core.Color{R: 255, G: 255, B: 255, A: 255},
			Width:   0,
			Opacity: a.BaseFillOpacity,
		}
		a.preBase = nil
		if a.BasePatch != nil {
			a.preBase = a.BasePatch.Clone()
		}
		a.dragBox = core.Rect{}
	case core.ToolHighlight, core.ToolMosaic, core.ToolRect, core.ToolEllipse, core.ToolArrow:
		a.curItem = &core.Item{
			Tool:  a.Tool,
			Start: loc,
			End:   loc,
			Color: a.Color,
			Width: a.Width,
			Block: int(a.MosaicBlock + 0.5),
		}
		// 拖动前留一份标注层快照，之后只恢复被改动的小块
		a.preDrag = a.Layer.Clone()
		a.dragBox = core.Rect{}
	}
}

// numberNext 返回下一个序号：始终取"现有最大编号 + 1"，撤销/删除后不会跳号。
// 对齐标准 123 序号标记的递增规则。
func (a *App) numberNext() int {
	maxN := 0
	for i := range a.Items {
		if a.Items[i].Tool == core.ToolNumber && a.Items[i].Number > maxN {
			maxN = a.Items[i].Number
		}
	}
	n := maxN + 1
	if n < 1 {
		n = 1
	}
	return n
}

func (a *App) pressureSettings() core.PressureSettings {
	ps := a.PS
	if !a.Pressure {
		ps.Enabled = false
	}
	return ps
}

func (a *App) appendStrokePoint(loc core.Pt, width float64) {
	a.appendStrokePointP(loc, width, 1)
}

// fillMixItem 把 Stroke 记下的采样节点搬进 Item：点 / 直径 / 压力三组一一对应。
// 不用鼠标原始点：稳定器输出才是真正盖章的位置，重绘必须按同一串节点走。
func (a *App) fillMixItem(s *core.Stroke) {
	if a.curItem == nil || s == nil {
		return
	}
	nodes := s.MixPath()
	if len(nodes) == 0 {
		return
	}
	a.curItem.Points = a.curItem.Points[:0]
	a.curItem.Widths = a.curItem.Widths[:0]
	a.curItem.Pressures = a.curItem.Pressures[:0]
	for _, n := range nodes {
		a.curItem.Points = append(a.curItem.Points, n.P)
		a.curItem.Widths = append(a.curItem.Widths, n.R*2)
		a.curItem.Pressures = append(a.curItem.Pressures, n.Pressure)
	}
}

// appendStrokePointP 记录一个节点连同当次压力。混合画笔重放要按压力缩放混色，
// 所以压力必须和点一起存，且两个数组永远同长。
func (a *App) appendStrokePointP(loc core.Pt, width, pressure float64) {
	if a.curItem == nil {
		return
	}
	// 稳定器已经做过坐标平滑，这里只记录最终落点
	if n := len(a.curItem.Points); n > 0 {
		last := a.curItem.Points[n-1]
		if last.Dist(loc) < 0.4 {
			return
		}
	}
	a.curItem.Points = append(a.curItem.Points, loc)
	a.curItem.Widths = append(a.curItem.Widths, width)
	if a.curItem.Tool == core.ToolMix {
		a.curItem.Pressures = append(a.curItem.Pressures, clampF(pressure, 0, 1))
	}
}

// updateLiquify 处理液化拖动：对齐 picSSS，位移场累积、快照采样。
func (a *App) updateLiquify(p core.Pt) {
	if a.curItem == nil || a.Layer == nil || a.liquifySnap == nil || a.liquifyField == nil || len(a.curItem.Points) == 0 {
		return
	}
	loc := a.toLocal(p)
	prev := a.curItem.Points[len(a.curItem.Points)-1]
	dx := loc.X - prev.X
	dy := loc.Y - prev.Y
	dist := math.Sqrt(dx*dx + dy*dy)
	radius := a.LiquifyDiameter / 2
	// 对齐 rust board.rs：位移太小不落步；大位移拆成最多 2 个子步，避免一次拖太远出现断层。
	minDist := clampF(radius*0.012, 1.25, 6)
	if dist < minDist {
		return
	}
	steps := int(math.Ceil(dist / 64))
	if steps < 1 {
		steps = 1
	}
	if steps > 2 {
		steps = 2
	}
	stepX := dx / float64(steps)
	stepY := dy / float64(steps)
	still := a.LiqStrength
	if still <= 0 {
		still = 0.05
	}
	mode := a.LiquifyMode
	if a.curItem != nil && a.curItem.LiqMode >= 0 && a.curItem.LiqMode <= 2 {
		mode = a.curItem.LiqMode
	}
	for i := 1; i <= steps; i++ {
		cx := prev.X + stepX*float64(i)
		cy := prev.Y + stepY*float64(i)
		// 拖动期只做双线性预览：一次只搬一个笔刷方框，几毫秒。
		// 提笔时再用最终位移场做一次 Catmull-Rom 提交（WarpRect）。
		box := a.liquifyField.Step(a.liquifySnap, a.Layer, cx, cy, radius, 0, stepX, stepY, still, mode, true)
		if !box.Empty() {
			// 网点不能用双线性搬像素：每步直接按当前位移场重画几何网屏，
			// 旧位置和新位置都清掉重画，拖动期和松手后是同一张图。
			toneBox := a.previewToneLiquify()
			if !toneBox.Empty() {
				a.InvalidateRaw(toneBox.Add(a.Sel.X, a.Sel.Y, 0, 0))
			}
			// 逐块报脏，不并包围盒：一次长拖的包围盒会越滾越大，每帧都重合成一大片。
			a.InvalidateRaw(box.Add(a.Sel.X, a.Sel.Y, 0, 0))
			a.dragBox = unionBox(a.dragBox, box)
			a.liqDirty = unionBox(a.liqDirty, box)
			a.curItem.Box = a.dragBox
		}
	}
	a.curItem.Points = append(a.curItem.Points, loc)
	a.curItem.End = loc
}

// toneProfile 返回当前网点参数：图样与大小/密度跟随工具条，角度由预设决定。
func (a *App) toneProfile() core.ToneProfile {
	p := core.DefaultToneProfile()
	if a.ToneScale > 0 {
		p.Scale = a.ToneScale
	}
	p.Density = a.ToneDensity
	p.Angle = a.ToneAngle
	if a.TonePattern >= 1 && a.TonePattern <= len(core.TonePresets) {
		p.Pattern = a.TonePattern
	}
	return p
}

// toneWidth 把稳定器输出的压力换成网点笔径：与画笔共用同一个 SizeForPressure，
// 压力关掉时就是固定的网点直径。
func (a *App) toneWidth(pressure float64) float64 {
	base := a.ToneDiameter
	if base < 1 {
		base = 1
	}
	if !a.Pressure {
		return base
	}
	w := core.Preset(core.BrushTone).SizeForPressure(pressure, base)
	if w < 1 {
		w = 1
	}
	return w
}

// updateTone 处理网点拖动：稳定器出节点，逐段按各自的笔径落网屏，
// 与重放（RenderItem → ToneApply(Widths)）完全同序、同参数。
func (a *App) updateTone(p core.Pt, pressure float64) {
	if a.curItem == nil || a.Layer == nil || a.toneStab == nil || len(a.curItem.Points) == 0 {
		return
	}
	loc := a.toLocal(p)
	prof := a.toneProfile()
	for _, n := range a.toneStab.Push(core.RawSample{P: loc, Pressure: pressure, Time: nowMillis()}) {
		if n.Pressure <= 0 {
			continue
		}
		w := a.toneWidth(n.Pressure)
		if n.P.Dist(a.toneLast) < 0.4 && absF(w-a.toneLastW) < 0.01 {
			continue
		}
		box := core.ToneApplySegment(a.Tone, a.toneLast, n.P, a.toneLastW/2, w/2, prof, a.Color)
		if !box.Empty() {
			a.Invalidate(box.Add(a.Sel.X, a.Sel.Y, 0, 0))
			a.dragBox = unionBox(a.dragBox, box)
		}
		a.curItem.Points = append(a.curItem.Points, n.P)
		a.curItem.Widths = append(a.curItem.Widths, w)
		a.curItem.End = n.P
		a.curItem.Width = w
		a.curItem.Box = a.dragBox
		a.toneLast = n.P
		a.toneLastW = w
	}
}

func unionBox(a, b core.Rect) core.Rect {
	if a.Empty() {
		return b
	}
	if b.Empty() {
		return a
	}
	x0, y0 := a.X, a.Y
	if b.X < x0 {
		x0 = b.X
	}
	if b.Y < y0 {
		y0 = b.Y
	}
	x1, y1 := a.X+a.W, a.Y+a.H
	if b.X+b.W > x1 {
		x1 = b.X + b.W
	}
	if b.Y+b.H > y1 {
		y1 = b.Y + b.H
	}
	return core.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

// applyToneProfileValue 修改当前网屏图样的参数，并把已画好的同图样网点重放。
// 网点 Item 保存的是笔迹几何 + 参数，密度变化不需要重新落笔。
func (a *App) applyToneProfileValue(key ui.ParamKey, value float64) {
	idx := a.TonePattern - 1
	if idx < 0 || idx >= len(a.ToneProfiles) {
		return
	}
	prof := a.ToneProfiles[idx]
	switch key {
	case ui.ParamToneDensity:
		value = clampF(value, 1, 100)
		prof.Density = value
		a.ToneDensity = value
	case ui.ParamToneScale:
		value = clampF(value, 0.1, 8)
		prof.Scale = value
		a.ToneScale = value
	case ui.ParamToneAngle:
		value = clampF(value, 0, 180)
		prof.Angle = value
		a.ToneAngle = value
	default:
		return
	}
	prof.Pattern = a.TonePattern
	a.ToneProfiles[idx] = prof
	a.retoneToneItems(a.TonePattern)
}

// retoneToneItems 只改当前图样的网点 Item，然后重放这些 Item 的旧包围盒。
// 其他图样、其他工具都不动，避免调一次密度把整张 4K 标注层重建。
func (a *App) retoneToneItems(pattern int) {
	if a.Layer == nil || pattern < 1 || pattern > len(a.ToneProfiles) {
		return
	}
	prof := a.ToneProfiles[pattern-1]
	affected := core.Rect{}
	changed := false
	for i := range a.Items {
		it := &a.Items[i]
		if it.Tool != core.ToolTone || !it.ToneSet || it.TonePattern != pattern {
			continue
		}
		if it.ToneDensity == prof.Density && it.ToneAngle == prof.Angle && it.ToneScale == prof.Scale {
			continue
		}
		it.ToneDensity = prof.Density
		it.ToneAngle = prof.Angle
		it.ToneScale = prof.Scale
		it.ToneSet = true
		affected = unionBox(affected, it.Box)
		changed = true
	}
	if !changed || affected.Empty() {
		return
	}
	// 网点在独立层里：只重算网点层，标注层（画笔）一个像素都不动。
	a.repaintToneItems(affected)
}

// repaintItemsInRect 清掉一块区域后按原顺序重放与之相交的 Item。
// 这样被网点压暗/替换的旧像素会真正恢复，而不是在旧网点上再叠一层。
func (a *App) repaintItemsInRect(r core.Rect) {
	if a.Layer == nil || !a.Layer.Valid() {
		return
	}
	r = r.Expand(2).Intersect(a.Layer.Bounds())
	if r.Empty() {
		return
	}
	// 油漆桶/液化依赖整层历史状态，局部重放会得到错误结果；退回整层重建。
	if !a.canReplayToneRect(r) {
		a.rebuild()
		return
	}
	// 重放会把一条 Item 完整画一遍，所以清掉的区域必须完整包住每条要重画的 Item：
	// 否则它在 r 之外的那半截会被画第二遍，网点/笔迹凭空变深。
	for pass := 0; pass <= len(a.Items); pass++ {
		grown := r
		for i := range a.Items {
			b := core.ItemBounds(&a.Items[i], a.TextR)
			if b.Intersect(r).Empty() {
				continue
			}
			grown = unionBox(grown, b)
		}
		grown = grown.Intersect(a.Layer.Bounds())
		if grown == r {
			break
		}
		r = grown
	}
	a.Layer.ClearRect(r)
	a.replayItems(r)
	a.layerEmpty = len(a.Items) == 0
	a.Invalidate(r.Add(a.Sel.X, a.Sel.Y, 0, 0))
}

// repaintToneItems 只重算网点层：改网点参数时不该碰标注层，
// 否则画笔会被"重放"，笔迹质感跟实时画的对不上。
// 网点层要整层重算——液化过之后每颗网点的几何都记录在液化 Item 里。
func (a *App) repaintToneItems(r core.Rect) {
	if a.Tone == nil || !a.Tone.Valid() {
		return
	}
	oldBox := a.toneUnionBox()
	newBox := a.renderToneLayer()
	a.toneBox = newBox
	a.Invalidate(unionBox(oldBox, newBox).Add(a.Sel.X, a.Sel.Y, 0, 0))
}

func (a *App) canReplayToneRect(r core.Rect) bool {
	for i := range a.Items {
		switch a.Items[i].Tool {
		case core.ToolBucket, core.ToolLiquify:
			if !core.ItemBounds(&a.Items[i], a.TextR).Intersect(r).Empty() {
				return false
			}
		}
	}
	return true
}

func (a *App) updateDragItem(p core.Pt) {
	if a.curItem == nil {
		return
	}
	loc := a.toLocal(p)
	switch a.curItem.Tool {
	case core.ToolEraser:
		a.updateEraser(p, 1)
	case core.ToolBase:
		a.curItem.End = loc
		// 只恢复上一帧方块覆盖的那块，再把当前矩形重画上去。
		if a.preBase != nil && !a.dragBox.Empty() && a.BasePatch != nil {
			a.BasePatch.CopyRectFrom(a.preBase, a.dragBox)
			a.Invalidate(a.dragBox.Add(a.Sel.X, a.Sel.Y, 0, 0))
		}
		if a.BasePatch != nil {
			core.RenderItem(a.curItem, a.BasePatch, a.Src, a.TextR)
		}
		nb := core.ItemBounds(a.curItem, a.TextR).Intersect(a.BasePatch.Bounds())
		a.dragBox = nb
		a.Invalidate(nb.Add(a.Sel.X, a.Sel.Y, 0, 0))
	case core.ToolSelect:
		a.curItem.End = loc
		if a.preDrag != nil {
			dx := int(loc.X - a.curItem.Start.X)
			dy := int(loc.Y - a.curItem.Start.Y)
			a.Layer.Clear()
			a.Layer.CopyFrom(a.preDrag, a.Layer.Bounds(), dx, dy)
			if a.preTone != nil && a.Tone != nil {
				a.Tone.Clear()
				a.Tone.CopyFrom(a.preTone, a.Tone.Bounds(), dx, dy)
			}
			if a.preBase != nil && a.BasePatch != nil {
				a.BasePatch.Clear()
				a.BasePatch.CopyFrom(a.preBase, a.BasePatch.Bounds(), dx, dy)
			}
		}
		a.InvalidateAll()
	default:
		a.curItem.End = loc
		// 只把上一次图元占的矩形还原，再重画当前图元
		if a.preDrag != nil && !a.dragBox.Empty() {
			a.Layer.CopyRectFrom(a.preDrag, a.dragBox)
			a.Invalidate(a.dragBox.Add(a.Sel.X, a.Sel.Y, 0, 0))
		}
		core.RenderItem(a.curItem, a.Layer, a.Src, a.TextR)
		nb := core.ItemBounds(a.curItem, a.TextR).Intersect(a.Layer.Bounds())
		a.dragBox = nb
		a.Invalidate(nb.Add(a.Sel.X, a.Sel.Y, 0, 0))
	}
}

// eraserRadius 是橡皮当前半径：和画笔共用直径与压力，鼠标按满径。
func (a *App) eraserRadius(pressure float64) float64 {
	base := a.Width / 2
	if base < 0.5 {
		base = 0.5
	}
	if !a.Pressure {
		return base
	}
	return math.Max(0.5, base*clampF(pressure, 0, 1.8))
}

// updateEraser 沿着两次采样之间的胶囊连续擦除。橡皮不是对象删除器：
// 它和画笔一样是一条路径，必须同时擦掉标注层的颜色与网点层的墨点。
func (a *App) updateEraser(p core.Pt, pressure float64) {
	if a.curItem == nil || a.curItem.Tool != core.ToolEraser {
		return
	}
	loc := a.toLocal(p)
	from := a.curItem.End
	a.erasedSegment(from, loc, a.eraserRadius(pressure))
	a.curItem.Points = append(a.curItem.Points, loc)
	a.curItem.End = loc
}

// erasedSegment 一次擦除标注层与网点层的同一段胶囊，只报一个脏矩形。
// 网点层是预乘 alpha，必须连 RGB 一起按覆盖率衰减；标注层是直通 alpha，
// 只改 A 通道，避免半透明边缘被二次乘黑。
func (a *App) erasedSegment(from, to core.Pt, radius float64) {
	if a.Layer == nil {
		return
	}
	box := core.EraseSegment(a.Layer, from, to, radius, radius, false)
	if a.Tone != nil && a.Tone.Valid() {
		box = unionBox(box, core.EraseSegment(a.Tone, from, to, radius, radius, true))
	}
	if !box.Empty() {
		a.Invalidate(box.Add(a.Sel.X, a.Sel.Y, 0, 0))
	}
}

func (a *App) validCurItem() bool {
	if a.curItem == nil {
		return false
	}
	switch a.curItem.Tool {
	case core.ToolRect, core.ToolEllipse, core.ToolArrow, core.ToolHighlight, core.ToolMosaic, core.ToolBase:
		r := normalizeRect(a.curItem.Start, a.curItem.End)
		return r.W >= 3 && r.H >= 3
	case core.ToolSelect, core.ToolEraser:
		return false
	}
	return true
}

// setBaseFillOpacity 调“方形底色”的透明度：新方块按它画，已有方块也一起变，
// 这样用户画完还能在工具条上拖着数值来回调。
func (a *App) setBaseFillOpacity(op float64) {
	a.BaseFillOpacity = clampF(op, 0, 1)
	for i := range a.Items {
		if a.Items[i].Tool == core.ToolBase {
			a.Items[i].Opacity = a.BaseFillOpacity
		}
	}
	a.renderBaseLayer()
	a.Invalidate(a.Sel)
}

// renderBaseLayer 只重画方形底色层：白色实心块在标注层/网点层下面。
func (a *App) renderBaseLayer() core.Rect {
	if a.BasePatch == nil || !a.BasePatch.Valid() {
		return core.Rect{}
	}
	a.BasePatch.Clear()
	var box core.Rect
	for i := range a.Items {
		if a.Items[i].Tool != core.ToolBase {
			continue
		}
		a.Items[i].Opacity = a.BaseFillOpacity
		core.RenderItem(&a.Items[i], a.BasePatch, a.Src, a.TextR)
		box = unionBox(box, core.ItemBounds(&a.Items[i], a.TextR))
	}
	return box
}

// ClearAnnotation 清空整个标注层（工具条上的垃圾桶）。
func (a *App) ClearAnnotation() {
	a.Items = nil
	a.Redo = nil
	a.curItem = nil
	if a.Layer != nil {
		a.Layer = core.NewImage(a.Layer.W, a.Layer.H)
	}
	if a.Tone != nil {
		a.Tone = core.NewImage(a.Tone.W, a.Tone.H)
	}
	if a.BasePatch != nil {
		a.BasePatch = core.NewImage(a.BasePatch.W, a.BasePatch.H)
	}
	a.layerEmpty = true
	a.Invalidate(a.Sel)
	a.toolbarChanged()
}

// numberSize 序号字号：跟随画笔直径。
func (a *App) numberSize() float64 { return 14 + a.Width*0.8 }
func (a *App) textSize() float64   { return 14 + a.Width*1.1 }

// ---------- 工具条动作 ----------

func (a *App) clickToolbar(h ui.Hit, p core.Pt) {
	if TraceLog != nil {
		TraceLog("clickToolbar kind=%d tool=%d popup=%d", h.Kind, h.Tool, a.Toolbar.Popup)
	}
	switch h.Kind {
	case ui.HitPattern:
		// 六个网屏预设：切换到该图样，并恢复它上一次调整过的密度/角度/比例。
		if h.Row >= 0 && h.Row < len(core.TonePresets) {
			p := core.TonePresets[h.Row]
			if h.Row < len(a.ToneProfiles) {
				p = a.ToneProfiles[h.Row]
			}
			a.TonePattern = h.Row + 1
			a.ToneDensity = p.Density
			a.ToneAngle = p.Angle
			a.ToneScale = p.Scale
			a.saveSettings()
			a.toolbarChanged()
		}
		return
	case ui.HitTool:
		a.Tool = h.Tool
		if isBrushTool(a.Tool) {
			a.lastBrush = a.Tool
		}
		// 切到混合画笔时重读设置页里的混色默认值（设置页改完不用重启）。
		if a.Tool == core.ToolMix {
			a.reloadMixPrefs()
		}
		a.saveSettings()
	case ui.HitScrub:
		// 数值直接左右拖：按下即进入拖动，后续位移在 PointerMove 里按 4px 一步换算。
		a.scrubKey = h.Key
		a.scrubValue = scrubStartValue(h.Key, a.View())
		a.scrubRemainder = 0
		a.scrubLastX = p.X
		return
	case ui.HitBrushTip:
		// 顶部两个笔头小格：点哪个就是哪个，立即生效并记住。
		a.BrushTip = h.Row
		a.saveSettings()
		a.toolbarChanged()
		return
	case ui.HitLiqMode:
		if h.Row >= 0 && h.Row <= 2 {
			a.LiquifyMode = h.Row
			a.saveSettings()
			a.toolbarChanged()
		}
		return
	case ui.HitColor:
		a.Color = h.Color
	case ui.HitBaseFill:
		// 方形底色按钮切换的是“画白色方块”这个工具，不是一次性开关。
		if a.Tool == core.ToolBase {
			// 再点一次退出底色工具，回到进入前那支笔（避免退出后画不出东西）。
			if a.basePrevTool != core.ToolBase {
				a.Tool = a.basePrevTool
			} else {
				a.Tool = core.ToolPen
			}
		} else {
			a.basePrevTool = a.Tool
			a.Tool = core.ToolBase
		}
		a.saveSettings()
		a.toolbarChanged()
		return
	case ui.HitUndo:
		a.Undo()
	case ui.HitRedo:
		a.RedoLast()
	case ui.HitCopy:
		if a.OnCopy != nil {
			a.OnCopy(a.Export())
		}
	case ui.HitClear:
		a.ClearAnnotation()
	case ui.HitSave:
		if a.OnSave != nil {
			a.OnSave(a.Export())
		}
	case ui.HitPin:
		if a.OnPin != nil {
			a.OnPin(a.Export())
		}
	case ui.HitCancel:
		if a.OnCancel != nil {
			a.OnCancel()
		}
	case ui.HitDone:
		if a.OnDone != nil {
			a.OnDone(a.Export())
		}
	case ui.HitPressure:
		a.Pressure = !a.Pressure
	case ui.HitWidth:
		a.togglePopup(ui.PopupWidth)
	case ui.HitOpacity:
		a.togglePopup(ui.PopupOpacity)
	case ui.HitToolParams:
		// 面板内容随当前工具变；没有专属参数的工具点了不展开
		if len(ui.ParamRows(a.View())) > 0 {
			a.togglePopup(ui.PopupParams)
		}
	case ui.HitPopup:
		// 在弹出面板内按下，立即按位置取值并进入拖动
		a.popupRow = h.Row
		a.popupDrag = a.Toolbar.Popup
		a.applyPopupValue()
		return
	case ui.HitPalette:
		a.SetMessage("色板：点击圆点切换颜色")
	}
	a.toolbarChanged()
}

// togglePopup 弹出/收起参数滑块；同一按钮再点一次收起。
func (a *App) togglePopup(kind int) {
	if a.Toolbar.Popup == kind {
		a.Toolbar.Popup = ui.PopupNone
	} else {
		a.Toolbar.Popup = kind
	}
	// 换展开项时旧的按下状态要清掉，避免拖错滑块
	a.popupDrag = 0
	// 收起或切换时，旧面板区域要涂回背景
	if !a.popupBox.Empty() {
		a.Invalidate(a.popupBox)
		a.popupBox = core.Rect{}
	}
}

// applyPopupValue 按光标位置换算当前弹出面板某一行的取值。
func (a *App) applyPopupValue() {
	row := a.Toolbar.PopupSliderAt(a.popupRow)
	if row.W <= 0 {
		return
	}
	rows := ui.ParamRows(a.View())
	if a.Toolbar.Popup == ui.PopupWidth {
		rows = []ui.ParamRow{{Min: 1, Max: 64, Key: ui.ParamWidth}}
	} else if a.Toolbar.Popup == ui.PopupOpacity {
		rows = []ui.ParamRow{{Min: 0.05, Max: 1, Key: ui.ParamOpacity}}
	}
	if a.popupRow < 0 || a.popupRow >= len(rows) {
		return
	}
	spec := rows[a.popupRow]
	frac := clampF((a.Cursor.X-float64(row.X))/float64(row.W), 0, 1)
	v := spec.Min + frac*(spec.Max-spec.Min)
	switch spec.Key {
	case ui.ParamWidth:
		a.Width = v
	case ui.ParamMixWidth:
		a.MixWidth = math.Round(v)
		a.mixTouched = true
	case ui.ParamMixBlend:
		a.MixBlend = v
		a.mixTouched = true
	case ui.ParamMixDilution:
		a.MixDilution = v
		a.mixTouched = true
	case ui.ParamMixPersist:
		a.MixPersist = v
		a.mixTouched = true
	case ui.ParamMosaicBlock:
		a.MosaicBlock = v
	case ui.ParamOpacity:
		a.Opacity = v
	case ui.ParamLiquifyStrength:
		a.LiqStrength = v
	case ui.ParamLiquifyHardness:
		a.LiqHardness = v
	case ui.ParamToneScale:
		a.applyToneProfileValue(ui.ParamToneScale, v)
	case ui.ParamToneDensity:
		a.applyToneProfileValue(ui.ParamToneDensity, v)
	case ui.ParamToneAngle:
		a.applyToneProfileValue(ui.ParamToneAngle, v)
	case ui.ParamBucketTolerance:
		a.BucketTolerance = v
	default:
		return
	}
	a.toolbarChanged()
}

// scrubStartValue 取某个内联数值的拖动起点。
func scrubStartValue(key ui.ParamKey, st ui.ViewState) float64 {
	switch key {
	case ui.ParamWidth:
		return st.Width
	case ui.ParamMixWidth:
		return st.MixWidth
	case ui.ParamMixBlend:
		return st.MixBlend * 100
	case ui.ParamMixDilution:
		return st.MixDilution * 100
	case ui.ParamMixPersist:
		return st.MixPersist * 100
	case ui.ParamToneDiameter:
		return st.ToneDiameter
	case ui.ParamToneScale:
		return st.ToneScale
	case ui.ParamToneDensity:
		return st.ToneDensity
	case ui.ParamBucketTolerance:
		return st.BucketTolerance * 100
	case ui.ParamLiquifyDiameter:
		return st.LiquifyDiameter
	case ui.ParamBaseOpacity:
		return st.BaseFillOpacity * 100
	}
	return 0
}

// scrubStep 是拖动一格的增量，对齐 picSSS 的 _ScrubbableNumber.step。
func scrubStep(key ui.ParamKey) float64 {
	switch key {
	case ui.ParamWidth, ui.ParamToneDiameter, ui.ParamMixWidth:
		return 1
	case ui.ParamToneScale:
		return 0.05
	case ui.ParamToneDensity:
		return 1
	case ui.ParamBucketTolerance, ui.ParamLiquifyDiameter:
		return 1
	case ui.ParamMixBlend, ui.ParamMixDilution, ui.ParamMixPersist:
		return 1
	case ui.ParamBaseOpacity:
		return 1
	}
	return 1
}

// scrubClamp 按参数范围钳制拖动值。
func scrubClamp(key ui.ParamKey, v float64) float64 {
	switch key {
	case ui.ParamWidth, ui.ParamToneDiameter, ui.ParamMixWidth:
		return math.Round(clampF(v, 1, 500))
	case ui.ParamToneScale:
		return clampF(v, 0.1, 8)
	case ui.ParamToneDensity:
		return clampF(v, 1, 100)
	case ui.ParamBucketTolerance:
		return clampF(v, 0, 10)
	case ui.ParamLiquifyDiameter:
		return math.Round(clampF(v, 1, 500))
	case ui.ParamMixBlend, ui.ParamMixDilution, ui.ParamMixPersist:
		return clampF(v, 0, 100)
	case ui.ParamBaseOpacity:
		return clampF(v, 0, 100)
	}
	return v
}

// applyScrub 把拖动后的值写回 App。
func (a *App) applyScrub(key ui.ParamKey, v float64) {
	switch key {
	case ui.ParamWidth:
		a.Width = math.Round(clampF(v, 1, 500))
	case ui.ParamMixWidth:
		a.MixWidth = math.Round(clampF(v, 1, 500))
		a.mixTouched = true
	case ui.ParamMixBlend:
		a.MixBlend = clampF(v/100, 0, 1)
		a.mixTouched = true
	case ui.ParamMixDilution:
		a.MixDilution = clampF(v/100, 0, 1)
		a.mixTouched = true
	case ui.ParamMixPersist:
		a.MixPersist = clampF(v/100, 0, 1)
		a.mixTouched = true
	case ui.ParamToneDiameter:
		a.ToneDiameter = math.Round(clampF(v, 1, 500))
	case ui.ParamToneScale:
		a.applyToneProfileValue(ui.ParamToneScale, v)
	case ui.ParamToneDensity:
		a.applyToneProfileValue(ui.ParamToneDensity, v)
	case ui.ParamToneAngle:
		a.applyToneProfileValue(ui.ParamToneAngle, v)
	case ui.ParamBucketTolerance:
		a.BucketTolerance = v / 100
	case ui.ParamLiquifyDiameter:
		a.LiquifyDiameter = math.Round(clampF(v, 1, 500))
	case ui.ParamBaseOpacity:
		a.setBaseFillOpacity(clampF(v/100, 0, 1))
	default:
		return
	}
	a.toolbarChanged()
}

// widthFromX 把滑块横向位置映射到 1..500 px（整数，笔径不再有小数）。
func (a *App) widthFromX(rowX, rowW float64) float64 {
	if rowW <= 0 {
		return a.Width
	}
	frac := (a.Cursor.X - rowX - 10*a.Scale()) / (rowW - 20*a.Scale())
	frac = clampF(frac, 0, 1)
	return math.Round(1 + frac*499)
}

// opacityFromX 把滑块位置映射到 5%..100%。
func (a *App) opacityFromX(rowX, rowW float64) float64 {
	if rowW <= 0 {
		return a.Opacity
	}
	frac := (a.Cursor.X - rowX - 10*a.Scale()) / (rowW - 20*a.Scale())
	frac = clampF(frac, 0, 1)
	return 0.05 + frac*0.95
}

// ---------- 撤销 / 重做 ----------

func (a *App) Undo() {
	if len(a.Items) == 0 {
		return
	}
	last := a.Items[len(a.Items)-1]
	a.Items = a.Items[:len(a.Items)-1]
	a.Redo = append(a.Redo, last)
	a.rebuild()
}

func (a *App) RedoLast() {
	if len(a.Redo) == 0 {
		return
	}
	last := a.Redo[len(a.Redo)-1]
	a.Redo = a.Redo[:len(a.Redo)-1]
	a.Items = append(a.Items, last)
	a.rebuild()
}

// ---------- 键盘 ----------

// isBrushTool 判断是不是画笔类工具。工具条上可见的是画笔/混合画笔/铅笔，
// 三个都算“画笔”，B 键在它们之间轮换。
func isBrushTool(t core.Tool) bool {
	switch t {
	case core.ToolPen, core.ToolMix, core.ToolPencil,
		core.ToolWatercolor, core.ToolFineliner, core.ToolMarker, core.ToolAirbrush:
		return true
	}
	return false
}

// nextBrushTool 按工具条顺序换下一支画笔：画笔 → 混合画笔 → 铅笔 → 画笔。
func nextBrushTool(t core.Tool) core.Tool {
	switch t {
	case core.ToolPen:
		return core.ToolMix
	case core.ToolMix:
		return core.ToolPencil
	case core.ToolPencil:
		return core.ToolPen
	}
	return core.ToolPen
}

// KeyTool 只处理四个工具快捷键：B 画笔、E 橡皮、L 液化、P 网点。
// 其余工具直接点工具条；不再响应 V/J/D/G/T/K/N/U 等键。
func (a *App) KeyTool(b byte) bool {
	switch b {
	case 'B', 'b':
		if isBrushTool(a.Tool) {
			a.Tool = nextBrushTool(a.Tool)
		} else {
			a.Tool = a.lastBrush
			if !isBrushTool(a.Tool) {
				a.Tool = core.ToolPen
			}
		}
		a.lastBrush = a.Tool
		if a.Tool == core.ToolMix {
			a.reloadMixPrefs()
		}
		a.UpdateToolbar()
		return true
	case 'E', 'e':
		a.Tool = core.ToolEraser
	case 'L', 'l':
		a.Tool = core.ToolLiquify
	case 'P', 'p':
		a.Tool = core.ToolTone
	default:
		return false
	}
	a.UpdateToolbar()
	return true
}

func (a *App) KeyWidth(delta float64) {
	// [ ] 跟着当前工具有效尺寸走：网点/液化/混合画笔各有一份直径，不能只改画笔宽度
	switch a.Tool {
	case core.ToolTone:
		a.ToneDiameter = math.Round(clampF(a.ToneDiameter+delta, 1, 500))
	case core.ToolLiquify:
		a.LiquifyDiameter = math.Round(clampF(a.LiquifyDiameter+delta, 1, 500))
	case core.ToolMix:
		a.MixWidth = math.Round(clampF(a.MixWidth+delta, 1, 500))
	default:
		a.Width = math.Round(clampF(a.Width+delta, 1, 500))
	}
	a.saveWidth()
	a.UpdateToolbar()
}

// ---------- 导出 ----------

// Export 把选区与标注层合成成一张不透明 RGBA。
// 全整数运算 + 按 32 位直接写 RGBA 缓冲：4K 全屏从 70ms 级降到 30ms 级（1080p 约 6ms），
// 回车提交时这一步留在消息线程上也不会被看出来。
func (a *App) Export() *image.RGBA {
	done := enterPhase("Export")
	defer done()
	w, h := a.Sel.W, a.Sel.H
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	if w <= 0 || h <= 0 || a.Screen == nil {
		return out
	}

	// 选区可能有一部分落在桌面外（负坐标、多屏拼缝），只处理真正有像素的行列。
	x0 := maxInt(0, -a.Sel.X)
	x1 := mini(w, a.Screen.W-a.Sel.X)
	y0 := maxInt(0, -a.Sel.Y)
	y1 := mini(h, a.Screen.H-a.Sel.Y)
	if x1 <= x0 || y1 <= y0 {
		return out
	}

	dst := unsafe.Slice((*uint32)(unsafe.Pointer(&out.Pix[0])), w*h)
	sPix := unsafe.Slice((*uint32)(unsafe.Pointer(&a.Screen.Pix[0])), a.Screen.W*a.Screen.H)
	layer := a.Layer
	useLayer := layer != nil && layer.W == w && layer.H == h
	patch := a.BasePatch
	usePatch := patch != nil && patch.Valid() && patch.W == w && patch.H == h
	var pPix []uint32
	if usePatch {
		pPix = unsafe.Slice((*uint32)(unsafe.Pointer(&patch.Pix[0])), w*h)
	}
	var lPix []uint32
	if useLayer {
		lPix = unsafe.Slice((*uint32)(unsafe.Pointer(&layer.Pix[0])), w*h)
	}
	for y := y0; y < y1; y++ {
		// 行首按选区坐标换算到桌面像素；x0/x1 已经把越界部分让过去了
		base := (a.Sel.Y+y)*a.Screen.W + a.Sel.X
		// 按实际区间切片，内层循环不再做下标加法和边界检查
		drow := dst[y*w+x0 : y*w+x1]
		srow := sPix[base+x0 : base+x1]
		if !useLayer {
			for i, p := range srow {
				if usePatch {
					if pa := pPix[y*w+x0+i] >> 24; pa != 0 {
						if pa == 255 {
							p = 0xFFFFFFFF
						} else {
							inv := 255 - pa
							rr := (255*pa + uint32(p>>16&0xFF)*inv) / 255
							gg := (255*pa + uint32(p>>8&0xFF)*inv) / 255
							bb := (255*pa + uint32(p&0xFF)*inv) / 255
							p = 0xFF000000 | rr<<16 | gg<<8 | bb
						}
					}
				}
				drow[i] = rgba32(p)
			}
			continue
		}
		lrow := lPix[y*w+x0 : y*w+x1]
		for i, sp := range lrow {
			dp := srow[i]
			if usePatch {
				if pa := pPix[y*w+x0+i] >> 24; pa != 0 {
					if pa == 255 {
						dp = 0xFFFFFFFF
					} else {
						inv := 255 - pa
						rr := (255*pa + uint32(dp>>16&0xFF)*inv) / 255
						gg := (255*pa + uint32(dp>>8&0xFF)*inv) / 255
						bb := (255*pa + uint32(dp&0xFF)*inv) / 255
						dp = 0xFF000000 | rr<<16 | gg<<8 | bb
					}
				}
			}
			sa := sp >> 24
			if sa == 0 {
				drow[i] = rgba32(dp)
				continue
			}
			if sa == 255 {
				drow[i] = rgba32(sp)
				continue
			}
			inv := 255 - sa
			rr := (sp>>16&0xFF)*sa + (dp>>16&0xFF)*inv
			gg := (sp>>8&0xFF)*sa + (dp>>8&0xFF)*inv
			bb := (sp&0xFF)*sa + (dp&0xFF)*inv
			// v/255 用 (v+1+(v>>8))>>8 精确取整，避免每像素三次整数除法
			drow[i] = 0xFF000000 |
				((bb+1+(bb>>8))>>8)<<16 |
				((gg+1+(gg>>8))>>8)<<8 |
				((rr + 1 + (rr >> 8)) >> 8)
		}
	}
	// 网点层最后叠：和界面合成同一条路径，导出的图才和屏幕上看到的一致。
	tone := a.Tone
	if tone != nil && tone.Valid() && tone.W == w && tone.H == h {
		tPix := unsafe.Slice((*uint32)(unsafe.Pointer(&tone.Pix[0])), w*h)
		for y := y0; y < y1; y++ {
			drow := dst[y*w+x0 : y*w+x1]
			trow := tPix[y*w+x0 : y*w+x1]
			for i, sp := range trow {
				sa := sp >> 24
				if sa == 0 {
					continue
				}
				dp := drow[i]
				inv := 255 - sa
				// 网点层是预乘色：out = src + dst*(1-a)；目标像素是 image.RGBA 小端 A,B,G,R
				rr := uint32(sp>>16&0xFF) + (uint32(dp&0xFF)*inv+127)/255
				gg := uint32(sp>>8&0xFF) + (uint32((dp>>8)&0xFF)*inv+127)/255
				bb := uint32(sp&0xFF) + (uint32((dp>>16)&0xFF)*inv+127)/255
				if rr > 255 {
					rr = 255
				}
				if gg > 255 {
					gg = 255
				}
				if bb > 255 {
					bb = 255
				}
				drow[i] = 0xFF000000 | bb<<16 | gg<<8 | rr
			}
		}
	}
	return out
}

// rgba32 把 0xAARRGGBB 转成 image.RGBA 小端内存里的 32 位字（A<<24|B<<16|G<<8|R）。
func rgba32(p uint32) uint32 {
	return 0xFF000000 | (p&0xFF)<<16 | (p & 0xFF00) | (p>>16)&0xFF
}

func SavePNG(path string, rgb *image.RGBA) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, rgb)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func mini(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// ---------- 输出与增量渲染 ----------

// Prepare 绑定输出位图（窗口后台缓冲）并构建压暗底图。
func (a *App) Prepare(out *core.Image) {
	a.Out = out
	a.ensureBase()
	a.tbDirty = true
	a.ppDirty = true
	a.dirtyRects = []core.Rect{out.Bounds()}
}

func (a *App) ensureBase() {
	if a.Base != nil && a.Base.W == a.Screen.W && a.Base.H == a.Screen.H {
		return
	}
	a.Base = core.NewImage(a.Screen.W, a.Screen.H)
	a.Base.DimFrom(a.Screen, DimKeepPercent) // 只压暗一点点，不是把桌面抹黑
	if a.Out != nil {
		a.dirtyRects = []core.Rect{a.Out.Bounds()}
	}
}

// Invalidate 标记一块需要重绘的区域（屏幕坐标）。
// 与已有脏区重叠时合并，远离的脏区保留为独立矩形，避免包围盒膨胀成整屏。
func (a *App) Invalidate(r core.Rect) {
	if a.Out == nil || r.Empty() {
		return
	}
	r = r.Intersect(a.Out.Bounds())
	if r.Empty() {
		return
	}
	for i := 0; i < len(a.dirtyRects); i++ {
		if !a.dirtyRects[i].Intersect(r).Empty() {
			r = a.dirtyRects[i].Union(r)
			a.dirtyRects = append(a.dirtyRects[:i], a.dirtyRects[i+1:]...)
			i = -1
		}
	}
	// 极多小矩形时退回一个大矩形，控制 CPU 合成次数。
	if len(a.dirtyRects) >= 24 {
		u := r
		for _, d := range a.dirtyRects {
			u = u.Union(d)
		}
		a.dirtyRects = []core.Rect{u}
		return
	}
	a.dirtyRects = append(a.dirtyRects, r)
}

func (a *App) InvalidateAll() {
	if a.Out != nil {
		a.dirtyRects = []core.Rect{a.Out.Bounds()}
	}
}

// InvalidateRaw 直接追加小脏区，不做重叠合并。
// 笔迹沿长斜线盖章时，相邻分组会轻微重叠，若合并会连锁膨胀成整条线的包围盒。
func (a *App) InvalidateRaw(r core.Rect) {
	if a.Out == nil || r.Empty() {
		return
	}
	r = r.Intersect(a.Out.Bounds())
	if r.Empty() {
		return
	}
	if len(a.dirtyRects) >= 128 {
		u := r
		for _, d := range a.dirtyRects {
			u = u.Union(d)
		}
		a.dirtyRects = []core.Rect{u}
		return
	}
	a.dirtyRects = append(a.dirtyRects, r)
}

// invalidateSelectionDrag 只刷新选框边缘、尺寸标签以及缩小时被盖回的区域，
// 不再每个鼠标移动都重绘整个选区（4K 全屏时那是每帧 700 万像素）。
func (a *App) invalidateSelectionDrag(old, nw core.Rect) {
	s := a.Scale()
	th := int(58 * s) // 上方尺寸标签的高度
	edge := int(6 * s)
	a.invalidateSelectionEdges(old, th, edge, s)
	a.invalidateSelectionEdges(nw, th, edge, s)
	// 选框变大时，新露出来的内部区域也要从冻结的 Screen 重画；
	// 只失效边缘会留下上一帧的桌面条带（旧实现的实际问题）。
	for _, r := range subtractRect(nw, old) {
		a.InvalidateRaw(r)
	}
	for _, r := range subtractRect(old, nw) {
		a.InvalidateRaw(r)
	}
}

func (a *App) invalidateSelectionEdges(r core.Rect, th, edge int, s float64) {
	if r.Empty() {
		return
	}
	// 这些是互不重叠的细条，不能走 Invalidate 的合并逻辑：
	// 一旦相邻边缘被合并，就会又变回整个选区的大矩形，4K 下每帧几十毫秒。
	// 顶边和尺寸标签是同一块：标签可能比窄选区更宽，所以一次取两者最大宽度，
	// 不再分别失效两次。
	topW := maxInt(r.W+edge*2, int(220*s))
	a.InvalidateRaw(core.Rect{X: r.X - edge, Y: r.Y - th, W: topW, H: th + edge})
	a.InvalidateRaw(core.Rect{X: r.X - edge, Y: r.Bottom() - edge, W: r.W + edge*2, H: edge + 6})
	innerH := maxInt(0, r.H-edge*2)
	a.InvalidateRaw(core.Rect{X: r.X - edge, Y: r.Y + edge, W: edge * 2, H: innerH})
	a.InvalidateRaw(core.Rect{X: r.Right() - edge, Y: r.Y + edge, W: edge * 2, H: innerH})
}

// subtractRect 返回 a 中不被 b 覆盖的部分，最多四块。
func subtractRect(a, b core.Rect) []core.Rect {
	if a.Empty() {
		return nil
	}
	if b.Empty() || a.Intersect(b).Empty() {
		return []core.Rect{a}
	}
	var out []core.Rect
	if b.Y > a.Y {
		out = append(out, core.Rect{X: a.X, Y: a.Y, W: a.W, H: b.Y - a.Y})
	}
	if b.Bottom() < a.Bottom() {
		out = append(out, core.Rect{X: a.X, Y: b.Bottom(), W: a.W, H: a.Bottom() - b.Bottom()})
	}
	y0, y1 := maxInt(a.Y, b.Y), mini(a.Bottom(), b.Bottom())
	if b.X > a.X {
		out = append(out, core.Rect{X: a.X, Y: y0, W: b.X - a.X, H: y1 - y0})
	}
	if b.Right() < a.Right() {
		out = append(out, core.Rect{X: b.Right(), Y: y0, W: a.Right() - b.Right(), H: y1 - y0})
	}
	return out
}

// invalidateCursor 只失效光标与工具条，不再把整个选区标记成脏区。
// 选区边框不随鼠标移动变化；旧实现每次落笔/抬笔都重合成整个选区，
// 4K 全屏选区时就是每笔卡一下的根因。
func (a *App) invalidateCursor() {
	a.Invalidate(a.cursorBox)
	a.Invalidate(a.progRect())
}

// InvalidateChrome 只失效光标和工具条区域，用于换工具/改笔宽这类
// 不影响画布内容的操作；旧实现每次按键都 InvalidateAll，4K 下要白扫 800 万像素。
func (a *App) InvalidateChrome() {
	a.invalidateCursor()
}

// SetMessage 更新顶部提示并按需重绘它所在的一小块。
func (a *App) SetMessage(msg string) {
	if a.Message == msg {
		return
	}
	a.Invalidate(a.hudBox)
	a.hudBox = core.Rect{}
	a.Message = msg
}

// programBox 返回工具条连同弹出滑块的包围盒。
// 工具条在 Windows 上是独立窗口，投影由系统画，所以这里不留自绘阴影边距。
func (a *App) programBox() core.Rect {
	b := a.Toolbar.Bounds
	if b.Empty() {
		return core.Rect{}
	}
	// 面板外侧留出投影的透明边距，独立窗口按像素 alpha 合成，阴影才不会被裁掉。
	pad := a.Toolbar.ShadowPad(a.Scale())
	return core.Rect{X: b.X - pad, Y: b.Y - pad, W: b.W + pad*2, H: b.H + pad*2}
}

// buildPopup 把展开面板的内容单独烤成一张透明底图，交给 popup 窗口叠在系统菜单色上。
func (a *App) buildPopup() {
	a.ppDirty = false
	r := a.Toolbar.PopupRect()
	if a.Toolbar.Popup == ui.PopupNone || r.Empty() {
		a.PopupImg = nil
		return
	}
	a.PopupImg = core.NewImage(r.W, r.H)
	a.Toolbar.RenderPopup(a.PopupImg, a.View(), a.TextR)
	a.ppVer++
}

// PopupImage 返回弹出面板的内容图（透明底，只有滑块与文字）。
func (a *App) PopupImage() *core.Image { return a.PopupImg }

// PopupVersion 是弹出面板内容图的版本号，窗口据此判断是否需要重新上传。
func (a *App) PopupVersion() int { return a.ppVer }

func (a *App) progRect() core.Rect { return a.programBox() }

// buildProgram 把工具条（含展开的滑块面板）烤进离屏小图，状态变化时才重建。
func (a *App) buildProgram() {
	a.tbDirty = false
	b := a.Toolbar.Bounds
	if !a.ShowToolbar || b.Empty() {
		a.Program = nil
		return
	}
	box := a.programBox()
	a.Program = core.NewImage(box.W, box.H)
	// 按缓存原点布局，让按钮、色板、弹出面板都落在小图里
	lx, ly := b.X-box.X, b.Y-box.Y
	a.Toolbar.Layout(lx, ly, a.View())
	a.Toolbar.Draw(a.Program, a.View(), a.Hover, a.TextR)
	a.Toolbar.Layout(b.X, b.Y, a.View())
	a.progX, a.progY = box.X, box.Y
	a.ProgVersion++
}

// ProgramImage 返回烤好的工具条位图（透明背景），供独立窗口上传。
func (a *App) ProgramImage() *core.Image { return a.Program }

// ToolbarBox 返回工具条整体包围盒（含投影透明边距）、面板矩形与弹出面板矩形，
// 供独立窗口摆位置、合成像素 alpha。没有选中区域时返回空。
func (a *App) ToolbarBox() (box, panel, popup core.Rect) {
	if !a.ShowToolbar || a.Toolbar.Bounds.Empty() {
		return core.Rect{}, core.Rect{}, core.Rect{}
	}
	box = a.programBox()
	panel = a.Toolbar.Bounds
	popup = a.Toolbar.PopupRect()
	return
}

// Commit 兼容旧调用：返回本次更新区域的包围盒。
func (a *App) Commit() core.Rect {
	rects := a.CommitRects()
	var u core.Rect
	for _, r := range rects {
		if u.Empty() {
			u = r
		} else {
			u = u.Union(r)
		}
	}
	return u
}

// CommitRects 只重绘脏区，返回本次真正更新过的多个矩形，供窗口逐块 BitBlt。
// 关键：保留独立矩形而不是合并包围盒，避免光标与工具条之间的大片空白被重绘。
func (a *App) CommitRects() []core.Rect {
	if a.Out == nil {
		return nil
	}
	done := enterPhase("Commit")
	defer done()
	a.ensureBase()
	if a.tbDirty {
		d := enterPhase("buildProgram")
		a.buildProgram()
		d()
	}
	if a.ppDirty {
		a.buildPopup()
	}
	rects := a.dirtyRects
	a.dirtyRects = nil
	if len(rects) == 0 {
		return nil
	}
	bounds := a.Out.Bounds()
	var out []core.Rect
	for _, r := range rects {
		r = r.Intersect(bounds)
		if r.Empty() {
			continue
		}
		a.paintRect(r)
		out = appendRectUnique(out, r)
	}
	// 新建的光标/放大镜可能在旧脏区之外，单独补一小块，保证首帧就出现在屏幕上。
	for _, extra := range []core.Rect{a.cursorBox, a.magBox, a.hudBox} {
		extra = extra.Intersect(bounds)
		if extra.Empty() {
			continue
		}
		a.paintRect(extra)
		out = appendRectUnique(out, extra)
	}
	a.Out.Clip = core.Rect{}
	return out
}

func appendRectUnique(list []core.Rect, r core.Rect) []core.Rect {
	if r.Empty() {
		return list
	}
	for _, old := range list {
		if old == r {
			return list
		}
	}
	return append(list, r)
}

// paintRect 绘制一个脏矩形内的底图、选区、标注层与叠加层。
func (a *App) paintRect(r core.Rect) {
	if r.Empty() {
		return
	}
	a.Out.Clip = r
	a.Out.CopyFrom(a.Base, r, r.X, r.Y)

	// 可见选区：拖动中是临时框，编辑模式是已确认的选区
	sr := a.Sel
	if a.Dragging {
		sr = normalizeRect(a.DragFrom, a.DragTo)
	}
	if !sr.Empty() {
		if s := r.Intersect(sr); !s.Empty() {
			a.Out.CopyFrom(a.Screen, s, s.X, s.Y)
			if a.Mode == ModeEdit && a.Layer != nil {
				if a.BasePatch != nil && a.BasePatch.Valid() {
					// 方形底色层在选区原图之上、笔触/网点之下；透明的像素直接跳过，
					// 所以只有用户手画的那些白方块会局部遮挡底图。
					a.composeBasePatch(s, sr)
				}
				if !a.layerEmpty {
					d := enterPhase("composeLayer")
					a.composeLayer(s, sr)
					d()
				} else {
					a.composeToneLayer(s, sr)
				}
			}
		}
		a.drawFrame(r, sr)
		a.drawSizeLabel(r, sr)
	}

	if a.ShowToolbar && a.Program != nil && !a.ToolbarOnSeparateWindow {
		a.blendProgram(r)
	}

	if a.Mode == ModeSelect {
		a.drawMagnifier(r)
		a.drawHUD(r)
	} else {
		a.drawHUD(r)
		a.drawMoveGuide(r)
		a.drawCursor(r)
	}
}

// composeBasePatch 把方形底色层压在底图之上、标注层和网点层之下。
// 它只处理 BasePatch 里真正画过白方块的像素，因此是局部遮挡，不是整选区铺底。
// 它不写入 Layer，也不进入液化快照，所以后续液化只推笔迹，不会推底色。
func (a *App) composeBasePatch(s core.Rect, sel core.Rect) {
	p := a.BasePatch
	out := a.Out
	if p == nil || !p.Valid() || out == nil {
		return
	}
	ox := s.X - sel.X
	oy := s.Y - sel.Y
	for y := 0; y < s.H; y++ {
		py := oy + y
		if py < 0 || py >= p.H {
			continue
		}
		dstRow := (s.Y+y)*out.W + s.X
		for x := 0; x < s.W; x++ {
			px := ox + x
			if px < 0 || px >= p.W {
				continue
			}
			sp := p.Pix[py*p.W+px]
			alpha := sp >> 24
			if alpha == 0 {
				continue
			}
			if alpha == 255 {
				out.Pix[dstRow+x] = 0xFFFFFFFF
				continue
			}
			dp := out.Pix[dstRow+x]
			inv := 255 - alpha
			rr := (uint32(0xFF)*alpha + uint32(dp>>16&0xFF)*inv) / 255
			gg := (uint32(0xFF)*alpha + uint32(dp>>8&0xFF)*inv) / 255
			bb := (uint32(0xFF)*alpha + uint32(dp&0xFF)*inv) / 255
			out.Pix[dstRow+x] = 0xFF000000 | rr<<16 | gg<<8 | bb
		}
	}
}

// composeLayer 把标注层与选区原图做一次整数 alpha 合成，只处理脏区内的像素。
func (a *App) composeLayer(s core.Rect, sel core.Rect) {
	out := a.Out
	ox := s.X - sel.X
	oy := s.Y - sel.Y
	for y := 0; y < s.H; y++ {
		ly := oy + y
		if ly < 0 || ly >= a.Layer.H {
			continue
		}
		src := ly*a.Layer.W + ox
		dstRow := (s.Y+y)*out.W + s.X
		for x := 0; x < s.W; x++ {
			sp := a.Layer.Pix[src+x]
			sa := sp >> 24
			if sa == 0 {
				continue
			}
			i := dstRow + x
			if sa == 255 {
				out.Pix[i] = sp
				continue
			}
			dp := out.Pix[i]
			inv := 255 - sa
			rr := (uint32(sp>>16&0xFF)*sa + uint32(dp>>16&0xFF)*inv) / 255
			gg := (uint32(sp>>8&0xFF)*sa + uint32(dp>>8&0xFF)*inv) / 255
			bb := (uint32(sp&0xFF)*sa + uint32(dp&0xFF)*inv) / 255
			out.Pix[i] = 0xFF000000 | rr<<16 | gg<<8 | bb
		}
	}
	// 网点层永远叠在标注层之上：网点是独立的网屏层，液化碰不到它，调参数也只重算它。
	a.composeToneLayer(s, sel)
}

// composeToneLayer 把网点层合成到输出上。
// 网点层的颜色是预乘的（A=255k、RGB=ink*k），所以按预乘 over 合成：
// out = src + dst*(1-a)，和当初网点直接画在标注层上的观感完全一致。
func (a *App) composeToneLayer(s core.Rect, sel core.Rect) {
	t := a.Tone
	if t == nil || !t.Valid() || t.W != sel.W || t.H != sel.H {
		return
	}
	out := a.Out
	ox := s.X - sel.X
	oy := s.Y - sel.Y
	for y := 0; y < s.H; y++ {
		ly := oy + y
		if ly < 0 || ly >= t.H {
			continue
		}
		src := ly*t.W + ox
		dstRow := (s.Y+y)*out.W + s.X
		for x := 0; x < s.W; x++ {
			sp := t.Pix[src+x]
			sa := sp >> 24
			if sa == 0 {
				continue
			}
			i := dstRow + x
			dp := out.Pix[i]
			inv := 255 - sa
			rr := uint32(sp>>16&0xFF) + (uint32(dp>>16&0xFF)*inv+127)/255
			gg := uint32(sp>>8&0xFF) + (uint32(dp>>8&0xFF)*inv+127)/255
			bb := uint32(sp&0xFF) + (uint32(dp&0xFF)*inv+127)/255
			if rr > 255 {
				rr = 255
			}
			if gg > 255 {
				gg = 255
			}
			if bb > 255 {
				bb = 255
			}
			out.Pix[i] = 0xFF000000 | rr<<16 | gg<<8 | bb
		}
	}
}

func (a *App) blendProgram(r core.Rect) {
	pr := core.Rect{X: a.progX, Y: a.progY, W: a.Program.W, H: a.Program.H}
	s := r.Intersect(pr)
	if s.Empty() {
		return
	}
	out := a.Out
	for y := 0; y < s.H; y++ {
		py := s.Y - a.progY + y
		src := py*a.Program.W + (s.X - a.progX)
		dstRow := (s.Y+y)*out.W + s.X
		for x := 0; x < s.W; x++ {
			sp := a.Program.Pix[src+x]
			sa := sp >> 24
			if sa == 0 {
				continue
			}
			i := dstRow + x
			if sa == 255 {
				out.Pix[i] = sp
				continue
			}
			dp := out.Pix[i]
			inv := 255 - sa
			rr := (uint32(sp>>16&0xFF)*sa + uint32(dp>>16&0xFF)*inv) / 255
			gg := (uint32(sp>>8&0xFF)*sa + uint32(dp>>8&0xFF)*inv) / 255
			bb := (uint32(sp&0xFF)*sa + uint32(dp&0xFF)*inv) / 255
			out.Pix[i] = 0xFF000000 | rr<<16 | gg<<8 | bb
		}
	}
}

// Render 一次性全量绘制，供自检和导出预览使用。
func (a *App) Render(dst *core.Image) {
	if !dst.Valid() {
		return
	}
	old := a.Out
	a.Out = dst
	a.ensureBase()
	a.tbDirty = true
	a.ppDirty = true
	a.dirtyRects = []core.Rect{dst.Bounds()}
	a.Commit()
	a.Out = old
}

func (a *App) drawFrame(r core.Rect, sel core.Rect) {
	if sel.Empty() {
		return
	}
	hit := core.Rect{X: sel.X - 3, Y: sel.Y - 3, W: sel.W + 6, H: sel.H + 6}
	if r.Intersect(hit).Empty() {
		return
	}
	s := a.Scale()
	c := core.RGB(58, 140, 255)
	a.Out.StrokeRoundRectF(core.FRect{float64(sel.X) + 0.5, float64(sel.Y) + 0.5, float64(sel.W) - 1, float64(sel.H) - 1}, 0, 1.5*s, c)
	hs := 3.5 * s
	for _, p := range []core.Pt{
		{float64(sel.X), float64(sel.Y)},
		{float64(sel.X + sel.W), float64(sel.Y)},
		{float64(sel.X), float64(sel.Y + sel.H)},
		{float64(sel.X + sel.W), float64(sel.Y + sel.H)},
	} {
		a.Out.FillCircle(p.X, p.Y, hs, c)
	}
}

func (a *App) drawSizeLabel(r core.Rect, sel core.Rect) {
	if a.TextR == nil || sel.Empty() {
		return
	}
	s := a.Scale()
	label := itoa(sel.W) + " × " + itoa(sel.H)
	key := label + "|" + itoa(int(12*s))
	var img *core.Image
	if a.labelKey == key && a.labelImg != nil {
		img = a.labelImg
	} else {
		img = a.TextR.Render(label, 12*s, true, core.RGB(255, 255, 255))
		a.labelKey, a.labelImg = key, img
	}
	if img == nil || !img.Valid() {
		return
	}
	pad := int(5 * s)
	x := sel.X
	y := sel.Y - img.H - pad*3
	if y < 4 {
		y = sel.Y + pad
	}
	box := core.Rect{X: x, Y: y, W: img.W + pad*2, H: img.H + pad*2}
	if r.Intersect(box).Empty() {
		return
	}
	a.Out.FillRoundRectF(core.FRect{float64(x), float64(y), float64(img.W + pad*2), float64(img.H + pad*2)}, 5*s,
		core.RGBA(20, 22, 26, 220))
	a.Out.Draw(img, x+pad, y+pad)
}

func (a *App) drawHUD(r core.Rect) {
	// 选框上方不再默认显示“拖拽选择…”的说明文字；这里只保留错误/状态提示。
	msg := a.Message
	if msg == "" || a.TextR == nil {
		return
	}
	s := a.Scale()
	key := msg + "|" + itoa(int(13*s))
	var img *core.Image
	if a.hudKey == key && a.hudImg != nil {
		img = a.hudImg
	} else {
		img = a.TextR.Render(msg, 13*s, false, core.RGB(230, 234, 240))
		a.hudKey, a.hudImg = key, img
	}
	if img == nil || !img.Valid() {
		return
	}
	x := (a.Out.W - img.W) / 2
	y := int(48 * s)
	pad := int(12 * s)
	a.hudBox = core.Rect{X: x - pad, Y: y - pad, W: img.W + pad*2, H: img.H + pad*2}
	if r.Intersect(a.hudBox).Empty() {
		return
	}
	a.Out.FillRoundRectF(core.FRect{float64(x - pad), float64(y - pad), float64(img.W + pad*2), float64(img.H + pad*2)}, 10*s,
		core.RGBA(18, 20, 24, 210))
	a.Out.Draw(img, x, y)
}

func (a *App) drawMagnifier(r core.Rect) {
	if a.Screen == nil || a.TextR == nil || a.Mode != ModeSelect {
		return
	}
	cx, cy := int(a.Cursor.X), int(a.Cursor.Y)
	if cx < 1 || cy < 1 || cx >= a.Screen.W-1 || cy >= a.Screen.H-1 {
		a.magBox = core.Rect{}
		return
	}
	s := a.Scale()
	size := int(96 * s)
	if size < 48 {
		size = 48
	}
	zoom := 8
	x := cx + int(20*s)
	y := cy + int(20*s)
	if x+size+8 > a.Out.W {
		x = cx - size - int(20*s)
	}
	if y+size+40 > a.Out.H {
		y = cy - size - int(30*s)
	}
	if x < 4 {
		x = 4
	}
	if y < 4 {
		y = 4
	}
	a.magBox = core.Rect{X: x - 4, Y: y - 4, W: size + 8, H: size + 44}
	half := size / 2
	dst := a.Out
	dst.FillRoundRectF(core.FRect{float64(x - 2), float64(y - 2), float64(size + 4), float64(size + 4)}, 8*s, core.RGBA(20, 22, 26, 235))
	// 采样循环必须自己裁到脏区，避免写到脏区之外
	bx0 := maxInt(x, r.X)
	bx1 := mini(x+size, r.Right())
	by0 := maxInt(y, r.Y)
	by1 := mini(y+size, r.Bottom())
	for py := by0; py < by1; py++ {
		for px := bx0; px < bx1; px++ {
			sx := cx + (px-x-half)/zoom
			sy := cy + (py-y-half)/zoom
			dst.Set(px, py, a.Screen.At(sx, sy))
		}
	}
	dst.StrokeRoundRectF(core.FRect{X: float64(x), Y: float64(y), W: float64(size), H: float64(size)}, 8*s, 1*s, core.RGBA(255, 255, 255, 60))
	tick := int(7 * s)
	dst.StrokeSegment(core.Pt{X: float64(x + half), Y: float64(y + half - tick)}, core.Pt{X: float64(x + half), Y: float64(y + half + tick)}, 1*s, core.RGB(58, 140, 255))
	dst.StrokeSegment(core.Pt{X: float64(x + half - tick), Y: float64(y + half)}, core.Pt{X: float64(x + half + tick), Y: float64(y + half)}, 1*s, core.RGB(58, 140, 255))
	if a.TextR != nil {
		c := a.Screen.At(cx, cy)
		label := "#" + hex2(c.R) + hex2(c.G) + hex2(c.B)
		img := a.TextR.Render(label, 11*s, false, core.RGB(220, 225, 232))
		dst.Draw(img, x+(size-img.W)/2, y+size+int(6*s))
	}
}

// drawMoveGuide 移动工具拖动时给一条参考线，松手后整层标注按该位移平移。
func (a *App) drawMoveGuide(r core.Rect) {
	if a.curItem == nil || a.curItem.Tool != core.ToolSelect {
		return
	}
	from := core.Pt{X: a.curItem.Start.X + float64(a.Sel.X), Y: a.curItem.Start.Y + float64(a.Sel.Y)}
	to := core.Pt{X: a.curItem.End.X + float64(a.Sel.X), Y: a.curItem.End.Y + float64(a.Sel.Y)}
	a.Out.StrokeSegment(from, to, 1.5*a.Scale(), core.RGB(58, 140, 255))
	a.Out.FillCircle(from.X, from.Y, 3*a.Scale(), core.RGB(58, 140, 255))
	if a.TextR != nil {
		dx := itoa(int(a.curItem.End.X - a.curItem.Start.X))
		dy := itoa(int(a.curItem.End.Y - a.curItem.Start.Y))
		img := a.TextR.Render("Δ "+dx+", "+dy, 11*a.Scale(), false, core.RGB(200, 220, 255))
		a.Out.Draw(img, int(to.X)+8, int(to.Y)-img.H)
	}
}

func (a *App) drawCursor(r core.Rect) {
	if !a.PenActive || a.Mode != ModeEdit || (!a.Tool.IsBrush() && a.Tool != core.ToolTone) {
		a.cursorBox = core.Rect{}
		return
	}
	if !a.Sel.Contains(int(a.Cursor.X), int(a.Cursor.Y)) {
		a.cursorBox = core.Rect{}
		return
	}
	rad := a.Width / 2
	switch {
	case a.Tool == core.ToolMix:
		// 混合画笔有独立笔径，预览必须按它算，否则光标圈和实际落笔对不上
		rad = a.MixWidth / 2
		if a.curItem != nil && a.curItem.Tool == core.ToolMix && a.stroke != nil && a.stroke.LastDiameter() > 0 {
			rad = a.stroke.LastDiameter() / 2
		} else if a.Pressure {
			rad = core.Preset(core.BrushMixer).SizeForPressure(a.LastPressure, a.MixWidth) / 2
		}
	case a.Tool == core.ToolTone:
		// 网点预览必须和落笔同源：笔画中用实际笔径，空闲时用网点直径 × 当前压力
		rad = a.ToneDiameter / 2
		if a.curItem != nil && a.curItem.Tool == core.ToolTone && a.toneLastW > 0 {
			rad = a.toneLastW / 2
		} else if a.Pressure {
			rad = core.Preset(core.BrushTone).SizeForPressure(a.LastPressure, a.ToneDiameter) / 2
		}
	case a.stroke != nil && a.stroke.LastDiameter() > 0:
		// 笔画中用真正盖章的直径，预览和落墨绝不会有第二套算法
		rad = a.stroke.LastDiameter() / 2
	case a.Pressure:
		rad = core.Preset(a.Tool.BrushKind()).SizeForPressure(a.LastPressure, a.Width) / 2
	}
	rad = maxF(rad, 3)
	a.cursorBox = core.Rect{
		X: int(a.Cursor.X - rad - 3), Y: int(a.Cursor.Y - rad - 3),
		W: int(rad*2) + 8, H: int(rad*2) + 8,
	}
	if a.Tool == core.ToolPen && a.BrushTip == 1 {
		// 三角笔头的光标也按三角画，不然圈和落笔形状对不上。
		pts := core.TipTrianglePoints(a.Cursor, rad)
		a.Out.StrokePolyline(pts, 1, core.RGBA(255, 255, 255, 190))
		big := core.TipTrianglePoints(a.Cursor, rad+1)
		a.Out.StrokePolyline(big, 1, core.RGBA(0, 0, 0, 90))
		return
	}
	a.Out.StrokeCircle(a.Cursor.X, a.Cursor.Y, rad, 1, core.RGBA(255, 255, 255, 190))
	a.Out.StrokeCircle(a.Cursor.X, a.Cursor.Y, rad+1, 1, core.RGBA(0, 0, 0, 90))
}

func hex2(v uint8) string {
	const h = "0123456789ABCDEF"
	return string([]byte{h[v>>4], h[v&0xF]})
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

func normalizeRect(a, b core.Pt) core.Rect {
	return core.FRect{
		X: minF(a.X, b.X),
		Y: minF(a.Y, b.Y),
		W: absF(a.X - b.X),
		H: absF(a.Y - b.Y),
	}.ToRect()
}

func absF(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
func minF(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}
func maxF(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
func clampF(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
func clampInt(v, lo, hi int) int {
	if hi < lo {
		hi = lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
