package core

// 压感稳定器：数学与 PhotoCraft 的 TabletPressureFilter / picSSS 的 InputFilter /
// SnapClick 的 AnnotationInputStabilizer 一致——三层递进：
//   1. dead zone 与 maximum pressure 归一化到 16 位
//   2. SAI 式压力曲线 rise/(rise + elasticity*(1-x)^1.19)
//   3. 压力与坐标各自做因果滑动平均（只用已经收到的采样，不做前瞻，因此不引入延迟）

const (
	PressureMax16 = 65535
	// PressureFloor16 是 PhotoCraft 的落笔下限：任何非零压力都不会细成 0。
	PressureFloor16 = 66
)

// PressureSettings 是压感链路的全部可调参数。
type PressureSettings struct {
	Enabled          bool
	MaximumPressure  float64 // 笔尖自身最大压力归一化，0.001..1
	DeadZone         float64 // 起笔死区，0..(max-1/65535)
	Elasticity       float64 // 曲线软硬，0.1..16，越大越"软"
	CoordinateWindow int     // 坐标平滑窗口 1..16
	PressureWindow   int     // 压力平滑窗口 1..16
}

// DefaultPressureSettings 对齐 picSSS 画板的默认手感（deadZone 0.06 / elasticity 4.24 / 平滑 8）。
func DefaultPressureSettings() PressureSettings {
	return PressureSettings{
		Enabled:          true,
		MaximumPressure:  1.0,
		DeadZone:         0.06,
		Elasticity:       4.24,
		CoordinateWindow: 8,
		PressureWindow:   5,
	}
}

// Clamped 修正越界参数，保证后续整数运算安全。
func (s PressureSettings) Clamped() PressureSettings {
	def := DefaultPressureSettings()
	mp := s.MaximumPressure
	if !isFinite(mp) {
		mp = def.MaximumPressure
	}
	mp = clampF(mp, 0.001, 1.0)
	dz := s.DeadZone
	if !isFinite(dz) {
		dz = 0
	}
	dz = clampF(dz, 0, maxF(mp-1.0/65535.0, 0))
	el := s.Elasticity
	if !isFinite(el) {
		el = def.Elasticity
	}
	cw := s.CoordinateWindow
	if cw < 1 {
		cw = 1
	}
	if cw > 16 {
		cw = 16
	}
	pw := s.PressureWindow
	if pw < 1 {
		pw = 1
	}
	if pw > 16 {
		pw = 16
	}
	return PressureSettings{s.Enabled, mp, dz, clampF(el, 0.1, 16), cw, pw}
}

// RawSample 是一次原始输入采样。
type RawSample struct {
	P        Pt
	Pressure float64 // 0..1，鼠标恒为 1
	Time     int64
}

// pressureCurve 复刻 SAI 的压力响应：低压力段更细腻，高压力段趋近满宽。
func pressureCurve(v int, elasticity float64) int {
	if v <= 0 || v >= PressureMax16 {
		return clampI(v, 0, PressureMax16)
	}
	x := float64(v) / PressureMax16
	rise := pow(x, 0.92)
	fall := elasticity * pow(1.0-x, 1.19)
	return clampI(iround(rise/(rise+fall)*PressureMax16), 0, PressureMax16)
}

// pressureCurveFloat 供 UI 画曲线预览使用。
func PressureCurve(p, elasticity float64) float64 {
	p = clampF(p, 0, 1)
	if p <= 0 {
		return 0
	}
	if p >= 1 {
		return 1
	}
	rise := pow(p, 0.92)
	fall := elasticity * pow(1.0-p, 1.19)
	return rise / (rise + fall)
}

type filter16 struct {
	history [16]int
	index   int
	count   int
}

func (f *filter16) Clear() { f.index, f.count = 0, 0 }

func (f *filter16) Apply(input, window int) int {
	previous := mini(window-1, f.count)
	sum := input
	for offset := 0; offset < previous; offset++ {
		sum += f.history[(f.index+15-offset)&15]
	}
	used := previous + 1
	f.history[f.index] = input
	f.index = (f.index + 1) & 15
	if f.count < 16 {
		f.count++
	}
	return (sum + used - 1) / used
}

type curveNode struct {
	X, Y, Pressure int
	S              RawSample
}

// Stabilizer 把原始指针采样变换成稳定的、带压感的笔画节点。
type Stabilizer struct {
	settings PressureSettings
	x, y, p  filter16
	lastRaw  *RawSample
	lastOut  *curveNode
	begun    bool
}

func NewStabilizer(s PressureSettings) *Stabilizer {
	return &Stabilizer{settings: s.Clamped()}
}

func (s *Stabilizer) Settings() PressureSettings { return s.settings }

func (s *Stabilizer) SetSettings(v PressureSettings) { s.settings = v.Clamped() }

func (s *Stabilizer) Reset() {
	s.x.Clear()
	s.y.Clear()
	s.p.Clear()
	s.lastRaw = nil
	s.lastOut = nil
	s.begun = false
}

// Begin 落下第一笔，立即返回一个点（首点不做延迟）。
func (s *Stabilizer) Begin(sm RawSample) []RawSample {
	s.Reset()
	s.begun = true
	s.lastRaw = &sm
	n := s.filtered(sm)
	s.lastOut = &n
	return []RawSample{n.S}
}

// Push 追加一个采样，返回本次真正要落笔的节点（可能为空）。
func (s *Stabilizer) Push(sm RawSample) []RawSample {
	if !s.begun {
		return nil
	}
	s.lastRaw = &sm
	n := s.filtered(sm)
	if s.lastOut != nil && s.lastOut.X == n.X && s.lastOut.Y == n.Y && s.lastOut.Pressure == n.Pressure {
		return nil
	}
	s.lastOut = &n
	return []RawSample{n.S}
}

// Finish 收笔；传入终点可补齐最后一段。
func (s *Stabilizer) Finish(end *RawSample) []RawSample {
	if !s.begun {
		return nil
	}
	var out []RawSample
	if end != nil {
		same := s.lastRaw != nil && s.lastRaw.P == end.P && s.lastRaw.Pressure == end.Pressure
		if !same {
			out = append(out, s.Push(*end)...)
		}
	}
	// 坐标平滑会让笔迹尾部落后于真实抬笔位置，补一个零压力点把最后一段拉直。
	if s.settings.Enabled && s.settings.CoordinateWindow > 1 && len(out) <= 4 && s.lastRaw != nil {
		tail := *s.lastRaw
		tail.Pressure = 0
		out = append(out, s.Push(tail)...)
	}
	s.Reset()
	return out
}

// PressureNow 返回最近一次输出的压力，供笔头预览使用。
func (s *Stabilizer) PressureNow() float64 {
	if s.lastOut == nil {
		return 1
	}
	return float64(s.lastOut.Pressure) / PressureMax16
}

func (s *Stabilizer) filtered(sm RawSample) curveNode {
	cfg := s.settings
	max16 := maxInt(1, iround(cfg.MaximumPressure*PressureMax16))
	dead16 := mini(max16-1, iround(cfg.DeadZone*PressureMax16))
	raw16 := iround(clampF(sm.Pressure, 0, 1) * PressureMax16)
	if raw16 > max16 {
		raw16 = max16
	}
	mapped := 0
	if raw16 > dead16 {
		mapped = mini(PressureMax16, (raw16-dead16)*PressureMax16/maxInt(1, max16-dead16))
	}
	curved := pressureCurve(mapped, cfg.Elasticity)
	pressure := s.p.Apply(curved, cfg.PressureWindow)
	// 任何非零原始压力都不能被死区/平滑吞成 0：
	// 抬笔是 raw16==0，而轻落笔 raw16>0。保留 1/65535 让笔头走 1px 下限，
	// 否则用户最轻一档会“不出墨”，看起来像最小压力不是 1px。
	if pressure <= 0 && raw16 > 0 {
		pressure = 1
	}
	x := s.x.Apply(iround(sm.P.X*256), cfg.CoordinateWindow)
	y := s.y.Apply(iround(sm.P.Y*256), cfg.CoordinateWindow)
	ns := sm
	ns.P = Pt{float64(x) / 256, float64(y) / 256}
	ns.Pressure = float64(pressure) / PressureMax16
	return curveNode{X: x, Y: y, Pressure: pressure, S: ns}
}

func isFinite(v float64) bool { return v == v && v > -1e300 && v < 1e300 }
