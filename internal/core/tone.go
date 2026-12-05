package core

// 网点：对齐 picSSS 的 tone 语义——不是"画一串点"，而是把笔迹经过的内容转成半调网屏。
// 参考 gpu_tiled_canvas.wgsl 的 tone_pattern / tone_fragment：
//   period = max(2, 12*scale)，按 angle 旋转，cell 哈希做 jitter，
//   dot_radius = 0.04+density*0.004，line_width = 0.02+density*0.0014，
//   最终 ink = 笔迹覆盖率 * pattern，像素 RGB 乘 (1-ink)、alpha 取 ink+a*(1-ink)。

type ToneProfile struct {
	Density float64 // 1..100，点越大越密
	Angle   float64 // 0..180 度
	Scale   float64 // 0.1..8，周期 = 12*scale
	Jitter  float64 // 0..100
	Pattern int     // 1..6，对应 picSSS 的六种网屏
}

// TonePresets 是工具条上六个网屏缩略图对应的参数，顺序与 picSSS 的 DEFAULT_TONE_PROFILES 一致。
var TonePresets = []ToneProfile{
	{Density: 25, Angle: 45, Scale: 1, Pattern: 1},
	{Density: 60, Angle: 45, Scale: 1, Pattern: 2},
	{Density: 45, Angle: 0, Scale: 1, Pattern: 3},
	{Density: 35, Angle: 0, Scale: 1, Pattern: 4},
	{Density: 35, Angle: 45, Scale: 1, Pattern: 5},
	{Density: 35, Angle: 45, Scale: 1, Pattern: 6},
}

func DefaultToneProfile() ToneProfile {
	// picSSS 的六种网屏里，60 密度对应"密点"，标注场景最实用。
	return ToneProfile{Density: 60, Angle: 45, Scale: 1, Jitter: 0, Pattern: 2}
}

func (p ToneProfile) clamped() ToneProfile {
	return ToneProfile{
		Density: clampF(p.Density, 1, 100),
		Angle:   clampF(p.Angle, 0, 180),
		Scale:   clampF(p.Scale, 0.1, 8),
		Jitter:  clampF(p.Jitter, 0, 100),
	}
}

// tonePattern 返回某个屏幕坐标处的网屏值（0..1），pattern 取 1..6。
func tonePattern(pattern int, x, y float64, p ToneProfile) float64 {
	return newToneSampler(p).at(x, y)
}

// toneSampler 把 profile 的 clamp / cos / sin / 周期预先算好。
// applyToneCover 每个像素都会取一次网屏值，旧实现每像素重新 clamp、算 cos/sin，
// 4K 液化预览时这里就是最大热点。所有参数对一张图是常量，预计算一次即可。
type toneSampler struct {
	pattern   int
	density   float64
	scale     float64
	jitter    float64
	cosine    float64
	sine      float64
	period    float64
	dotRadius float64
	lineWidth float64
	aa        float64
}

func newToneSampler(p ToneProfile) toneSampler {
	p = p.clamped()
	pattern := p.Pattern
	if pattern < 1 || pattern > 6 {
		pattern = 1
	}
	angle := p.Angle * 0.01745329252
	return toneSampler{
		pattern:   pattern,
		density:   p.Density,
		scale:     p.Scale,
		jitter:    p.Jitter * 0.0045,
		cosine:    cos(angle),
		sine:      sin(angle),
		period:    maxF(2, 12*p.Scale),
		dotRadius: 0.04 + p.Density*0.004,
		lineWidth: 0.02 + p.Density*0.0014,
		aa:        1.0 / maxF(2, 12*p.Scale),
	}
}

func (s toneSampler) at(x, y float64) float64 {
	rx := x*s.cosine + y*s.sine
	ry := -x*s.sine + y*s.cosine

	jx, jy := rx, ry
	if s.jitter != 0 {
		cellX := floor(rx / s.period)
		cellY := floor(ry / s.period)
		offX := (hashUnit(cellX, cellY, 91)*2 - 1) * s.jitter
		offY := (hashUnit(cellX, cellY, 131)*2 - 1) * s.jitter
		jx = rx - offX*s.period
		jy = ry - offY*s.period
	}

	localX := frac(jx/s.period) - 0.5
	localY := frac(jy/s.period) - 0.5
	ax := localX
	if ax < 0 {
		ax = -ax
	}
	ay := localY
	if ay < 0 {
		ay = -ay
	}

	switch s.pattern {
	case 3:
		// 砂点：把格子再细分，随机撒点，密度越高点越粗
		return specklePattern(jx, jy, s.scale, s.density)
	case 4, 5:
		return 1 - smoothstep(s.lineWidth-s.aa, s.lineWidth+s.aa, ay)
	case 6:
		lineA := 1 - smoothstep(s.lineWidth-s.aa, s.lineWidth+s.aa, ay)
		lineB := 1 - smoothstep(s.lineWidth-s.aa, s.lineWidth+s.aa, ax)
		if lineB > lineA {
			return lineB
		}
		return lineA
	default:
		return 1 - smoothstep(s.dotRadius-s.aa, s.dotRadius+s.aa, sqrt(localX*localX+localY*localY))
	}
}

// specklePattern 近似 shader 里的砂点：小格子里按哈希撒椭圆点。
func specklePattern(x, y, scale, density float64) float64 {
	cell := maxF(1.5, 3.0*scale)
	gx := floor(x / cell)
	gy := floor(y / cell)
	lx := frac(x/cell) - 0.5
	ly := frac(y/cell) - 0.5
	h := hashUnit(gx, gy, 17)
	radius := 0.06 + density*0.0035
	// 只在部分格子出点，密度控制出点概率
	if h > clampF(density/110, 0.15, 0.9) {
		return 0
	}
	d := sqrt(lx*lx + ly*ly)
	return 1 - smoothstep(radius-0.08, radius+0.08, d)
}

func frac(v float64) float64 { return v - floor(v) }

func smoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := (x - edge0) / (edge1 - edge0)
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	return t * t * (3 - 2*t)
}

func hashUnit(x, y float64, salt uint32) float64 {
	v := x*127.1 + y*311.7 + float64(salt)*0.6180339887
	v = frac(v * 43758.5453123)
	if v < 0 {
		v = -v
	}
	return v
}

// ToneApply 在图层上把 pts 折线经过的区域转成网点：逐段应用，保持与实时绘制同序。
func ToneApply(layer *Image, pts []Pt, widths []float64, prof ToneProfile, ink Color) Rect {
	if layer == nil || !layer.Valid() || len(pts) == 0 {
		return Rect{}
	}
	var box Rect
	if len(pts) == 1 {
		w := 1.0
		if len(widths) > 0 {
			w = widths[0]
		}
		return ToneApplySegment(layer, pts[0], pts[0], w/2, w/2, prof, ink)
	}
	// 起笔那一下的圆点：实时绘制时 beginAnnotation 会先落一颗，重放必须补上，
	// 否则每次整层重建起点都会比手绘的浅一颗——"网点越液化越变"的根。
	w0 := 1.0
	if len(widths) > 0 {
		w0 = widths[0]
	}
	box = unionRect(box, ToneApplySegment(layer, pts[0], pts[0], w0/2, w0/2, prof, ink))
	for i := 1; i < len(pts); i++ {
		wa, wb := 1.0, 1.0
		if i-1 < len(widths) {
			wa = widths[i-1]
		}
		if i < len(widths) {
			wb = widths[i]
		}
		box = unionRect(box, ToneApplySegment(layer, pts[i-1], pts[i], wa/2, wb/2, prof, ink))
	}
	return box
}

// ToneApplySegment 把 a→b 一段胶囊覆盖转成网点，返回改动区域。
// ink 是网点颜色：点内用它替换内容，点外保留原像素。
func ToneApplySegment(layer *Image, a, b Pt, ra, rb float64, prof ToneProfile, ink Color) Rect {
	return toneSegment(layer, a, b, ra, rb, prof, ink, Rect{})
}

// ToneApplyClip 和 ToneApply 一样，但只往 clip 里面画：液化提笔后网点只动了一小块，
// 没必要整层重画——清掉这块、按几何重画这块，结果和整层重建逐像素一致。
func ToneApplyClip(layer *Image, pts []Pt, widths []float64, prof ToneProfile, ink Color, clip Rect) Rect {
	if layer == nil || !layer.Valid() || len(pts) == 0 {
		return Rect{}
	}
	clip = clip.Intersect(Rect{0, 0, layer.W, layer.H})
	if clip.Empty() {
		return Rect{}
	}
	var box Rect
	if len(pts) == 1 {
		w := 1.0
		if len(widths) > 0 {
			w = widths[0]
		}
		return toneSegment(layer, pts[0], pts[0], w/2, w/2, prof, ink, clip)
	}
	w0 := 1.0
	if len(widths) > 0 {
		w0 = widths[0]
	}
	box = unionRect(box, toneSegment(layer, pts[0], pts[0], w0/2, w0/2, prof, ink, clip))
	for i := 1; i < len(pts); i++ {
		wa, wb := 1.0, 1.0
		if i-1 < len(widths) {
			wa = widths[i-1]
		}
		if i < len(widths) {
			wb = widths[i]
		}
		box = unionRect(box, toneSegment(layer, pts[i-1], pts[i], wa/2, wb/2, prof, ink, clip))
	}
	return box
}

// toneSegment 画一段胶囊的网点，clip 为空表示整层（ToneApplySegment 的语义）。
func toneSegment(layer *Image, a, b Pt, ra, rb float64, prof ToneProfile, ink Color, clip Rect) Rect {
	if layer == nil || !layer.Valid() {
		return Rect{}
	}
	if ra < 0.3 && rb < 0.3 {
		return Rect{}
	}
	box := BoundsOf([]Pt{a, b}, maxF(ra, rb)+3).ToRect().Intersect(Rect{0, 0, layer.W, layer.H})
	if !clip.Empty() {
		box = box.Intersect(clip)
	}
	if box.Empty() {
		return Rect{}
	}
	cov := make([]float64, box.W*box.H)
	strokeSegmentCover(cov, box, a, b, ra, rb)
	applyToneCover(layer, box, cov, prof, ink)
	return box
}

func applyToneCover(layer *Image, box Rect, cov []float64, prof ToneProfile, ink Color) {
	inkA := float64(ink.A) / 255
	sampler := newToneSampler(prof)
	for y := 0; y < box.H; y++ {
		for x := 0; x < box.W; x++ {
			c := cov[y*box.W+x]
			if c <= 0.01 {
				continue
			}
			k := c * sampler.at(float64(box.X+x)+0.5, float64(box.Y+y)+0.5) * inkA
			if k <= 0.002 {
				continue
			}
			i := (box.Y+y)*layer.W + (box.X + x)
			px := layer.Pix[i]
			r := float64((px>>16)&0xff)*(1-k) + float64(ink.R)*k
			g := float64((px>>8)&0xff)*(1-k) + float64(ink.G)*k
			b := float64(px&0xff)*(1-k) + float64(ink.B)*k
			a := float64((px>>24)&0xff)*(1-k) + 255*k
			layer.Pix[i] = uint32(byteOf(a))<<24 | uint32(byteOf(r))<<16 | uint32(byteOf(g))<<8 | uint32(byteOf(b))
		}
	}
}

func byteOf(v float64) uint8 {
	if v < 0 {
		v = 0
	}
	if v > 255 {
		v = 255
	}
	return uint8(v)
}

// strokeSegmentCover 把 a→b 的胶囊覆盖写进 cov。
// 直接按"像素到线段的距离"算，不再沿线撒一串圆章：半径沿投影参数线性插值，
// 结果和撒章取最大值等价，但每个像素只算一次——长笔画从 O(步数×r²) 降到 O(面积)。
func strokeSegmentCover(cov []float64, box Rect, a, b Pt, ra, rb float64) {
	abx := b.X - a.X
	aby := b.Y - a.Y
	len2 := abx*abx + aby*aby
	for y := 0; y < box.H; y++ {
		py := float64(box.Y+y) + 0.5
		for x := 0; x < box.W; x++ {
			px := float64(box.X+x) + 0.5
			t := 0.0
			if len2 > 1e-9 {
				t = clampF(((px-a.X)*abx+(py-a.Y)*aby)/len2, 0, 1)
			}
			cx := a.X + abx*t
			cy := a.Y + aby*t
			r := ra + (rb-ra)*t
			if r < 0.3 {
				continue
			}
			dx := px - cx
			dy := py - cy
			d := sqrt(dx*dx + dy*dy)
			stroke := 1 - smoothstep(r-1, r+1, d)
			if stroke > 0 {
				idx := y*box.W + x
				if stroke > cov[idx] {
					cov[idx] = stroke
				}
			}
		}
	}
}
