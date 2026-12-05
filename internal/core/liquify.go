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
	// block 标记"不许被液化碰"的区域（网点覆盖区）：
	// 源头落在里面的像素不重采样，落点落在里面的像素不覆盖。
	// 网点是半调网屏，被采样一次就会被拉成条纹，只能按几何重算。
	block []uint8
}

// SetBlock 设置不可液化区域（0/1 掩码）。
func (f *LiquifyField) SetBlock(mask []uint8) {
	if f == nil || len(mask) < f.W*f.H {
		return
	}
	f.block = mask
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

// Step 在快照 snap 与目标 dst 上推进一次位移场，返回改动区域。
// dx,dy 是本次指针位移；mode 0=推动，1=膨胀，2=收缩。
func (f *LiquifyField) Step(snap, dst *Image, cx, cy, radius, hardRadius, dx, dy, strength float64, mode int) Rect {
	if snap == nil || dst == nil || !snap.Valid() || snap.W != f.W || snap.H != f.H {
		return Rect{}
	}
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
	ndx := make([]float32, (x1-x0)*(y1-y0))
	ndy := make([]float32, (x1-x0)*(y1-y0))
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
	// 2) 按新位移场从快照重采样输出。
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			idx := y*f.W + x
			sx := float64(x) + 0.5 + float64(f.Dx[idx])
			sy := float64(y) + 0.5 + float64(f.Dy[idx])
			// 网点区域：落点在里面就不写，源头在里面就不采样。
			// 网点被采样一次就会被复制成条纹，那就不是无损了。
			if f.block != nil {
				if f.block[idx] != 0 || f.blockedSource(sx, sy) {
					continue
				}
			}
			dst.Set(x, y, sampleCatmullRom(snap, sx, sy))
		}
	}
	return Rect{x0, y0, x1 - x0, y1 - y0}
}

// blockedSource 判断采样源头是否落在不可液化区（含 1 像素余量，压住双三次采样的边缘渗色）。
func (f *LiquifyField) blockedSource(x, y float64) bool {
	ix := int(floor(x))
	iy := int(floor(y))
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			sx, sy := ix+dx, iy+dy
			if sx < 0 || sy < 0 || sx >= f.W || sy >= f.H {
				continue
			}
			if f.block[sy*f.W+sx] != 0 {
				return true
			}
		}
	}
	return false
}

// sampleCatmullRom 用 Catmull-Rom 双三次核对源图采样，坐标是像素中心坐标系。
func sampleCatmullRom(im *Image, x, y float64) Color {
	if !im.Valid() {
		return Color{}
	}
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
	return liquifyReplay(layer, it, nil)
}

// LiquifyReplayMasked 重放液化，同时把 block 区域（网点）排除在外：
// 网点既不参与采样，也不会被写坏。
func LiquifyReplayMasked(layer *Image, it *Item, block []uint8) Rect {
	return liquifyReplay(layer, it, block)
}

func liquifyReplay(layer *Image, it *Item, block []uint8) Rect {
	if layer == nil || !layer.Valid() || len(it.Points) < 2 {
		return Rect{}
	}
	snap := layer.Clone()
	field := NewLiquifyField(layer.W, layer.H)
	if block != nil {
		field.SetBlock(block)
	}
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
			box = unionRect(box, field.Step(snap, layer, p.X, p.Y, it.Width/2, hard, dx, dy, strength, mode))
		}
		prev = p
	}
	return box
}
