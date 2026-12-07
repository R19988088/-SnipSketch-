package core

import "math"

// 标注模型与渲染。坐标统一使用"标注层坐标"，即相对选区左上角。

type Tool int

const (
	ToolSelect Tool = iota
	ToolRect
	ToolEllipse
	ToolArrow
	ToolPen
	// ToolMix 是混合画笔（SAI 混色笔）：每一印章先读笔下方画布平均色，
	// 按"混色 / 稀释 / 持久"三个参数把颜料和画布搅在一起再落笔。
	// 它和普通画笔（ToolPen）是两个独立工具，参数也各自独立。
	ToolMix
	ToolPencil
	ToolMarker
	ToolAirbrush
	ToolWatercolor
	ToolFineliner
	ToolText
	ToolHighlight
	ToolMosaic
	ToolNumber
	ToolEraser
	ToolBucket
	ToolLiquify
	ToolTone
	// ToolBase 是方形底色：拖出一个实心白色矩形，局部遮挡底图。
	// 它不进液化场，只画在独立的底色层上。
	ToolBase
	toolCount
)

func (t Tool) IsBrush() bool {
	switch t {
	case ToolPen, ToolMix, ToolPencil, ToolAirbrush, ToolMarker, ToolWatercolor, ToolFineliner:
		return true
	}
	return false
}

func (t Tool) BrushKind() BrushKind {
	switch t {
	case ToolMix:
		return BrushMixer
	case ToolPencil:
		return BrushPencil
	case ToolAirbrush:
		return BrushAirbrush
	case ToolMarker:
		return BrushMarker
	case ToolWatercolor:
		return BrushWatercolor
	case ToolFineliner:
		return BrushFineliner
	default:
		return BrushInk
	}
}

func (t Tool) NeedsDrag() bool {
	switch t {
	case ToolRect, ToolEllipse, ToolArrow, ToolHighlight, ToolMosaic, ToolText, ToolBase:
		return true
	}
	return false
}

func (t Tool) IsPath() bool { return t.IsBrush() || t == ToolEraser }

func (t Tool) Name() string {
	switch t {
	case ToolSelect:
		return "移动"
	case ToolRect:
		return "矩形"
	case ToolEllipse:
		return "椭圆"
	case ToolArrow:
		return "箭头"
	case ToolPen:
		return "画笔"
	case ToolMix:
		return "混合画笔"
	case ToolPencil:
		return "铅笔"
	case ToolAirbrush:
		return "喷枪"
	case ToolMarker:
		return "马克笔"
	case ToolWatercolor:
		return "水彩"
	case ToolFineliner:
		return "针管笔"
	case ToolText:
		return "文字"
	case ToolHighlight:
		return "高亮"
	case ToolMosaic:
		return "马赛克"
	case ToolNumber:
		return "序号"
	case ToolEraser:
		return "橡皮"
	case ToolBucket:
		return "填充"
	case ToolLiquify:
		return "液化"
	case ToolTone:
		return "网点"
	case ToolBase:
		return "方形底色"
	}
	return "?"
}

// Shortcut 返回工具的键位元数据。实际键盘只响应 B/E/L/P 四个：
// 画笔 B / 橡皮 E / 液化 L / 网点 P；椭圆是 O（不是 E），但不在工具条上。
func (t Tool) Shortcut() byte {
	switch t {
	case ToolSelect:
		return 'V'
	case ToolRect:
		return 'R'
	case ToolEllipse:
		return 'O'
	case ToolArrow:
		return 'A'
	case ToolPen:
		return 'B'
	case ToolMix:
		return 'J'
	case ToolPencil:
		return 'D'
	case ToolAirbrush:
		return 'S'
	case ToolMarker:
		return 'M'
	case ToolWatercolor:
		return 'W'
	case ToolFineliner:
		return 'F'
	case ToolText:
		return 'T'
	case ToolHighlight:
		return 'H'
	case ToolMosaic:
		return 'K'
	case ToolNumber:
		return 'N'
	case ToolEraser:
		return 'E'
	case ToolBucket:
		return 'G'
	case ToolLiquify:
		return 'L'
	case ToolTone:
		return 'P'
	case ToolBase:
		return 'U'
	}
	return 0
}

// 工具条上的排列顺序，对齐 picSSS 画布工具条：
// 移动 / 橡皮 / 画笔 / 混合画笔 / 铅笔 / 网点 / 填充 / 液化。
// 混合画笔紧跟普通画笔，两者参数各自独立（picSSS 只有普通画笔，混合画笔是后加的）。
var ToolOrder = []Tool{
	ToolSelect, ToolEraser, ToolPen, ToolMix, ToolPencil, ToolTone, ToolBucket, ToolLiquify,
}

// Item 是一条标注。
type Item struct {
	Tool     Tool
	Start    Pt
	End      Pt
	Points   []Pt
	Widths   []float64
	Color    Color
	Width    float64
	Text     string
	FontSize float64
	Number   int
	Brush    BrushKind
	Seed     uint32
	// Opacity 是笔画整体不透明度（0..1），重绘时按它压 alpha。
	Opacity float64
	// Box 记录填充这类"没有几何范围"的图元实际改动区域。
	Box Rect
	// ToneScale 是网点笔的网屏周期（0.1..8），默认 1。
	ToneScale float64
	// ToneDensity / ToneAngle 是网点的密度与角度；ToneSet 为真时三者都按记录值重放。
	ToneDensity float64
	ToneAngle   float64
	ToneSet     bool
	// LiqHardness / LiqStrength 是液化笔的硬度与强度；LiqSet 为真时按记录值重放。
	LiqHardness float64
	LiqStrength float64
	LiqSet      bool
	// LiqMode 是液化模式：0 推动 / 1 膨胀 / 2 收缩。
	LiqMode int
	// TonePattern 是网屏图样（1..6），ToneSet 为真时按记录值重放。
	TonePattern int
	// BucketTol 是油漆桶容差；BucketSet 为真时按记录值重放。
	BucketTol float64
	BucketSet bool
	// Block 是马赛克块边长（px）；<=0 时退回到 Width。
	Block int
	// MixBlend / MixDilution / MixPersist 是混合画笔的三个混色参数（0..1）；
	// MixSet 为真时按记录值重放，否则用默认值。
	MixBlend    float64
	MixDilution float64
	MixPersist  float64
	MixSet      bool
	// Wet 为真时普通画笔记的是湿笔（和混合画笔同一条落章链路，只是不混色），
	// 重放走 WetReplay；false 是旧遮罩链路。
	Wet bool
	// Tip 是基础画笔的笔头形状：0 圆形（默认）/ 1 三角。
	Tip int
	// Pressures 记录混合画笔每个节点的压感：混色按压力缩放，重放必须用同一组压力，
	// 否则撤销重绘时同一笔的颜色会跑偏。
	Pressures []float64

	// Seq 是网点 Item 的稳定编号（撤销/擦除后下标会变，编号不会）。
	Seq uint64
	// ToneWarp 记录这支液化把哪些网点推到了哪里：网点是独立层、按几何重算，
	// 所以"液化网点"改的是几何而不是采样像素——推完仍然是一张网屏，调密度还能无损重算。
	ToneWarp []ToneWarpEntry
}

// ToneWarpEntry 是一支液化对某个网点 Item 的几何映射（按 Seq 定位，不受下标变化影响）。
type ToneWarpEntry struct {
	Seq    uint64
	Points []Pt
}

// Alpha 返回 Item 的合成 alpha：未设置 Opacity（0）时按不透明处理。
func (it *Item) Alpha() uint8 {
	op := it.Opacity
	if op <= 0 {
		op = 1
	}
	if op > 1 {
		op = 1
	}
	return uint8(float64(it.Color.A) * op)
}

func (it *Item) Translate(dx, dy float64) {
	it.Start = it.Start.Add(Pt{dx, dy})
	it.End = it.End.Add(Pt{dx, dy})
	for i := range it.Points {
		it.Points[i] = it.Points[i].Add(Pt{dx, dy})
	}
	// 液化的几何映射是绝对坐标，移动工具平移标注时网点要跟着走，
	// 否则网点会在下一次重算时弹回原位。
	for i := range it.ToneWarp {
		for j := range it.ToneWarp[i].Points {
			it.ToneWarp[i].Points[j] = it.ToneWarp[i].Points[j].Add(Pt{dx, dy})
		}
	}
	it.Box = it.Box.Add(int(math.Round(dx)), int(math.Round(dy)), 0, 0)
}

// ToneBounds 按几何算一条网点 Item 的包围盒（点 + 最大笔径），
// 不依赖缓存的 Box：网点被液化映射过之后 Box 会过期，靠它重算。
func ToneBounds(it *Item) Rect {
	if len(it.Points) == 0 {
		return Rect{}
	}
	maxW := it.Width
	for _, w := range it.Widths {
		if w > maxW {
			maxW = w
		}
	}
	if maxW < 1 {
		maxW = 1
	}
	return BoundsOf(it.Points, maxW/2+3).ToRect()
}

// ItemToneProfile 取一条网点 Item 自己的网屏参数（密度/角度/大小/图样）。
func ItemToneProfile(it *Item) ToneProfile {
	prof := DefaultToneProfile()
	if it.ToneSet {
		prof.Scale = it.ToneScale
		prof.Density = it.ToneDensity
		prof.Angle = it.ToneAngle
		if it.TonePattern > 0 {
			prof.Pattern = it.TonePattern
		}
	} else if it.ToneScale > 0 {
		prof.Scale = it.ToneScale
	}
	return prof
}

// TextRenderer 由平台层提供（Windows 用 GDI 渲染，保证中文与系统字体一致）。
type TextRenderer interface {
	Measure(text string, size float64, bold bool) (w, h int)
	Render(text string, size float64, bold bool, c Color) *Image
}

// Render 把一条标注画到 layer 上。src 是选区原始截图，供马赛克取样。
func RenderItem(it *Item, layer *Image, src *Image, txt TextRenderer) {
	if layer == nil {
		return
	}
	switch it.Tool {
	case ToolRect:
		r := rectFrom(it.Start, it.End)
		if r.W < 1 || r.H < 1 {
			return
		}
		layer.StrokeRoundRectF(toFRect(r), 0, maxF(1, it.Width), it.Color)
	case ToolBase:
		// 方形底色是实心白块：用 Item 自己的 Opacity 直接决定 alpha，
		// 不能用 Item.Alpha() 的“0 表示不透明”约定，否则透明度 0 会变成全白。
		r := rectFrom(it.Start, it.End)
		if r.W < 1 || r.H < 1 {
			return
		}
		op := it.Opacity
		if op < 0 {
			op = 0
		}
		if op > 1 {
			op = 1
		}
		a := uint8(float64(it.Color.A)*op + 0.5)
		if a == 0 {
			return
		}
		layer.FillRectF(toFRect(r), it.Color.WithAlpha(a))
	case ToolEllipse:
		r := rectFrom(it.Start, it.End)
		if r.W < 1 || r.H < 1 {
			return
		}
		layer.StrokeEllipse(toFRect(r), maxF(1, it.Width), it.Color)
	case ToolArrow:
		drawArrow(layer, it.Start, it.End, maxF(1, it.Width), it.Color)
	case ToolPen, ToolPencil, ToolAirbrush, ToolMarker, ToolWatercolor, ToolFineliner:
		if it.Tool == ToolPen && it.Wet {
			it.Box = WetReplay(layer, it)
		} else {
			RenderStrokeItem(layer, it)
		}
	case ToolMix:
		it.Box = MixReplay(layer, it)
	case ToolTone:
		prof := ItemToneProfile(it)
		it.Box = ToneApply(layer, it.Points, it.Widths, prof, it.Color)
	case ToolHighlight:
		r := rectFrom(it.Start, it.End)
		if r.W < 1 || r.H < 1 {
			return
		}
		layer.FillRoundRectF(toFRect(r), 2, it.Color.WithAlpha(96))
		layer.StrokeRoundRectF(toFRect(r), 2, 1, it.Color.WithAlpha(140))
	case ToolMosaic:
		drawMosaic(layer, src, it)
	case ToolBucket:
		tol := 0.06
		if it.BucketSet && it.BucketTol > 0 {
			tol = it.BucketTol
		}
		it.Box = BucketFill(layer, int(it.Start.X), int(it.Start.Y), it.Color, tol)
	case ToolLiquify:
		it.Box = LiquifyReplay(layer, it)
	case ToolText:
		drawText(layer, it, txt)
	case ToolNumber:
		drawNumber(layer, it, txt)
	}
}

// ItemBounds 返回图元的包围盒（含线宽余量），用于局部重绘与脏区计算。
func ItemBounds(it *Item, txt TextRenderer) Rect {
	switch it.Tool {
	case ToolRect, ToolEllipse, ToolHighlight, ToolMosaic, ToolBase:
		return normalizeRect(it.Start, it.End).Expand(int(it.Width) + 4)
	case ToolPen, ToolMix, ToolPencil, ToolAirbrush, ToolMarker, ToolWatercolor, ToolFineliner:
		// 画笔没有 Box，必须按几何算。返回空矩形会让局部重放直接跳过这条笔，
		// 结果就是"调一下网点密度，别的笔迹被清掉"。
		if len(it.Points) == 0 {
			return Rect{}
		}
		maxW := it.Width
		for _, w := range it.Widths {
			if w > maxW {
				maxW = w
			}
		}
		if maxW < 1 {
			maxW = 1
		}
		return BoundsOf(it.Points, maxW*1.6+4).ToRect()
	case ToolBucket:
		return it.Box.Expand(1)
	case ToolTone:
		return it.Box.Expand(2)
	case ToolLiquify:
		return it.Box.Expand(2)
	case ToolArrow:
		return normalizeRect(it.Start, it.End).Expand(int(it.Width*4) + 10)
	case ToolNumber:
		size := it.FontSize
		if size <= 0 {
			size = 20
		}
		rad := maxF(12, size*0.9) + 3
		return Rect{
			X: int(it.Start.X - rad), Y: int(it.Start.Y - rad),
			W: int(rad * 2), H: int(rad * 2),
		}
	case ToolText:
		if txt == nil || it.Text == "" {
			return Rect{}
		}
		w, h := txt.Measure(it.Text, it.FontSize, false)
		return Rect{X: int(it.Start.X) - 6, Y: int(it.Start.Y) - 6, W: w + 12, H: h + 12}
	}
	return Rect{}
}

func normalizeRect(a, b Pt) Rect {
	return Rect{
		X: int(floor(minF(a.X, b.X))),
		Y: int(floor(minF(a.Y, b.Y))),
		W: int(ceil(abs(a.X - b.X))),
		H: int(ceil(abs(a.Y - b.Y))),
	}
}

func rectFrom(a, b Pt) FRect {
	x0 := minF(a.X, b.X)
	y0 := minF(a.Y, b.Y)
	return FRect{x0, y0, abs(a.X - b.X), abs(a.Y - b.Y)}
}

func toFRect(r FRect) FRect { return r }

// drawArrow 复刻 SnapClick ArrowDrawHelper 的几何：30° 张角、头长 4 倍线宽（最小 12）。
func drawArrow(im *Image, start, end Pt, w float64, c Color) {
	d := end.Sub(start)
	length := sqrt(d.X*d.X + d.Y*d.Y)
	if length < 1 {
		return
	}
	ux, uy := d.X/length, d.Y/length
	head := maxF(12, w*4)
	if head > length {
		head = length
	}
	angle := 0.5235987755982988 // π/6
	lineEnd := Pt{end.X - ux*head*0.8, end.Y - uy*head*0.8}
	im.StrokeSegment(start, lineEnd, w, c)
	p1 := Pt{end.X - head*(ux*cosA(angle)-uy*sinA(angle)), end.Y - head*(ux*sinA(angle)+uy*cosA(angle))}
	p2 := Pt{end.X - head*(ux*cosA(angle)+uy*sinA(angle)), end.Y - head*(-ux*sinA(angle)+uy*cosA(angle))}
	im.FillPolygon([]Pt{end, p1, p2}, c)
}

func cosA(v float64) float64 { return cos(v) }
func sinA(v float64) float64 { return sin(v) }

// RenderStrokeItem 把一条已完成的笔画重绘到图层：先累积到遮罩，再一次性合成。
func RenderStrokeItem(layer *Image, it *Item) {
	if len(it.Points) == 0 {
		return
	}
	pad := it.Width*1.6 + 4
	b := BoundsOf(it.Points, pad).ToRect()
	b = b.Intersect(Rect{0, 0, layer.W, layer.H})
	if b.Empty() {
		return
	}
	mask := NewMask(b.W, b.H)
	s := NewStroke(mask, nil, b.X, b.Y, it.Brush, it.Color, it.Width, PressureSettings{Enabled: false}, it.Seed)
	s.PressureOn = false
	origin := Pt{float64(b.X), float64(b.Y)}
	for i, p := range it.Points {
		w := it.Width
		if i < len(it.Widths) {
			w = it.Widths[i]
		}
		if i == 0 {
			s.StampDot(p.Sub(origin), w)
			continue
		}
		prev := it.Points[i-1]
		prevW := it.Width
		if i-1 < len(it.Widths) {
			prevW = it.Widths[i-1]
		}
		s.StampLine(prev.Sub(origin), p.Sub(origin), prevW, w)
	}
	CompositeMask(layer, mask, b.X, b.Y, it.Color.WithAlpha(it.Alpha()))
}

// StampDot 在一点上盖一个标称宽度为 w 的章。
func (s *Stroke) StampDot(p Pt, w float64) {
	r := w / 2
	flow := s.Preset.Flow
	if s.Preset.Kind == BrushAirbrush {
		flow = s.Preset.Flow
	}
	s.stampCover(p.X, p.Y, r, flow)
}

// StampLine 沿 a→b 按间距插值盖章，a、b 的标称宽度可不同。
func (s *Stroke) StampLine(a, b Pt, wa, wb float64) {
	dist := a.Dist(b)
	step := maxF(0.8, maxF(wa, wb)*s.Preset.Spacing)
	n := int(ceil(dist / step))
	if n < 1 {
		n = 1
	}
	for i := 1; i <= n; i++ {
		t := float64(i) / float64(n)
		p := Pt{lerp(a.X, b.X, t), lerp(a.Y, b.Y, t)}
		w := lerp(wa, wb, t)
		s.stampCover(p.X, p.Y, w/2, s.Preset.Flow)
	}
}

// SetBaseWidth 允许逐点指定标称宽度（用于保存逐点线宽）。
func (s *Stroke) SetBaseWidth(w float64) {
	if w > 0 {
		s.BaseWidth = w
	}
}

// StampRaw 直接盖章，不经过稳定器，供重绘时复现已完成的笔画。
func (s *Stroke) StampRaw(p Pt, pressure float64) {
	r := s.BaseWidth / 2
	if s.PressureOn {
		r = s.Preset.SizeForPressure(pressure, s.BaseWidth) / 2
	}
	flow := s.Preset.FlowForPressure(pressure)
	s.stampCover(p.X, p.Y, r, flow)
}

// stampCover 只写遮罩的盖章（重绘用）。
func (s *Stroke) stampCover(cx, cy, r, flow float64) {
	if r < 0.25 {
		return
	}
	hard := clampF(s.Preset.Hardness, 0, 1)
	soft := r*(1-hard) + 0.5
	x0 := maxInt(0, int(floor(cx-r-1)))
	y0 := maxInt(0, int(floor(cy-r-1)))
	x1 := mini(s.Mask.W, int(ceil(cx+r+1)))
	y1 := mini(s.Mask.H, int(ceil(cy+r+1)))
	for y := y0; y < y1; y++ {
		dy := float64(y) + 0.5 - cy
		for x := x0; x < x1; x++ {
			dx := float64(x) + 0.5 - cx
			d := sqrt(dx*dx + dy*dy)
			if d >= r+1 {
				continue
			}
			cov := clampF((r-d)/soft, 0, 1) * flow
			if s.Preset.Grain > 0 {
				g := hash01(x+y*7919, y, s.Seed)
				cov *= 1 - s.Preset.Grain*(1-g)*0.9
			}
			ci := y*s.Mask.W + x
			old := s.Mask.Cov[ci]
			var nv float64
			if s.Preset.Accum {
				nv = float64(old) + (255-float64(old))*cov
			} else {
				nv = maxF(float64(old), cov*255)
			}
			nv8 := uint8(clampF(nv, 0, 255))
			if nv8 > old {
				s.Mask.Cov[ci] = nv8
			}
		}
	}
}

// CompositeMask 把遮罩按颜色一次性合成到目标图像（src-over，不重复加深）。
func CompositeMask(dst *Image, mask *Mask, offsetX, offsetY int, c Color) {
	if dst == nil || mask == nil || c.A == 0 {
		return
	}
	for y := 0; y < mask.H; y++ {
		row := mask.Cov[y*mask.W : (y+1)*mask.W]
		for x, v := range row {
			if v == 0 {
				continue
			}
			dst.BlendCoverage(x+offsetX, y+offsetY, c, v)
		}
	}
}

// drawMosaic 用源截图的块状像素化覆盖目标区域。
func drawMosaic(layer, src *Image, it *Item) {
	r := rectFrom(it.Start, it.End).ToRect()
	r = r.Intersect(Rect{0, 0, layer.W, layer.H})
	if r.Empty() || src == nil || src.W != layer.W || src.H != layer.H {
		return
	}
	block := it.Block
	if block <= 0 {
		block = int(round(it.Width))
	}
	block = maxInt(3, block)
	for by := r.Y; by < r.Bottom(); by += block {
		for bx := r.X; bx < r.Right(); bx += block {
			bw := mini(block, r.Right()-bx)
			bh := mini(block, r.Bottom()-by)
			var sr, sg, sb, n uint32
			for y := by; y < by+bh; y++ {
				for x := bx; x < bx+bw; x++ {
					p := src.Pix[y*src.W+x]
					sr += uint32(p>>16) & 0xFF
					sg += uint32(p>>8) & 0xFF
					sb += uint32(p) & 0xFF
					n++
				}
			}
			if n == 0 {
				continue
			}
			c := RGB(uint8(sr/n), uint8(sg/n), uint8(sb/n))
			layer.FillRectF(FRect{float64(bx), float64(by), float64(bw), float64(bh)}, c)
		}
	}
}

func drawText(layer *Image, it *Item, txt TextRenderer) {
	if txt == nil || it.Text == "" {
		return
	}
	size := it.FontSize
	if size <= 0 {
		size = 18
	}
	img := txt.Render(it.Text, size, false, it.Color)
	if !img.Valid() {
		return
	}
	x := iround(it.Start.X)
	y := iround(it.Start.Y) - img.H
	layer.Draw(img, x, y)
}

// drawNumber 是标准的 123 序号徽章：实心圆 + 白色数字，半径随字号走。
// 几何对齐 SnapClick 的 drawNumber：radius = max(12, fontSize*0.9)，数字字号 fontSize*0.8。
func drawNumber(layer *Image, it *Item, txt TextRenderer) {
	size := it.FontSize
	if size <= 0 {
		size = 20
	}
	radius := maxF(12, size*0.9)
	c := it.Start
	layer.FillCircle(c.X, c.Y, radius, it.Color)
	// 亮色徽章压一圈暗边，保证在任何截图上都有轮廓。
	if it.Color.IsLight() {
		layer.StrokeCircle(c.X, c.Y, radius, 1, RGBA(0, 0, 0, 90))
	} else {
		layer.StrokeCircle(c.X, c.Y, radius-0.5, 1, RGBA(255, 255, 255, 30))
	}
	label := itoa(it.Number)
	if txt != nil {
		img := txt.Render(label, size*0.8, true, RGB(255, 255, 255))
		if img.Valid() {
			// GDI 文本高度含行距，往上补 10% 让数字在圆内视觉居中
			layer.Draw(img, iround(c.X)-img.W/2, iround(c.Y)-img.H/2+iround(size*0.1))
			return
		}
	}
	// 没有文字渲染器时，用几何笔画画出数字，保证降级路径也能看清。
	fallbackDigits(layer, label, c, radius)
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [12]byte
	i := len(buf)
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

func fallbackDigits(layer *Image, s string, c Pt, radius float64) {
	w := radius * 0.52
	h := radius * 0.82
	x := c.X - float64(len(s))*w*0.62
	for _, ch := range s {
		segments := digitSegments(ch)
		th := maxF(1.4, radius*0.11)
		for _, seg := range segments {
			a := Pt{x + seg[0]*w, c.Y - h + seg[1]*h*2}
			b := Pt{x + seg[2]*w, c.Y - h + seg[3]*h*2}
			layer.StrokeSegment(a, b, th, RGB(255, 255, 255))
		}
		x += w*1.24 + w*0.4
	}
}

// digitSegments 返回 0-9 的七段式线段（归一化 0..1 起点/终点）。
func digitSegments(ch rune) [][4]float64 {
	// 段：a 上横, b 右上竖, c 右下竖, d 下横, e 左下竖, f 左上竖, g 中横
	switch ch {
	case '0':
		return [][4]float64{{0, 0, 1, 0}, {1, 0, 1, 1}, {1, 1, 0, 1}, {0, 1, 0, 0}}
	case '1':
		return [][4]float64{{0.55, 0, 1, 0}, {0.82, 0, 0.82, 1}, {0.5, 1, 1, 1}}
	case '2':
		return [][4]float64{{0, 0, 1, 0}, {1, 0, 1, 0.5}, {1, 0.5, 0, 0.5}, {0, 0.5, 0, 1}, {0, 1, 1, 1}}
	case '3':
		return [][4]float64{{0, 0, 1, 0}, {1, 0, 1, 1}, {1, 1, 0, 1}, {0.55, 0.5, 1, 0.5}}
	case '4':
		return [][4]float64{{0, 0, 0, 0.5}, {0, 0.5, 1, 0.5}, {1, 0, 1, 1}}
	case '5':
		return [][4]float64{{1, 0, 0, 0}, {0, 0, 0, 0.5}, {0, 0.5, 1, 0.5}, {1, 0.5, 1, 1}, {1, 1, 0, 1}}
	case '6':
		return [][4]float64{{1, 0, 0, 0}, {0, 0, 0, 1}, {0, 1, 1, 1}, {1, 1, 1, 0.5}, {1, 0.5, 0, 0.5}}
	case '7':
		return [][4]float64{{0, 0, 1, 0}, {1, 0, 0.55, 1}}
	case '8':
		return [][4]float64{{0, 0, 1, 0}, {1, 0, 1, 1}, {1, 1, 0, 1}, {0, 1, 0, 0}, {0, 0.5, 1, 0.5}}
	case '9':
		return [][4]float64{{1, 0.5, 0, 0.5}, {0, 0.5, 0, 0}, {0, 0, 1, 0}, {1, 0, 1, 1}, {1, 1, 0, 1}}
	}
	return nil
}

// HitItem 判断点是否落在某条标注上（橡皮与选择用）。
func HitItem(it *Item, p Pt, tolerance float64) bool {
	switch it.Tool {
	case ToolRect, ToolEllipse, ToolHighlight, ToolMosaic, ToolBase:
		r := rectFrom(it.Start, it.End)
		return p.X >= r.X-tolerance && p.Y >= r.Y-tolerance &&
			p.X <= r.Right()+tolerance && p.Y <= r.Bottom()+tolerance
	case ToolArrow:
		return distToSegment(p, it.Start, it.End) <= it.Width/2+tolerance
	case ToolText:
		return abs(p.X-it.Start.X) < 80+tolerance && abs(p.Y-it.Start.Y) < 30+tolerance
	case ToolNumber:
		return p.Dist(it.Start) <= maxF(12, it.FontSize*0.9)+tolerance
	case ToolPen, ToolMix, ToolPencil, ToolAirbrush, ToolMarker, ToolWatercolor, ToolFineliner:
		for i := 1; i < len(it.Points); i++ {
			if distToSegment(p, it.Points[i-1], it.Points[i]) <= it.Width/2+tolerance {
				return true
			}
		}
		if len(it.Points) == 1 {
			return p.Dist(it.Points[0]) <= it.Width/2+tolerance
		}
	}
	return false
}

func distToSegment(p, a, b Pt) float64 {
	dx, dy := b.X-a.X, b.Y-a.Y
	l2 := dx*dx + dy*dy
	if l2 == 0 {
		return p.Dist(a)
	}
	t := clampF(((p.X-a.X)*dx+(p.Y-a.Y)*dy)/l2, 0, 1)
	return p.Dist(Pt{a.X + dx*t, a.Y + dy*t})
}
