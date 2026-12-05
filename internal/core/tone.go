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
	p = p.clamped()
	density := p.Density
	angle := p.Angle * 0.01745329252
	scale := p.Scale
	jitter := p.Jitter * 0.0045

	cosine := cos(angle)
	sine := sin(angle)
	rx := x*cosine + y*sine
	ry := -x*sine + y*cosine
	period := maxF(2, 12*scale)

	cellX := floor(rx / period)
	cellY := floor(ry / period)
	offX := (hashUnit(cellX, cellY, 91) * 2 - 1) * jitter
	offY := (hashUnit(cellX, cellY, 131) * 2 - 1) * jitter
	jx := rx - offX*period
	jy := ry - offY*period

	localX := frac(jx/period) - 0.5
	localY := frac(jy/period) - 0.5
	aa := 1.0 / period

	dotRadius := 0.04 + density*0.004
	lineWidth := 0.02 + density*0.0014

	switch pattern {
	case 3:
		// 砂点：把格子再细分，随机撒点，密度越高点越粗
		return specklePattern(jx, jy, scale, density)
	case 4, 5:
		return 1 - smoothstep(lineWidth-aa, lineWidth+aa, abs(localY))
	case 6:
		lineA := 1 - smoothstep(lineWidth-aa, lineWidth+aa, abs(localY))
		lineB := 1 - smoothstep(lineWidth-aa, lineWidth+aa, abs(localX))
		if lineB > lineA {
			return lineB
		}
		return lineA
	default:
		return 1 - smoothstep(dotRadius-aa, dotRadius+aa, sqrt(localX*localX+localY*localY))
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
	t := clampF((x-edge0)/(edge1-edge0), 0, 1)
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

// ToneCoverMask 把一条网点 Item 的胶囊覆盖描进 mask（1 = 网点区域）。
// 液化时用这张 mask 把网点像素从液化前的快照里恢复回去：
// 网点是无损的半调网屏，只能按几何重算，不能被像素级操作吃掉。
func ToneCoverMask(it *Item, mask []uint8, w, h int) {
	if it == nil || w <= 0 || h <= 0 || len(mask) < w*h || len(it.Points) == 0 {
		return
	}
	pts := it.Points
	widths := it.Widths
	if len(pts) == 1 {
		r := 1.0
		if len(widths) > 0 {
			r = widths[0] / 2
		}
		markToneSegment(mask, w, h, pts[0], pts[0], r, r)
		return
	}
	for i := 1; i < len(pts); i++ {
		wa, wb := 1.0, 1.0
		if i-1 < len(widths) {
			wa = widths[i-1]
		}
		if i < len(widths) {
			wb = widths[i]
		}
		markToneSegment(mask, w, h, pts[i-1], pts[i], wa/2, wb/2)
	}
}

func markToneSegment(mask []uint8, w, h int, a, b Pt, ra, rb float64) {
	if ra < 0.3 && rb < 0.3 {
		return
	}
	box := BoundsOf([]Pt{a, b}, maxF(ra, rb)+3).ToRect().Intersect(Rect{0, 0, w, h})
	if box.Empty() {
		return
	}
	cov := make([]float64, box.W*box.H)
	strokeSegmentCover(cov, box, a, b, ra, rb)
	for y := 0; y < box.H; y++ {
		row := (box.Y + y) * w
		for x := 0; x < box.W; x++ {
			// 只要覆盖率不为 0 就冻：网点在胶囊边缘还会落一层抗锯齿的薄墨，
			// 阈值抬高一档就会漏掉那几个像素，被液化推走。
			if cov[y*box.W+x] > 0 {
				mask[row+box.X+x] = 1
			}
		}
	}
}

// RestoreMasked 把 src 里 mask 标记的像素写回 dst（只在 clip 内），返回改动区域。
func RestoreMasked(dst, src *Image, mask []uint8, clip Rect) Rect {
	if dst == nil || src == nil || !dst.Valid() || !src.Valid() || dst.W != src.W || dst.H != src.H {
		return Rect{}
	}
	if len(mask) < dst.W*dst.H {
		return Rect{}
	}
	clip = clip.Intersect(Rect{0, 0, dst.W, dst.H})
	if clip.Empty() {
		return Rect{}
	}
	for y := clip.Y; y < clip.Y+clip.H; y++ {
		row := y * dst.W
		for x := clip.X; x < clip.X+clip.W; x++ {
			if mask[row+x] != 0 {
				dst.Pix[row+x] = src.Pix[row+x]
			}
		}
	}
	return clip
}

// ToneApplySegment 把 a→b 一段胶囊覆盖转成网点，返回改动区域。
// ink 是网点颜色：点内用它替换内容，点外保留原像素。
func ToneApplySegment(layer *Image, a, b Pt, ra, rb float64, prof ToneProfile, ink Color) Rect {
	if layer == nil || !layer.Valid() {
		return Rect{}
	}
	if ra < 0.3 && rb < 0.3 {
		return Rect{}
    }
	box := BoundsOf([]Pt{a, b}, maxF(ra, rb)+3).ToRect().Intersect(Rect{0, 0, layer.W, layer.H})
	if box.Empty() {
		return Rect{}
	}
	cov := make([]float64, box.W*box.H)
	strokeSegmentCover(cov, box, a, b, ra, rb)
	applyToneCover(layer, box, cov, prof, ink)
	return box
}

func applyToneCover(layer *Image, box Rect, cov []float64, prof ToneProfile, ink Color) {
	pat := prof.Pattern
	if pat < 1 || pat > 6 {
		pat = 1
	}
	inkA := float64(ink.A) / 255
	for y := 0; y < box.H; y++ {
		for x := 0; x < box.W; x++ {
			c := cov[y*box.W+x]
			if c <= 0.01 {
				continue
			}
			k := c * tonePattern(pat, float64(box.X+x)+0.5, float64(box.Y+y)+0.5, prof) * inkA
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

// strokeSegmentCover 把 a→b 的胶囊覆盖按最大值累进到 cov。
func strokeSegmentCover(cov []float64, box Rect, a, b Pt, ra, rb float64) {
	distAB := a.Dist(b)
	steps := int(distAB) + 1
	if steps > 512 {
		steps = 512
	}
	for i := 0; i <= steps; i++ {
		t := 0.0
		if steps > 0 {
			t = float64(i) / float64(steps)
		}
		p := Pt{lerp(a.X, b.X, t), lerp(a.Y, b.Y, t)}
		r := lerp(ra, rb, t)
		if r < 0.3 {
			continue
		}
		x0 := maxInt(box.X, int(floor(p.X-r)))
		y0 := maxInt(box.Y, int(floor(p.Y-r)))
		x1 := mini(box.X+box.W, int(ceil(p.X+r)))
		y1 := mini(box.Y+box.H, int(ceil(p.Y+r)))
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				dx := float64(x) + 0.5 - p.X
				dy := float64(y) + 0.5 - p.Y
				d := sqrt(dx*dx + dy*dy)
				stroke := 1 - smoothstep(r-1, r+1, d)
				if stroke <= 0 {
					continue
				}
				idx := (y-box.Y)*box.W + (x - box.X)
				if stroke > cov[idx] {
					cov[idx] = stroke
				}
			}
		}
	}
}
