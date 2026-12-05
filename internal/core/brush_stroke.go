package core

// 笔画渲染：沿路径按固定间距盖章（stamp），覆盖率写入笔迹遮罩，
// 同时把增量合成到标注层，保证实时预览不重复加深。

// Mask 是单通道覆盖率遮罩，与标注层同尺寸。
type Mask struct {
	W, H int
	Cov  []uint8
}

func NewMask(w, h int) *Mask {
	return &Mask{W: w, H: h, Cov: make([]uint8, w*h)}
}

func (m *Mask) Reset(w, h int) {
	if m.W != w || m.H != h {
		m.W, m.H = w, h
		m.Cov = make([]uint8, w*h)
		return
	}
	clear(m.Cov)
}

func (m *Mask) At(x, y int) uint8 {
	if x < 0 || y < 0 || x >= m.W || y >= m.H {
		return 0
	}
	return m.Cov[y*m.W+x]
}

// hash01 是稳定的伪随机噪声，坐标不变则值不变，避免铅笔颗粒闪烁。
func hash01(x, y int, seed uint32) float64 {
	h := uint32(x)*374761393 + uint32(y)*668265263 + seed*2246822519
	h ^= h >> 13
	h *= 1274126177
	h ^= h >> 16
	return float64(h&0xFFFF) / 65535
}

// Stroke 是一次进行中的笔画。
type Stroke struct {
	Preset    BrushPreset
	Color     Color
	BaseWidth float64
	Mask      *Mask
	Dst       *Image // 标注层；nil 时只写遮罩
	OffsetX   int
	OffsetY   int
	Seed      uint32
	Tip       TipShape // 笔头形状：圆形（默认）/ 三角

	stab       *Stabilizer
	lastStamp  Pt
	lastRadius float64
	stampSet   bool
	started    bool
	travel     float64
	taperLen   float64
	// PressureOn 为 false 时忽略压感，按标称宽度画（用于重绘已保存的逐点线宽）。
	PressureOn bool
	// Opacity 是整支笔的不透明度（0..1），乘在单次盖章覆盖率上。
	Opacity float64
	// LastSteps 记录最近一次采样实际盖了几个章，测试和诊断用。
	LastSteps int
	// Mix 非空时走混合画笔分支：每颗章先取笔下方画布平均色，再按混色参数落笔。
	Mix     *Mixer
	pending []mixDab
	// mixPath 记录混合画笔真正落过的采样节点（稳定器输出，不是原始鼠标点）。
	// 手绘和重绘必须用同一串节点，否则撤销一次混色结果就会变。
	mixPath []MixNode
	// lastDirX/Y 是上一段运笔方向，三角笔头在折点补圆角接头时用来判断是否转向。
	lastDirX, lastDirY float64
	dirSet             bool
}

func NewStroke(mask *Mask, dst *Image, offsetX, offsetY int, kind BrushKind, c Color, width float64, ps PressureSettings, seed uint32) *Stroke {
	p := Preset(kind)
	s := &Stroke{
		Preset:     p,
		Color:      c,
		BaseWidth:  maxF(1, width),
		Mask:       mask,
		Dst:        dst,
		OffsetX:    offsetX,
		OffsetY:    offsetY,
		Seed:       seed,
		stab:       NewStabilizer(ps),
		PressureOn: true,
		Opacity:    1,
	}
	// 普通画笔画（墨水笔）走"湿笔"链路：和混合画笔同一套落章/覆盖率/叠加，
	// 只是不取画布色、不混色。这样两者手感一致，撤销重放也逐像素对得上。
	if p.Kind == BrushInk {
		s.Mix = NewMixer(MixParams{Pure: true}, c)
	}
	return s
}

func (s *Stroke) pressureActive() bool { return s.stab.Settings().Enabled } // Begin 落笔，返回需要重绘的区域（标注层坐标）。
func (s *Stroke) Begin(p Pt, pressure float64, t int64) Rect {
	sm := RawSample{P: p, Pressure: normalizePressure(pressure, s.pressureActive()), Time: t}
	nodes := s.stab.Begin(sm)
	s.started = true
	s.travel = 0
	s.taperLen = maxF(6, s.BaseWidth*3*s.Preset.Taper)
	var dirty Rect
	for _, n := range nodes {
		r := s.stampNode(n.P, n.Pressure, 1.0)
		dirty = unionRect(dirty, r)
	}
	return dirty
}

// Move 追加采样（兼容旧调用），返回本次脏区的包围盒。
func (s *Stroke) Move(p Pt, pressure float64, t int64) Rect {
	return unionRects(s.MoveRects(p, pressure, t))
}

// MoveRects 追加采样，按盖章分组返回多个小脏区。
// 一次事件跨几百像素时，若只返回包围盒，4K 下会把整条斜线扫过的矩形都重绘。
func (s *Stroke) MoveRects(p Pt, pressure float64, t int64) []Rect {
	if !s.started {
		return []Rect{s.Begin(p, pressure, t)}
	}
	sm := RawSample{P: p, Pressure: normalizePressure(pressure, s.pressureActive()), Time: t}
	nodes := s.stab.Push(sm)
	var rects []Rect
	for _, n := range nodes {
		rects = append(rects, s.stampNodeRects(n.P, n.Pressure, 1.0)...)
	}
	return rects
}

// End 收笔，补齐尾段。
func (s *Stroke) End(p *Pt, pressure float64, t int64) Rect {
	if !s.started {
		return Rect{}
	}
	var end *RawSample
	if p != nil {
		sm := RawSample{P: *p, Pressure: normalizePressure(pressure, s.pressureActive()), Time: t}
		end = &sm
	}
	nodes := s.stab.Finish(end)
	var dirty Rect
	for _, n := range nodes {
		r := s.stampNode(n.P, n.Pressure, 1.0)
		dirty = unionRect(dirty, r)
	}
	// 混合画笔攒着的最后一小批章要在收笔时落完，否则笔尾会缺一节颜色。
	if s.Mix != nil {
		s.mixFlush(true)
	}
	s.started = false
	return dirty
}

func normalizePressure(v float64, enabled bool) float64 {
	if !enabled {
		return 1
	}
	if v <= 0 {
		return 0
	}
	return clampF(v, 0, 1)
}

// LastDiameter 返回最近一次盖章的直径。
func (s *Stroke) LastDiameter() float64 {
	if s.lastRadius > 0 {
		return s.lastRadius * 2
	}
	return s.BaseWidth
}

// maxStampSteps 是正常笔速下的盖章步数上限；超过它就把步长拉伸到 1.5r（圆章仍重叠，不断线）。
// hardMaxSteps 是丢事件/瞬移时的绝对上限，防止单次采样把队列压死。
const (
	maxStampSteps = 64
	hardMaxSteps  = 512
)

// stampNode 在一次采样点盖章，返回脏区包围盒（兼容旧调用）。
func (s *Stroke) stampNode(p Pt, pressure float64, taper float64) Rect {
	return unionRects(s.stampNodeRects(p, pressure, taper))
}

// stampNodeRects 盖章并按 4 个章一组返回小脏区，避免长距离事件的包围盒膨胀。
func (s *Stroke) stampNodeRects(p Pt, pressure float64, taper float64) []Rect {
	r := s.Preset.SizeForPressure(pressure, s.BaseWidth) / 2
	if !isFinite(r) {
		return nil
	}
	if r <= 0 || r < 0.25 {
		return nil
	}
	if r > 300 {
		r = 300
	}
	if taper < 1 {
		r *= taper
	}
	if s.travel < s.taperLen && s.Preset.Taper > 0 {
		k := 0.45 + 0.55*(s.travel/s.taperLen)
		r *= k
	}
	flow := s.Preset.FlowForPressure(pressure) * s.Opacity

	// 混合画笔不走遮罩：章要一颗一颗按"落章时的画布"调色落笔，
	// 所以整段交给 mixNode，它用同一套步长规则生成章。
	if s.mixMode() {
		s.mixPath = append(s.mixPath, MixNode{P: p, R: r, Pressure: pressure})
		return s.mixNode(p, r, flow, pressure)
	}

	var out []Rect
	var group Rect
	groupN := 0
	add := func(rr Rect) {
		if rr.Empty() {
			return
		}
		if group.Empty() {
			group = rr
		} else {
			group = group.Union(rr)
		}
		groupN++
		if groupN >= 4 {
			out = append(out, group)
			group, groupN = Rect{}, 0
		}
	}
	if !s.stampSet {
		s.lastStamp = p
		s.lastRadius = r
		s.stampSet = true
		rr := s.stampAt(p.X, p.Y, r, flow)
		if !rr.Empty() {
			out = append(out, rr)
		}
		return out
	}

	dist := p.Dist(s.lastStamp)
	if !isFinite(dist) || dist <= 0.01 {
		s.lastRadius = r
		return nil
	}
	// 步长按"本段最细半径"算，否则起笔阶段半径只有 1px，章间距却按末端的 1.7px 拉伸，会画成虚线
	rEff := s.effectiveRadius(r)
	minR := rEff
	if s.lastRadius < minR {
		minR = s.lastRadius
	}
	if minR < 0.5 {
		minR = 0.5
	}
	step := maxF(0.8, minR*2*s.Preset.Spacing)
	if step < 0.8 {
		step = 0.8
	}
	steps := int(dist / step)
	if steps > maxStampSteps {
		// 步长拉伸到 1.5×最细半径：章直径 2r，相邻章仍有重叠，不会画成虚线
		stepLen := maxF(0.8, minR*1.5)
		steps = int(dist / stepLen)
	}
	if steps > hardMaxSteps {
		steps = hardMaxSteps
	}
	s.LastSteps = steps
	if steps < 1 {
		// 距离太短，只更新目标半径，等下一次采样再盖章。
		s.lastRadius = r
		return nil
	}
	travel0 := s.travel
	for i := 1; i <= steps; i++ {
		t := float64(i) / float64(steps)
		px := lerp(s.lastStamp.X, p.X, t)
		py := lerp(s.lastStamp.Y, p.Y, t)
		rr := lerp(s.lastRadius, r, t)
		// 收尖因子沿路径渐变，而不是整段都用起点的 0.45
		if tp := travel0 + dist*t; tp < s.taperLen && s.Preset.Taper > 0 {
			rr *= 0.45 + 0.55*(tp/s.taperLen)
		}
		add(s.stampAt(px, py, rr, flow))
	}
	if !group.Empty() {
		out = append(out, group)
	}
	s.travel = travel0 + dist
	s.lastStamp = p
	s.lastRadius = r
	return out
}

// effectiveRadius 返回考虑起笔收尖后的实际半径。
func (s *Stroke) effectiveRadius(r float64) float64 {
	if s.travel < s.taperLen && s.Preset.Taper > 0 {
		return r * (0.45 + 0.55*(s.travel/s.taperLen))
	}
	return r
}

// stampAt 在给定中心盖一个圆章。
func (s *Stroke) stampAt(cx, cy, r, flow float64) Rect {
	if s.Preset.Kind == BrushTone {
		return s.stampTone(cx, cy, r, flow)
	}
	return s.stampDisc(cx, cy, r, flow)
}

// stampTone 是网点笔的盖章：在半径 r 内按 45° 网屏排一串实心小点。
func (s *Stroke) stampTone(cx, cy, r, flow float64) Rect {
	if !isFinite(cx) || !isFinite(cy) || !isFinite(r) || !isFinite(flow) {
		return Rect{}
	}
	if r < 1 {
		return Rect{}
	}
	pitch := maxF(2.0, r*0.55)
	dotR := maxF(0.8, r*0.26)
	const c45, s45 = 0.7071068, 0.7071068
	n := int(r/pitch) + 1
	var dirty Rect
	for j := -n; j <= n; j++ {
		for i := -n; i <= n; i++ {
			ox := float64(i) * pitch
			oy := float64(j) * pitch
			px := cx + ox*c45 - oy*s45
			py := cy + ox*s45 + oy*c45
			ddx := px - cx
			ddy := py - cy
			if ddx*ddx+ddy*ddy > r*r {
				continue
			}
			dirty = unionRect(dirty, s.stampDisc(px, py, dotR, flow))
		}
	}
	return dirty
}

func (s *Stroke) stampDisc(cx, cy, r, flow float64) Rect {
	if !isFinite(cx) || !isFinite(cy) || !isFinite(r) || !isFinite(flow) {
		return Rect{}
	}
	if r <= 0 {
		return Rect{}
	}
	// 直径 1px 时，像素中心采样会落在圆周外（r=0.5 时最近像素中心距离约 0.707），
	// 整颗章会一个像素都不上。极细笔尖直接落一个最近像素；
	// r>=0.75 仍走正常圆章，否则密集小章会因取整漏掉中间像素、画成虚线。
	if r < 0.75 {
		px := int(floor(cx + 0.5))
		py := int(floor(cy + 0.5))
		if px < 0 || py < 0 || px >= s.Mask.W || py >= s.Mask.H {
			return Rect{}
		}
		cov := clampF(flow, 0.01, 1)
		ci := py*s.Mask.W + px
		old := s.Mask.Cov[ci]
		nv := maxF(float64(old), cov*255)
		nv8 := uint8(clampF(nv, 0, 255))
		if nv8 <= old {
			return Rect{}
		}
		s.Mask.Cov[ci] = nv8
		if s.Dst != nil && s.Color.A > 0 {
			s.Dst.BlendCoverage(px+s.OffsetX, py+s.OffsetY, s.Color, nv8-old)
		}
		return Rect{px, py, 1, 1}.Add(-2, -2, 4, 4)
	}
	// 直径小于 0.5px 的章落在屏幕上不到一个像素，按"不出墨"处理：
	// 这是最小压力能真正到 0px 的第二道闸（第一道是 SizeForPressure）。
	if r < 0.25 {
		return Rect{}
	}
	hard := clampF(s.Preset.Hardness, 0, 1)
	soft := r*(1-hard) + 0.5
	if soft < 0.5 {
		soft = 0.5
	}
	x0 := maxInt(0, int(floor(cx-r-1)))
	y0 := maxInt(0, int(floor(cy-r-1)))
	x1 := mini(s.Mask.W, int(ceil(cx+r+1)))
	y1 := mini(s.Mask.H, int(ceil(cy+r+1)))
	var dirty Rect
	for y := y0; y < y1; y++ {
		dy := float64(y) + 0.5 - cy
		for x := x0; x < x1; x++ {
			dx := float64(x) + 0.5 - cx
			d := sqrt(dx*dx + dy*dy)
			if d >= r+1 {
				continue
			}
			cov := clampF((r-d)/soft, 0, 1)
			cov *= flow
			if s.Preset.Grain > 0 {
				// 颗粒必须按「图层绝对坐标」取噪声：重放时遮罩原点在包围盒左上角，
				// 若用遮罩局部坐标，同一条笔重画一次颗粒就换一套（实时与重放的笔迹对不上）。
				gx := x + s.OffsetX
				gy := y + s.OffsetY
				g := hash01(gx+gy*7919, gy, s.Seed)
				cov *= 1 - s.Preset.Grain*(1-g)*0.9
			}
			if cov <= 0.002 {
				continue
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
			if nv8 <= old {
				continue
			}
			s.Mask.Cov[ci] = nv8
			if s.Dst != nil && s.Color.A > 0 {
				delta := nv8 - old
				s.Dst.BlendCoverage(x+s.OffsetX, y+s.OffsetY, s.Color, delta)
			}
			dirty = unionRect(dirty, Rect{x, y, 1, 1})
		}
	}
	if dirty.Empty() {
		return dirty
	}
	return dirty.Add(-2, -2, 4, 4)
}

// Bounds 返回遮罩的非空包围盒，供收笔后做精确重绘。
func (s *Stroke) Bounds() Rect {
	minX, minY := s.Mask.W, s.Mask.H
	maxX, maxY := -1, -1
	for y := 0; y < s.Mask.H; y++ {
		row := s.Mask.Cov[y*s.Mask.W : (y+1)*s.Mask.W]
		for x, v := range row {
			if v == 0 {
				continue
			}
			if x < minX {
				minX = x
			}
			if x > maxX {
				maxX = x
			}
			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
		}
	}
	if maxX < 0 {
		return Rect{}
	}
	return Rect{minX, minY, maxX - minX + 1, maxY - minY + 1}
}

func unionRects(rs []Rect) Rect {
	var u Rect
	for _, r := range rs {
		if u.Empty() {
			u = r
		} else if !r.Empty() {
			u = u.Union(r)
		}
	}
	return u
}

func unionRect(a, b Rect) Rect {
	if a.Empty() {
		return b
	}
	if b.Empty() {
		return a
	}
	return a.Union(b)
}
