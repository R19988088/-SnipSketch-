package core

// 液化：对齐 picSSS 的位移场（displacement field）模型，而不是逐帧搬像素。
//
// picSSS（rust/src/liquify.rs）的做法：
//   1. 每次拖动维护一张 (dx,dy) 位移场；
//   2. 每步用 falloff 计算权重（hard_radius 内为 1，到 radius 之间 smoothstep，再乘 0.82*strength）；
//   3. push 模式位移增量 = -delta*amount；膨胀/收缩是沿径向 ±6*amount；
//   4. 新位移 = 双线性采样旧位移场 + 增量，长度上限 max(16, radius*3)；
//   5. 输出像素 = 用 Catmull-Rom 双三次采样"液化开始时的快照"在 (x+dx, y+dy) 处取色。
//
// 我们照这个语义实现，只是采样换成 Go。

type LiquifyField struct {
	W, H int
	Dx   []float32
	Dy   []float32
	// 临时场缓冲复用：一次拖动每帧都要一张 (2r+pad)² 的临时场，
	// 每次 new 几百 KB 会把 GC 拖进来（拖动期掉帧的元凶之一）。
	scratchX, scratchY []float32
}

func NewLiquifyField(w, h int) *LiquifyField {
	if w <= 0 || h <= 0 {
		w, h = 1, 1
	}
	return &LiquifyField{
		W:  w,
		H:  h,
		Dx: make([]float32, w*h),
		Dy: make([]float32, w*h),
	}
}

// falloff 复刻 picSSS 的权重曲线：0.82 的总体强度，hardRadius 内不衰减。
func liquifyFalloff(distance, radius, hardRadius, strength float64) float64 {
	if distance > radius || radius <= 0 {
		return 0
	}
	weight := 1.0
	if distance > hardRadius {
		feather := maxF(radius-hardRadius, 1)
		t := clampF((distance-hardRadius)/feather, 0, 1)
		weight = 1 - t*t*(3-2*t)
	}
	return weight * 0.82 * clampF(strength, 0, 1)
}

// AccStep 只推进位移场、不碰像素，返回受影响的方框。
// 重放（撤销/重建/提笔提交）时先连续 AccStep 累出最终场，再用 WarpRect 一次采样，
// 比"每步都重采样一遍"快几十倍。
func (f *LiquifyField) AccStep(cx, cy, radius, hardRadius, dx, dy, strength float64, mode int) Rect {
	if radius < 1 {
		return Rect{}
	}
	if hardRadius < 0 {
		hardRadius = 0
	}
	if hardRadius > radius {
		hardRadius = radius
	}
	motion := sqrt(dx*dx + dy*dy)
	pad := radius + motion + 3
	x0 := maxInt(0, int(floor(cx-pad)))
	y0 := maxInt(0, int(floor(cy-pad)))
	x1 := mini(f.W, int(ceil(cx+pad)))
	y1 := mini(f.H, int(ceil(cy+pad)))
	if x1 <= x0 || y1 <= y0 {
		return Rect{}
	}
	// 1) 更新位移场：旧场双线性采样 + 增量，长度钳制。
	n := (x1 - x0) * (y1 - y0)
	if cap(f.scratchX) < n {
		f.scratchX = make([]float32, n)
		f.scratchY = make([]float32, n)
	}
	ndx := f.scratchX[:n]
	ndy := f.scratchY[:n]
	rowW := x1 - x0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			px := float64(x) + 0.5
			py := float64(y) + 0.5
			ddx := px - cx
			ddy := py - cy
			distance := sqrt(ddx*ddx + ddy*ddy)
			amount := liquifyFalloff(distance, radius, hardRadius, strength)
			var pushX, pushY float64
			if mode == 0 {
				pushX = -dx * amount
				pushY = -dy * amount
			} else if distance > 1e-5 {
				sign := 1.0
				if mode == 2 {
					sign = -1
				}
				pushX = -(ddx / distance) * sign * amount * 6
				pushY = -(ddy / distance) * sign * amount * 6
			}
			sx := float64(x) + pushX
			sy := float64(y) + pushY
			curX := f.sampleField(f.Dx, sx, sy)
			curY := f.sampleField(f.Dy, sx, sy)
			nx := curX + float32(pushX)
			ny := curY + float32(pushY)
			maxOffset := maxF(16, radius*3)
			length := sqrt(float64(nx)*float64(nx) + float64(ny)*float64(ny))
			if length > maxOffset {
				nx *= float32(maxOffset / length)
				ny *= float32(maxOffset / length)
			}
			i := (y-y0)*rowW + (x - x0)
			ndx[i] = nx
			ndy[i] = ny
		}
	}
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			i := (y-y0)*rowW + (x - x0)
			idx := y*f.W + x
			f.Dx[idx] = ndx[i]
			f.Dy[idx] = ndy[i]
		}
	}
	return Rect{x0, y0, x1 - x0, y1 - y0}
}

// Step 在快照 snap 与目标 dst 上推进一次位移场并重采样，返回改动区域。
// dx,dy 是本次指针位移；mode 0=推动，1=膨胀，2=收缩。
// fast=true 是拖动预览（双线性，快四倍）；false 是高质量 Catmull-Rom。
func (f *LiquifyField) Step(snap, dst *Image, cx, cy, radius, hardRadius, dx, dy, strength float64, mode int, fast bool) Rect {
	if snap == nil || dst == nil || !snap.Valid() || snap.W != f.W || snap.H != f.H {
		return Rect{}
	}
	box := f.AccStep(cx, cy, radius, hardRadius, dx, dy, strength, mode)
	if box.Empty() {
		return Rect{}
	}
	for y := box.Y; y < box.Y+box.H; y++ {
		base := y * f.W
		for x := box.X; x < box.X+box.W; x++ {
			idx := base + x
			sx := float64(x) + 0.5 + float64(f.Dx[idx])
			sy := float64(y) + 0.5 + float64(f.Dy[idx])
			var c Color
			if fast {
				c = sampleBilinear(snap, sx, sy)
			} else {
				c = sampleCatmullRom(snap, sx, sy)
			}
			dst.Pix[idx] = uint32(c.A)<<24 | uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B)
		}
	}
	return box
}

// sampleBilinear 用双线性采样源图（预览用）。边界外按最近的边缘像素处理。
func sampleBilinear(im *Image, x, y float64) Color {
	if !im.Valid() {
		return Color{}
	}
	x -= 0.5
	y -= 0.5
	fx := floor(x)
	fy := floor(y)
	tx := x - fx
	ty := y - fy
	x0 := clampLocal(int(fx), 0, im.W-1)
	y0 := clampLocal(int(fy), 0, im.H-1)
	x1 := clampLocal(int(fx)+1, 0, im.W-1)
	y1 := clampLocal(int(fy)+1, 0, im.H-1)
	p00 := im.Pix[y0*im.W+x0]
	p10 := im.Pix[y0*im.W+x1]
	p01 := im.Pix[y1*im.W+x0]
	p11 := im.Pix[y1*im.W+x1]
	mix := func(shift uint) uint8 {
		a := float64(p00>>shift&0xFF)*(1-tx)*(1-ty) + float64(p10>>shift&0xFF)*tx*(1-ty) +
			float64(p01>>shift&0xFF)*(1-tx)*ty + float64(p11>>shift&0xFF)*tx*ty
		v := round(a)
		if v < 0 {
			v = 0
		}
		if v > 255 {
			v = 255
		}
		return uint8(v)
	}
	return Color{R: mix(16), G: mix(8), B: mix(0), A: mix(24)}
}

// WarpRectFast 是 WarpRect 的预览版：双线性采样，只用于拖动期跟手，
// 提笔时仍由 WarpRect 用 Catmull-Rom 覆盖成成品。
func (f *LiquifyField) WarpRectFast(snap, dst *Image, box Rect) Rect {
	if snap == nil || dst == nil || !snap.Valid() || snap.W != f.W || snap.H != f.H {
		return Rect{}
	}
	box = box.Intersect(dst.Bounds())
	if box.Empty() {
		return Rect{}
	}
	for y := box.Y; y < box.Y+box.H; y++ {
		base := y * f.W
		for x := box.X; x < box.X+box.W; x++ {
			idx := base + x
			dx := float64(f.Dx[idx])
			dy := float64(f.Dy[idx])
			if dx == 0 && dy == 0 {
				continue
			}
			c := sampleBilinear(snap, float64(x)+0.5+dx, float64(y)+0.5+dy)
			dst.Pix[idx] = uint32(c.A)<<24 | uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B)
		}
	}
	return box
}

// WarpRect 用最终位移场把 box 内的像素从快照重新采一遍（Catmull-Rom，高质量）。
// 提笔提交时用它覆盖拖动期的廉价预览，所以拖动多快都不影响成品清晰度。
func (f *LiquifyField) WarpRect(snap, dst *Image, box Rect) Rect {
	if snap == nil || dst == nil || !snap.Valid() || snap.W != f.W || snap.H != f.H {
		return Rect{}
	}
	box = box.Intersect(dst.Bounds())
	if box.Empty() {
		return Rect{}
	}
	for y := box.Y; y < box.Y+box.H; y++ {
		for x := box.X; x < box.X+box.W; x++ {
			idx := y*f.W + x
			dx := float64(f.Dx[idx])
			dy := float64(f.Dy[idx])
			if dx == 0 && dy == 0 {
				dst.Pix[idx] = snap.Pix[idx]
				continue
			}
			dst.Set(x, y, sampleCatmullRom(snap, float64(x)+0.5+dx, float64(y)+0.5+dy))
		}
	}
	return box
}

// sampleCatmullRom 用 Catmull-Rom 双三次核对源图采样。
// 坐标是"像素中心坐标系"（像素中心在整数 + 0.5），所以先减 0.5 换成
// "像素下标坐标系"：不这样做的话零位移处也会被搬半个像素、整片发糊。
func sampleCatmullRom(im *Image, x, y float64) Color {
	if !im.Valid() {
		return Color{}
	}
	x -= 0.5
	y -= 0.5
	baseX := int(floor(x))
	baseY := int(floor(y))
	wx := catmullWeights(x - float64(baseX))
	wy := catmullWeights(y - float64(baseY))
	var r, g, b, a float64
	for j := 0; j < 4; j++ {
		sy := clampLocal(baseY+j-1, 0, im.H-1)
		for i := 0; i < 4; i++ {
			sx := clampLocal(baseX+i-1, 0, im.W-1)
			px := im.Pix[sy*im.W+sx]
			w := wx[i] * wy[j]
			r += float64((px>>16)&0xff) * w
			g += float64((px>>8)&0xff) * w
			b += float64(px&0xff) * w
			a += float64((px>>24)&0xff) * w
		}
	}
	byteOf := func(v float64) uint8 {
		v = round(v)
		if v < 0 {
			v = 0
		}
		if v > 255 {
			v = 255
		}
		return uint8(v)
	}
	return Color{R: byteOf(r), G: byteOf(g), B: byteOf(b), A: byteOf(a)}
}

func catmullWeights(t float64) [4]float64 {
	t2 := t * t
	t3 := t2 * t
	return [4]float64{
		-0.5*t3 + t2 - 0.5*t,
		1.5*t3 - 2.5*t2 + 1,
		-1.5*t3 + 2*t2 + 0.5*t,
		0.5*t3 - 0.5*t2,
	}
}

func clampLocal(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// MapPoint 返回"源图上的点 p 被这张位移场搬到了哪里"。
// Step 的采样是 dst(x) = snap(x + d(x))，所以源点会落到 x ≈ p - d(p)。
// 网点就是靠它被"无损液化"：只改几何，画出来仍是网屏。
func (f *LiquifyField) MapPoint(p Pt) Pt {
	if f == nil || f.W <= 0 || f.H <= 0 {
		return p
	}
	dx := float64(f.sampleField(f.Dx, p.X-0.5, p.Y-0.5))
	dy := float64(f.sampleField(f.Dy, p.X-0.5, p.Y-0.5))
	return Pt{p.X - dx, p.Y - dy}
}

func (f *LiquifyField) sampleField(field []float32, x, y float64) float32 {
	x = clampF(x, 0, float64(f.W-1))
	y = clampF(y, 0, float64(f.H-1))
	x0 := int(x)
	y0 := int(y)
	x1 := mini(x0+1, f.W-1)
	y1 := mini(y0+1, f.H-1)
	tx := float32(x - float64(x0))
	ty := float32(y - float64(y0))
	a := field[y0*f.W+x0]
	b := field[y0*f.W+x1]
	c := field[y1*f.W+x0]
	d := field[y1*f.W+x1]
	return a + (b-a)*tx + (c-a)*ty + (a-b-c+d)*tx*ty
}

// LiquifyReplay 重放一次液化：从当前图层克隆快照，按 Points 差分依次推进位移场。
func LiquifyReplay(layer *Image, it *Item) Rect {
	if layer == nil || !layer.Valid() || len(it.Points) < 2 {
		return Rect{}
	}
	snap := layer.Clone()
	field := NewLiquifyField(layer.W, layer.H)
	hardRatio := 0.0
	strength := 1.0
	if it.LiqSet {
		hardRatio = it.LiqHardness
		strength = it.LiqStrength
		if strength <= 0 {
			strength = 0.05
		}
	}
	hard := it.Width * 0.5 * hardRatio
	mode := it.LiqMode
	if mode < 0 || mode > 2 {
		mode = 0
	}
	var box Rect
	prev := it.Points[0]
	for _, p := range it.Points[1:] {
		dx := p.X - prev.X
		dy := p.Y - prev.Y
		if dx*dx+dy*dy >= 0.25 {
			// 只累位移场；像素最后一次搬完（比每步都重采样快几十倍）
			box = unionRect(box, field.AccStep(p.X, p.Y, it.Width/2, hard, dx, dy, strength, mode))
		}
		prev = p
	}
	if box.Empty() {
		return Rect{}
	}
	return field.WarpRect(snap, layer, box)
}
