package core

// Image 是一块 32 位直通 alpha 位图，像素排列为 0xAARRGGBB。
// Clip 非空时所有绘制都会被限制在该矩形内（用于脏区增量重绘）。
type Image struct {
	W, H int
	Pix  []uint32
	Clip Rect
}

// Bounds 返回图像自身的矩形。
func (im *Image) Bounds() Rect { return Rect{0, 0, im.W, im.H} }

// ClipRect 返回当前生效的裁剪矩形。
func (im *Image) ClipRect() Rect {
	if im.Clip.Empty() {
		return Rect{0, 0, im.W, im.H}
	}
	return im.Clip.Intersect(Rect{0, 0, im.W, im.H})
}

// Clone 深拷贝一份位图。
func (im *Image) Clone() *Image {
	out := &Image{W: im.W, H: im.H, Pix: make([]uint32, len(im.Pix))}
	copy(out.Pix, im.Pix)
	return out
}

func NewImage(w, h int) *Image {
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	return &Image{W: w, H: h, Pix: make([]uint32, w*h)}
}

func (im *Image) Valid() bool { return im != nil && im.W > 0 && im.H > 0 }

func (im *Image) In(x, y int) bool {
	return x >= 0 && y >= 0 && x < im.W && y < im.H
}

func (im *Image) At(x, y int) Color {
	if !im.In(x, y) {
		return Color{}
	}
	p := im.Pix[y*im.W+x]
	return Color{R: uint8(p >> 16), G: uint8(p >> 8), B: uint8(p), A: uint8(p >> 24)}
}

func (im *Image) Set(x, y int, c Color) {
	if !im.In(x, y) {
		return
	}
	im.Pix[y*im.W+x] = c.AARRGGBB()
}

// Blend 在 (x,y) 上做一次 src-over 合成。
func (im *Image) Blend(x, y int, c Color) {
	if !im.In(x, y) || c.A == 0 {
		return
	}
	if c.A == 255 {
		im.Pix[y*im.W+x] = c.AARRGGBB()
		return
	}
	i := y*im.W + x
	dp := im.Pix[i]
	sa := float64(c.A) / 255
	da := float64(uint8(dp>>24)) / 255
	dr := float64(uint8(dp>>16)) / 255
	dg := float64(uint8(dp>>8)) / 255
	db := float64(uint8(dp)) / 255
	da2 := sa + da*(1-sa)
	if da2 <= 0 {
		return
	}
	r := (float64(c.R)/255*sa + dr*da*(1-sa)) / da2
	g := (float64(c.G)/255*sa + dg*da*(1-sa)) / da2
	b := (float64(c.B)/255*sa + db*da*(1-sa)) / da2
	im.Pix[i] = uint32(uint8(da2*255+.5))<<24 |
		uint32(uint8(clamp01(r)*255+.5))<<16 |
		uint32(uint8(clamp01(g)*255+.5))<<8 |
		uint32(uint8(clamp01(b)*255+.5))
}

// BlendCoverage 用单通道覆盖率把颜色叠加到像素上，是画笔 stamp 的落笔通道。
func (im *Image) BlendCoverage(x, y int, c Color, cov uint8) {
	if !im.In(x, y) || cov == 0 || c.A == 0 {
		return
	}
	if c.A == 255 && cov == 255 {
		im.Pix[y*im.W+x] = c.AARRGGBB()
		return
	}
	i := y*im.W + x
	dp := im.Pix[i]
	sa := float64(c.A) / 255 * float64(cov) / 255
	if sa <= 0 {
		return
	}
	if sa >= 1 {
		im.Pix[i] = c.AARRGGBB()
		return
	}
	dr := float64(uint8(dp>>16)) / 255
	dg := float64(uint8(dp>>8)) / 255
	db := float64(uint8(dp)) / 255
	da := float64(uint8(dp>>24)) / 255
	r := float64(c.R)/255*sa + dr*da*(1-sa)
	g := float64(c.G)/255*sa + dg*da*(1-sa)
	b := float64(c.B)/255*sa + db*da*(1-sa)
	a := sa + da*(1-sa)
	if a <= 0 {
		return
	}
	// 直通 alpha 存储：颜色是未预乘的，需除以 a。
	r, g, b = r/a, g/a, b/a
	im.Pix[i] = uint32(uint8(clamp01(a)*255+.5))<<24 |
		uint32(uint8(clamp01(r)*255+.5))<<16 |
		uint32(uint8(clamp01(g)*255+.5))<<8 |
		uint32(uint8(clamp01(b)*255+.5))
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// Fill 用不透明色填满整块图像。
func (im *Image) Fill(c Color) {
	for i := range im.Pix {
		im.Pix[i] = c.AARRGGBB()
	}
}

// Clear 把整个图像清成完全透明。
func (im *Image) Clear() {
	clear(im.Pix)
}

// ClearRect 把矩形区域清成透明。用于网点参数改动后只重放受影响区域。
func (im *Image) ClearRect(r Rect) {
	if !im.Valid() {
		return
	}
	r = r.Intersect(im.ClipRect())
	if r.Empty() {
		return
	}
	for y := r.Y; y < r.Bottom(); y++ {
		row := im.Pix[y*im.W+r.X : y*im.W+r.Right()]
		clear(row)
	}
}

// CopyFrom 把 src 的 rect 区域拷到 dst 的 (dx,dy)，忽略 alpha，直接覆盖。
func (im *Image) CopyFrom(src *Image, r Rect, dx, dy int) {
	clip := im.ClipRect()
	r = r.Intersect(src.Bounds())
	for row := 0; row < r.H; row++ {
		sy := r.Y + row
		dyy := dy + row
		if dyy < clip.Y || dyy >= clip.Bottom() {
			continue
		}
		start := r.X
		end := r.Right()
		if dx+(start-r.X) < clip.X {
			start += clip.X - (dx + start - r.X)
		}
		if dx+(end-r.X) > clip.Right() {
			end -= (dx + end - r.X) - clip.Right()
		}
		if end <= start {
			continue
		}
		dstOff := dyy*im.W + dx + (start - r.X)
		srcOff := sy*src.W + start
		copy(im.Pix[dstOff:dstOff+(end-start)], src.Pix[srcOff:srcOff+(end-start)])
	}
}

// CopyRectFrom 把同尺寸 src 的 r 区域原位拷回，用于拖动标注时恢复底稿。
func (im *Image) CopyRectFrom(src *Image, r Rect) {
	r = r.Intersect(im.Bounds()).Intersect(src.Bounds())
	if r.Empty() {
		return
	}
	for y := 0; y < r.H; y++ {
		off := (r.Y+y)*im.W + r.X
		copy(im.Pix[off:off+r.W], src.Pix[(r.Y+y)*src.W+r.X:(r.Y+y)*src.W+r.X+r.W])
	}
}

// DimFrom 用整数乘法把 src 压暗，keep 为保留亮度比例（0.84 即变暗 16%）。
func (im *Image) DimFrom(src *Image, keep uint32) {
	n := mini(len(im.Pix), len(src.Pix))
	for i := 0; i < n; i++ {
		p := src.Pix[i]
		r := (p >> 16 & 0xFF) * keep / 100 & 0xFF
		g := (p >> 8 & 0xFF) * keep / 100 & 0xFF
		b := (p & 0xFF) * keep / 100 & 0xFF
		im.Pix[i] = 0xFF000000 | r<<16 | g<<8 | b
	}
}

// Draw 把 src 以直通 alpha 叠加到 dst 的 (dx,dy)。
func (im *Image) Draw(src *Image, dx, dy int) {
	clip := im.ClipRect()
	for y := 0; y < src.H; y++ {
		ty := dy + y
		if ty < clip.Y || ty >= clip.Bottom() {
			continue
		}
		for x := 0; x < src.W; x++ {
			tx := dx + x
			if tx < clip.X || tx >= clip.Right() {
				continue
			}
			p := src.Pix[y*src.W+x]
			a := uint8(p >> 24)
			if a == 0 {
				continue
			}
			im.Blend(tx, ty, Color{uint8(p >> 16), uint8(p >> 8), uint8(p), a})
		}
	}
}

// SubImage 返回共享底层像素的裁剪视图。
func (im *Image) SubImage(r Rect) *Image {
	r = r.Intersect(Rect{0, 0, im.W, im.H})
	if r.W <= 0 || r.H <= 0 {
		return NewImage(0, 0)
	}
	out := &Image{W: r.W, H: r.H, Pix: make([]uint32, r.W*r.H)}
	for y := 0; y < r.H; y++ {
		copy(out.Pix[y*r.W:(y+1)*r.W], im.Pix[(r.Y+y)*im.W+r.X:(r.Y+y)*im.W+r.X+r.W])
	}
	return out
}
