package core

import (
	"math"
	"sort"
)

// 混合画笔（SAI 混色笔）。算法按 GrazySAI paint-core/src/mix.rs 移植：
//   每一印章先读"笔下方画布"的平均色，再按 混色(blending) / 稀释(dilution) /
//   持久(persistence) 三个参数把颜料搅进画布，最后按覆盖率落笔。
//
// 关键点：混色是"有状态"的——同一笔的结果取决于落章顺序和落章时画布的样子。
// 所以实时绘制和撤销重绘必须用**同一串印章**。本文件把"一串印章"的生成
// （mixSegment）抽成唯一入口，两边都走它，重绘才能和手绘逐像素对上。

// MixNode 是混合画笔的一个采样节点（半径与压力都按落章时记录）。
type MixNode struct {
	P        Pt
	R        float64
	Pressure float64
}

// MixPath 返回本次拖动真正落过的节点。
func (s *Stroke) MixPath() []MixNode { return s.mixPath }

// MixParams 是混合画笔的三个参数（0..1）。
type MixParams struct {
	Blend       float64 // 混色：0 只落笔色，1 全取画布色
	Dilution    float64 // 稀释：颜料吃进画布的透明度
	Persistence float64 // 持久：这一批颜料从上一批带过来多少
	ByPressure  bool    // 压力控制混色（轻压只推色不落色）
	// Pure 是"普通画笔"模式：同一套落章链路，但不取样、不混色，只落笔色。
	Pure bool
}

// DefaultMixParams 是混合画笔的出厂参数：偏"抹开"而不是"覆盖"。
func DefaultMixParams() MixParams {
	return MixParams{Blend: 0.6, Dilution: 0.0, Persistence: 0.5}
}

// mixWeight 把 0..1 的参数换成 SAI 的权重 (1-p)^1.5：低档位更细腻。
func mixWeight(v float64) float64 {
	return math.Pow(1-clampF(v, 0, 1), 1.5)
}

// mixBatchDabs 是一批要凑几个章再取一次画布平均色（笔头越软，一批越大）。
func mixBatchDabs(hardness float64) int {
	h := 1 - clampF(hardness, 0, 1)
	n := int(h*h*16+4) / 8
	if n < 1 {
		n = 1
	}
	return n
}

// mixBoost 是一批章数多时把混色权重往上抬一点（SAI 的 boost）。
func mixBoost(w float64, n int) float64 {
	if n <= 1 {
		return w
	}
	return w + (1-w)*w*(float64(n)/20)*0.8
}

// mixDab 是一颗待落的章。三角是一个固定朝向、随路径平移的图形，
// 章只记录位置和半径，不携带方向或转角信息。
type mixDab struct {
	X, Y     float64
	R        float64
	Flow     float64
	Pressure float64
}

// Mixer 保存一支混合画笔的混色状态（跨印章的"上一批颜料"）。
type Mixer struct {
	params MixParams
	brush  [3]float64 // 笔色（0..1）
	brushA float64

	blend, dilution, keep float64
	noDilution            bool

	last    [4]float64 // 上一批颜料（预乘），持久用
	hasLast bool

	batch int
	// brushKS 是笔色的颜料查表结果（一支笔只算一次），Pure 模式不用。
	brushKS  [38]float64
	brushLA  float64
	brushKSS bool
}

// NewMixer 按混色参数和笔色建状态机。
func NewMixer(p MixParams, c Color) *Mixer {
	m := &Mixer{
		params: p,
		brush:  [3]float64{float64(c.R) / 255, float64(c.G) / 255, float64(c.B) / 255},
		brushA: float64(c.A) / 255,
	}
	m.blend = mixWeight(p.Blend)
	m.noDilution = p.Dilution <= 0
	m.dilution = 1
	if !m.noDilution {
		m.dilution = mixWeight(p.Dilution)
	}
	m.keep = mixWeight(p.Persistence)
	m.batch = 1
	return m
}

// nextBatch 返回这一批的章数；每批上限按笔头软度算，和 SAI 一样逐批 +2 逼近上限。
func (m *Mixer) nextBatch(hardness float64) int {
	limit := mixBatchDabs(hardness)
	if m.batch < 1 {
		m.batch = 1
	}
	m.batch += 2
	if m.batch > limit {
		m.batch = limit
	}
	return m.batch
}

// mixSample 是一批章覆盖的画布平均色（预乘，0..1）。
type mixSample struct {
	sum   [4]float64
	count int
}

// paint 用画布平均色算出这一批的颜料色（预乘 RGBA，0..1）。
// 混色的核心一步：画布色和笔色按 PhotoCraft 的 PM_lut 颜料模型搅在一起
// （pigmentLerp），而不是原来的 RGB 线性插值——红压蓝才会出紫，黄压蓝才出绿。
func (m *Mixer) paint(sm mixSample, n int, pressure float64) [4]float64 {
	if m.params.Pure {
		// 普通画笔：不取样、不混色，只落笔色。
		var out [4]float64
		for i := 0; i < 3; i++ {
			out[i] = m.brush[i] * m.brushA
		}
		out[3] = m.brushA
		return out
	}
	blend := m.blend
	dil := m.dilution
	if m.params.ByPressure {
		const t = 0.25
		f := clampF((pressure-t)/(1-t), 0, 1)
		if m.params.Persistence < 0.05 {
			f *= m.params.Persistence * 20
		}
		blend *= f
		if !m.noDilution {
			dil *= f
		}
	}
	if n > 1 {
		blend = mixBoost(blend, n)
		if !m.noDilution {
			dil = mixBoost(dil, n)
		}
	}
	var c [4]float64
	if sm.count > 0 {
		for i := 0; i < 4; i++ {
			c[i] = sm.sum[i] / float64(sm.count)
		}
	}
	alpha := c[3]
	// 画布是空的时候，"笔下方"其实就是笔色本身（SAI 的 straight 回填）。
	straight := m.brush
	if alpha > 1.0/128 {
		for i := 0; i < 3; i++ {
			straight[i] = c[i] / alpha
		}
	}
	a := alpha + (1-alpha)*dil
	// 颜料混色：画布色 → 笔色，权重就是 SAI 的 blend。
	// 笔色整支不变，颜料通道只查一次表（PM_lut 一次查表 ~40µs，每批都查会拖慢走笔）。
	if !m.brushKSS {
		m.brushKS, m.brushLA = pigmentChannels(m.brush)
		m.brushKSS = true
	}
	mixed := pigmentLerpK(straight, m.brush, m.brushKS, m.brushLA, blend)
	var out [4]float64
	outA := a * m.brushA
	for i := 0; i < 3; i++ {
		out[i] = mixed[i] * outA
	}
	out[3] = outA
	if m.hasLast {
		for i := 0; i < 4; i++ {
			out[i] = m.last[i] + (out[i]-m.last[i])*m.keep
		}
	}
	m.last = out
	m.hasLast = true
	return out
}

// ---------- Stroke 的混合分支 ----------

// mixMode 判断这支笔是不是混合/普通画笔的湿笔链路，且真的写图层。
func (s *Stroke) mixMode() bool {
	return s.Mix != nil && s.Dst != nil
}

// SetMix 打开混合分支（实时绘制与重绘都要先调它）。
func (s *Stroke) SetMix(p MixParams) {
	s.Mix = NewMixer(p, s.Color)
}

// mixNode 是一颗采样点的落章：第一颗先落图形，之后沿线段补齐。
// 生成规则和普通画笔一致（步长按本段最细半径、floor 步数、步数上限），
// 只是章不再写遮罩，而是攒进混色队列。
func (s *Stroke) mixNode(p Pt, r, flow, pressure float64) []Rect {
	if !s.stampSet {
		s.lastStamp = p
		s.lastRadius = r
		s.stampSet = true
		dirty := s.mixDab(p.X, p.Y, r, flow, pressure)
		if dirty.Empty() {
			return nil
		}
		return []Rect{dirty}
	}
	dist := p.Dist(s.lastStamp)
	if !isFinite(dist) || dist <= 0.01 {
		s.lastRadius = r
		return nil
	}
	dirty := s.mixSegment(s.lastStamp, s.lastRadius, p, r, flow, pressure)
	s.travel += dist
	s.lastStamp = p
	s.lastRadius = r
	if dirty.Empty() {
		return nil
	}
	return []Rect{dirty}
}

// mixSegment 沿 a→b 盖一串章，和 stampNodeRects 的步长规则逐项对齐：
// minR=min(ra,rb)、step=max(0.8, minR*2*Spacing)、steps=floor(dist/step)，
// 至少 1 步；超 64 步改 1.5*minR，超 512 步截断。规则一改，重绘的混色结果就会变。
func (s *Stroke) mixSegment(a Pt, ra float64, b Pt, rb, flow, pressure float64) Rect {
	dist := b.Dist(a)
	if !isFinite(dist) || dist <= 0.01 {
		return Rect{}
	}
	minR := math.Min(ra, rb)
	if minR < 0.5 {
		minR = 0.5
	}
	step := math.Max(0.8, minR*2*s.Preset.Spacing)
	steps := int(dist / step)
	if steps > maxStampSteps {
		steps = int(dist / math.Max(0.8, minR*1.5))
	}
	if steps > hardMaxSteps {
		steps = hardMaxSteps
	}
	if steps < 1 {
		// 段比一个落章间距还短时也必须画：宽笔 + 高频小步的输入
		// 如果这里返回空，lastStamp 又每帧前移，笔迹会一直不落墨。
		steps = 1
	}
	s.LastSteps = steps
	if s.Tip == TipTriangle && s.Mix != nil && s.Mix.params.Pure {
		// 三角是一个固定朝向的图形，沿这一段从 a 平移到 b。
		// 直接把整段扫过的形状（两个三角的凸包）落一次，不按章距切碎；
		// 这样边缘不会出现一颗颗三角叠出来的折角。
		return s.sweepTriangle(a, ra, b, rb, flow, pressure)
	}
	var dirty Rect
	// 其他笔头沿线段盖圆章；起点 a 已经在上一段/起笔时盖过，这里从 1 开始只盖后面的采样。
	// 相邻两段在折点处共享 a 的章，自然叠住。这里没有角判断。
	for i := 1; i <= steps; i++ {
		t := float64(i) / float64(steps)
		px := lerp(a.X, b.X, t)
		py := lerp(a.Y, b.Y, t)
		rr := lerp(ra, rb, t)
		dirty = unionRect(dirty, s.mixDab(px, py, rr, flow, pressure))
	}
	return dirty
}

// sweepTriangle 把固定朝向的三角从 a 平移到 b，落它们扫过的整个凸包。
// 三角只是"图形移动"，没有方向旋转、没有折角判断、也没有接头补丁；
// 扫过的区域本身就是连续的，所以边缘不会再出现一颗颗三角叠出来的折角。
func (s *Stroke) sweepTriangle(a Pt, ra float64, b Pt, rb, flow, pressure float64) Rect {
	if s.Dst == nil || s.Mix == nil || ra < 0.25 || rb < 0.25 || flow <= 0.002 {
		return Rect{}
	}
	pa := TipTrianglePoints(a, ra)
	pb := TipTrianglePoints(b, rb)
	pts := append(append([]Pt{}, pa[:3]...), pb[:3]...)
	hull := hullPoints(pts)
	if len(hull) < 3 {
		return Rect{}
	}
	// 先在当前画布上取样、调色，和逐章落笔的顺序保持一致。
	s.mixFlush(true)
	paint := s.Mix.paint(mixSample{}, 1, pressure)
	soft := math.Max(ra, rb)*(1-clampF(s.Preset.Hardness, 0, 1)) + 0.5
	if soft < 0.5 {
		soft = 0.5
	}
	dst := s.Dst
	clip := dst.ClipRect()
	bound := BoundsOf(hull, 1)
	x0 := maxInt(clip.X, int(math.Floor(bound.X)))
	y0 := maxInt(clip.Y, int(math.Floor(bound.Y)))
	x1 := mini(clip.Right(), int(math.Ceil(bound.Right())))
	y1 := mini(clip.Bottom(), int(math.Ceil(bound.Bottom())))
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			cov := convexCover(hull, float64(x)+0.5, float64(y)+0.5, soft)
			if cov <= 0.002 {
				continue
			}
			mixLayPixel(dst, x, y, cov*flow, paint)
		}
	}
	if x1 <= x0 || y1 <= y0 {
		return Rect{}
	}
	return Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

// convexCover 是凸多边形对像素中心的覆盖率：先判在不在多边形内，
// 再取到各边的最小距离，按 soft 羽化。三角笔头原来用的也是同一套羽化规则。
func convexCover(pts []Pt, x, y, soft float64) float64 {
	if !pointInPolygon(x, y, pts) {
		return 0
	}
	minDist := math.Inf(1)
	for i := range pts {
		j := (i + 1) % len(pts)
		ex, ey := pts[j].X-pts[i].X, pts[j].Y-pts[i].Y
		l := math.Hypot(ex, ey)
		if l <= 1e-9 {
			continue
		}
		d := math.Abs(ex*(y-pts[i].Y)-ey*(x-pts[i].X)) / l
		if d < minDist {
			minDist = d
		}
	}
	if math.IsInf(minDist, 1) {
		return 0
	}
	return clampF(minDist/soft, 0, 1)
}

// hullPoints 返回给定点的凸包（单调链）。重复点会被自然去掉。
func hullPoints(ps []Pt) []Pt {
	if len(ps) < 3 {
		return nil
	}
	sort.Slice(ps, func(i, j int) bool {
		if ps[i].X == ps[j].X {
			return ps[i].Y < ps[j].Y
		}
		return ps[i].X < ps[j].X
	})
	cross := func(o, a, b Pt) float64 {
		return (a.X-o.X)*(b.Y-o.Y) - (a.Y-o.Y)*(b.X-o.X)
	}
	lower := make([]Pt, 0, len(ps))
	for _, p := range ps {
		for len(lower) >= 2 && cross(lower[len(lower)-2], lower[len(lower)-1], p) <= 0 {
			lower = lower[:len(lower)-1]
		}
		lower = append(lower, p)
	}
	upper := make([]Pt, 0, len(ps))
	for i := len(ps) - 1; i >= 0; i-- {
		p := ps[i]
		for len(upper) >= 2 && cross(upper[len(upper)-2], upper[len(upper)-1], p) <= 0 {
			upper = upper[:len(upper)-1]
		}
		upper = append(upper, p)
	}
	hull := append(lower[:len(lower)-1], upper[:len(upper)-1]...)
	if len(hull) < 3 {
		return nil
	}
	return hull
}

// mixDab 把一颗章塞进混色队列；队列满一批就取样、调色、落笔。
func (s *Stroke) mixDab(cx, cy, r, flow, pressure float64) Rect {
	if !isFinite(cx) || !isFinite(cy) || !isFinite(r) || !isFinite(flow) {
		return Rect{}
	}
	if r < 0.25 || flow <= 0.002 {
		return Rect{}
	}
	s.pending = append(s.pending, mixDab{X: cx, Y: cy, R: r, Flow: flow, Pressure: pressure})
	s.mixFlush(false)
	half := int(math.Ceil(r)) + 2
	return Rect{int(math.Floor(cx)) - half, int(math.Floor(cy)) - half, half * 2, half * 2}
}

// mixFlush 把队列里够一批的章落下去；force 收笔时把零头也落完。
func (s *Stroke) mixFlush(force bool) {
	for len(s.pending) > 0 {
		n := s.Mix.nextBatch(s.Preset.Hardness)
		if n > len(s.pending) {
			if !force {
				return
			}
			n = len(s.pending)
		}
		s.mixBatch(s.pending[:n])
		s.pending = s.pending[n:]
	}
}

// mixBatch 落一批章：先取这批覆盖像素的画布平均色，再算颜料色，最后逐章 blend。
// 普通画笔（Pure）跳过全部取样，成本就是一次覆盖率混合。
func (s *Stroke) mixBatch(dabs []mixDab) {
	dst := s.Dst
	var sm mixSample
	if s.Mix != nil && !s.Mix.params.Pure {
		sm = s.sampleCanvas(dabs)
	}
	n := len(dabs)
	paint := s.Mix.paint(sm, n, dabs[0].Pressure)
	hard := clampF(s.Preset.Hardness, 0, 1)
	for _, d := range dabs {
		// 极细笔尖（1px）按像素中心采样会落在圆周外，整颗章一个像素都不上。
		// 和 stampDisc 一样：r<0.75 直接落最近的像素。
		if d.R < 0.75 {
			x := int(math.Floor(d.X + 0.5))
			y := int(math.Floor(d.Y + 0.5))
			cov := clampF(d.Flow, 0.01, 1)
			mixLayPixel(dst, x, y, cov, paint)
			continue
		}
		soft := d.R*(1-hard) + 0.5
		if soft < 0.5 {
			soft = 0.5
		}
		tri := s.Tip == TipTriangle && s.Mix != nil && s.Mix.params.Pure
		var stamp triStamp
		reach := d.R + 1
		if tri {
			stamp = newTriStamp(d.R)
			reach = d.R*1.1 + 1
		}
		x0 := maxInt(0, int(math.Floor(d.X-reach)))
		y0 := maxInt(0, int(math.Floor(d.Y-reach)))
		x1 := mini(dst.W, int(math.Ceil(d.X+reach)))
		y1 := mini(dst.H, int(math.Ceil(d.Y+reach)))
		for y := y0; y < y1; y++ {
			dy := float64(y) + 0.5 - d.Y
			for x := x0; x < x1; x++ {
				dx := float64(x) + 0.5 - d.X
				if tri {
					cov := stamp.cover(dx, dy, soft) * d.Flow
					if cov <= 0.002 {
						continue
					}
					mixLayPixel(dst, x, y, cov, paint)
					continue
				}
				dist := math.Sqrt(dx*dx + dy*dy)
				if dist >= d.R+1 {
					continue
				}
				cov := clampF((d.R-dist)/soft, 0, 1) * d.Flow
				if cov <= 0.002 {
					continue
				}
				mixLayPixel(dst, x, y, cov, paint)
			}
		}
	}
}

// sampleCanvas 取这批章覆盖像素的平均色（预乘）。批次内同一像素只算一次。
// 大笔径按固定步长抽样（最多 4096 个像素），否则 500px 的笔一盖章就是 20 万次采样。
func (s *Stroke) sampleCanvas(dabs []mixDab) mixSample {
	var sm mixSample
	if len(dabs) == 0 {
		return sm
	}
	dst := s.Dst
	hard := clampF(s.Preset.Hardness, 0, 1)
	stride := 1
	if r := dabs[0].R; r > 40 {
		stride = int(math.Ceil(math.Sqrt(float64(len(dabs)) * math.Pi * r * r / 4096)))
		if stride < 1 {
			stride = 1
		}
	}
	var seen map[int]bool
	if len(dabs) > 1 {
		seen = map[int]bool{}
	}
	for _, d := range dabs {
		soft := d.R*(1-hard) + 0.5
		if soft < 0.5 {
			soft = 0.5
		}
		x0 := maxInt(0, int(math.Floor(d.X-d.R-1)))
		y0 := maxInt(0, int(math.Floor(d.Y-d.R-1)))
		x1 := mini(dst.W, int(math.Ceil(d.X+d.R+1)))
		y1 := mini(dst.H, int(math.Ceil(d.Y+d.R+1)))
		for y := y0; y < y1; y += stride {
			dy := float64(y) + 0.5 - d.Y
			for x := x0; x < x1; x += stride {
				dx := float64(x) + 0.5 - d.X
				dist := math.Sqrt(dx*dx + dy*dy)
				if dist >= d.R+1 {
					continue
				}
				if clampF((d.R-dist)/soft, 0, 1)*d.Flow <= 0.002 {
					continue
				}
				if seen != nil {
					idx := y*dst.W + x
					if seen[idx] {
						continue
					}
					seen[idx] = true
				}
				p := dst.Pix[y*dst.W+x]
				a := float64(uint8(p>>24)) / 255
				sm.sum[0] += float64(uint8(p>>16)) / 255 * a
				sm.sum[1] += float64(uint8(p>>8)) / 255 * a
				sm.sum[2] += float64(uint8(p)) / 255 * a
				sm.sum[3] += a
				sm.count++
			}
		}
	}
	return sm
}

// mixLayPixel 把预乘颜料按覆盖率 blend 到图层（直通 alpha 存储）。
func mixLayPixel(dst *Image, x, y int, cov float64, paint [4]float64) {
	if !dst.In(x, y) || cov <= 0 || paint[3] <= 0 {
		return
	}
	p := dst.Pix[y*dst.W+x]
	da := float64(uint8(p>>24)) / 255
	dr := float64(uint8(p>>16)) / 255 * da
	dg := float64(uint8(p>>8)) / 255 * da
	db := float64(uint8(p)) / 255 * da
	sa := cov * paint[3]
	inv := 1 - sa
	outA := paint[3]*cov + da*inv
	if outA <= 0 {
		dst.Pix[y*dst.W+x] = 0
		return
	}
	r := (paint[0]*cov + dr*inv) / outA
	g := (paint[1]*cov + dg*inv) / outA
	b := (paint[2]*cov + db*inv) / outA
	dst.Pix[y*dst.W+x] = uint32(uint8(clampF(outA, 0, 1)*255+.5))<<24 |
		uint32(uint8(clampF(r, 0, 1)*255+.5))<<16 |
		uint32(uint8(clampF(g, 0, 1)*255+.5))<<8 |
		uint32(uint8(clampF(b, 0, 1)*255+.5))
}

// MixReplay 把一条混合画笔 Item 重画到图层上。落章顺序、步长、压力全部取自 Item，
// 所以撤销后重建的结果和当初手绘一致。
func MixReplay(layer *Image, it *Item) Rect {
	if layer == nil || !layer.Valid() || len(it.Points) == 0 {
		return Rect{}
	}
	p := DefaultMixParams()
	if it.MixSet {
		p = MixParams{Blend: it.MixBlend, Dilution: it.MixDilution, Persistence: it.MixPersist}
	}
	return replayWetStroke(layer, it, p, BrushMixer)
}

// WetReplay 是普通画笔（墨水笔）的重放：同一串落章，只是不混色。
func WetReplay(layer *Image, it *Item) Rect {
	if layer == nil || !layer.Valid() || len(it.Points) == 0 {
		return Rect{}
	}
	return replayWetStroke(layer, it, MixParams{Pure: true}, BrushInk)
}

func replayWetStroke(layer *Image, it *Item, p MixParams, kind BrushKind) Rect {
	w := it.Width
	if w < 1 {
		w = 1
	}
	s := NewStroke(NewMask(1, 1), layer, 0, 0, kind, it.Color, w, PressureSettings{}, it.Seed)
	s.Tip = TipShape(it.Tip)
	s.Opacity = float64(it.Alpha()) / 255
	if s.Opacity <= 0 {
		return Rect{}
	}
	s.Mix = NewMixer(p, it.Color)
	var box Rect
	prev := it.Points[0]
	prevR := w / 2
	// 起始章用第一个节点的宽度，不能用最后一个：压力起笔可能只有 1%，
	// 若用最后一颗的宽度重建，手绘很细的起笔撤销后会变成整条粗笔。
	if len(it.Widths) > 0 && it.Widths[0] > 0 {
		prevR = it.Widths[0] / 2
	}
	prevP := 1.0
	if len(it.Pressures) > 0 {
		prevP = it.Pressures[0]
	}
	flow := s.Preset.FlowForPressure(prevP) * s.Opacity
	box = unionRect(box, s.mixDab(prev.X, prev.Y, prevR, flow, prevP))
	s.lastStamp = prev
	s.lastRadius = prevR
	s.stampSet = true
	for i := 1; i < len(it.Points); i++ {
		cur := it.Points[i]
		r := prevR
		if i < len(it.Widths) && it.Widths[i] > 0 {
			r = it.Widths[i] / 2
		}
		press := 1.0
		if i < len(it.Pressures) {
			press = it.Pressures[i]
		}
		flow = s.Preset.FlowForPressure(press) * s.Opacity
		box = unionRect(box, s.mixSegment(prev, prevR, cur, r, flow, press))
		s.lastStamp = cur
		s.lastRadius = r
		prev, prevR, prevP = cur, r, press
	}
	s.mixFlush(true)
	return box
}
