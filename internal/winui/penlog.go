package winui

// 笔识别与压力输入记录：始终开启，不依赖 SKETCHSHOT_TRACE。
//
// 目的：压感出问题时不用再复现一次去抓 trace，只要把 exe 旁的 pen-input.log
// 发出来，就能看到最近 20 笔分别被识别成什么（笔 / 鼠标 / 触摸 / WinTab 认回），
// 每一笔实际使用的压力通道，以及 Pointer/WinTab 两侧的原始状态。
//
// 文件里的 20 笔跨进程保留：启动时先读旧文件里的笔迹块，新笔追加在后面，
// 超过 20 笔淘汰最旧的一笔。采样只在内存里追加少量计数，抬笔后由后台
// goroutine 整体重写文件，消息循环里没有文件 IO。

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"sketchshot/internal/app"
)

const (
	penLogName        = "pen-input.log"
	penLogKeep        = 20
	penLogCurvePoints = 48
	penCurveCap       = 4096
)

// processStart 是日志头里的“进程启动”时间，包初始化时刻足够精确。
var processStart = time.Now()

// penLogPathOverride 只给测试用；为空时日志按 exe 同级解析。
var penLogPathOverride string

// penStrokeRecord 一笔的识别与压力数据。进行中由 Window 累加，抬笔后整笔交给日志。
type penStrokeRecord struct {
	seq         int
	start       time.Time
	dur         time.Duration
	path        string // Pointer / WM_MOUSE
	pointerID   uint32
	pointerType uint32
	// 按下和最后一次事件的 POINTER_INFO.PointerFlags，区分“接触”与“悬停”。
	pointerFlags     uint32
	pointerFlagsLast uint32

	kind string // 笔 / 笔（WinTab 认回） / 鼠标 / 触摸
	via  string // 识别依据

	// 按下时 GetPointerPenInfo 的原始结果；后面的样本再累计统计。
	penOK          bool
	penMask        uint32
	penRawPressure uint32
	penFlags       uint32
	penMaskAny     uint32
	inkSamples     int
	inkFails       int
	inkMaskSamples int
	inkPositive    int
	inkRawMin      uint32
	inkRawMax      uint32
	inkRawLast     uint32

	// WinTab 侧状态：上下文、按下时采样，以及整笔收到的包。
	wintab         bool
	wintabDisabled bool
	wtDevice       uint32
	wtMsgBase      uint32
	wtPktData      uint32
	wtNearDown     bool
	wtDownDown     bool
	wtPressureDown float64
	wtAgeDownMs    int64

	wtMsgCalls   int
	wtPackets    int
	wtEmpty      int
	wtPolled     int
	wtDownPkts   int
	wtNearPkts   int
	wtRawMin     uint32
	wtRawMax     uint32
	wtFirst      [16]uint32
	wtLast       [16]uint32
	wtHasRaw     bool
	wtSeed       bool // 首包在起笔前已被轮询取走，这里补记
	mouseIgnored int

	dabFixed bool // 这一笔的首针被程序固定过（笔固定 0.01）
	firstDab float64

	samples     int
	statN       int // 去掉固定首针后的统计样本数
	sum         float64
	min         float64
	max         float64
	last        float64
	srcWT       int
	srcInk      int
	srcMouse    int
	srcFallback int

	curve  []float64 // 完整笔压曲线，超过上限后隔点抽稀
	x0, y0 float64
	x1, y1 float64
	note   string
}

// add 记录一次实际送到画板的压力，并按来源计数。
func (s *penStrokeRecord) add(p float64, src string) {
	s.samples++
	s.last = p
	s.addCurve(p)
	switch src {
	case "WT":
		s.srcWT++
	case "Ink":
		s.srcInk++
	case "鼠标":
		s.srcMouse++
	default:
		s.srcFallback++
	}
	// 起笔首针是程序固定值（笔 0.01），放不进真实压力统计，否则每笔最小值恒为 .010。
	if s.samples == 1 && s.dabFixed {
		s.firstDab = p
		return
	}
	s.statN++
	s.sum += p
	if s.statN == 1 || p < s.min {
		s.min = p
	}
	if p > s.max {
		s.max = p
	}
}

// addCurve 保存完整笔压曲线。超过 4096 个采样时隔点抽稀一半，
// 长时间连笔也不会把内存和格式化文本撑爆。
func (s *penStrokeRecord) addCurve(p float64) {
	if len(s.curve) < penCurveCap {
		s.curve = append(s.curve, p)
		return
	}
	half := len(s.curve) / 2
	for i := 0; i < half; i++ {
		s.curve[i] = s.curve[i*2]
	}
	s.curve = s.curve[:half]
	s.curve = append(s.curve, p)
}

// notePointer 累计 Pointer 侧笔信息：驱动有没有给 Mask 压力位、
// 有多少帧真正带正压力，以及原始压力范围。即使最终按鼠标处理也要记，
// 远程日志才能区分“驱动看得到笔但压力为 0”和“连笔信息都没有”。
func (s *penStrokeRecord) notePointer(pen pointerPenInfo, ok bool, flags uint32) {
	s.pointerFlagsLast = flags
	if !ok {
		s.inkFails++
		return
	}
	s.inkSamples++
	s.penMaskAny |= pen.PenMask
	if pen.PenMask&penMaskPressure != 0 {
		s.inkMaskSamples++
		if pen.Pressure > 0 {
			s.inkPositive++
		}
	}
	if s.inkSamples == 1 || pen.Pressure < s.inkRawMin {
		s.inkRawMin = pen.Pressure
	}
	if pen.Pressure > s.inkRawMax {
		s.inkRawMax = pen.Pressure
	}
	s.inkRawLast = pen.Pressure
}

// noteWintab 记录整笔过程中驱动真正交给本进程的 WinTab 包。
// 首包和末包的 16 个 word 会原样写进日志：w0 低位是 proximity，
// w7 低位是笔尖接触，w11 是 Wacom 驱动的原始压力。
func (s *penStrokeRecord) noteWintab(raw wtRawPacket, down, near bool) {
	if !s.wtHasRaw {
		s.wtFirst = raw.Words
		s.wtLast = raw.Words
		s.wtHasRaw = true
		s.wtRawMin = raw.Pressure
		s.wtRawMax = raw.Pressure
	} else {
		s.wtLast = raw.Words
		if raw.Pressure < s.wtRawMin {
			s.wtRawMin = raw.Pressure
		}
		if raw.Pressure > s.wtRawMax {
			s.wtRawMax = raw.Pressure
		}
	}
	s.wtPackets++
	if down {
		s.wtDownPkts++
	}
	if near {
		s.wtNearPkts++
	}
}

// penLogEnv 是打开窗口时的 WinTab 环境快照。设备列表和上下文信息只在这里
// 查一次驱动，不跟着每一笔重复查询。
type penLogEnv struct {
	wintabReady       bool
	wintabDisabled    bool
	ctx               wtContextInfo
	devices           []wtDeviceInfo
	mouseInPointer    bool
	captureFallback   bool
	wintabDLL         string
	wintabSelection   string
	wintabConflict    bool
	inputMode         string
	inkEnabled        bool
	overlayForeground bool
	overlayFocus      bool
}

// penLogHeader 是文件头的环境信息。
type penLogHeader struct {
	version string
	started time.Time
	exe     string
	cwd     string
	env     penLogEnv
}

type penLogState struct {
	startOnce sync.Once
	writeMu   sync.Mutex // 串行化落盘，保证后写的永远是最新的整份文本
	mu        sync.Mutex // 保护下面的字段

	seq     int
	entries []string // 每笔的完整文本块，最近 20 笔
	text    string
	path    string

	env penLogEnv
	exe string
	cwd string

	kick chan struct{}
}

var penLog = &penLogState{kick: make(chan struct{}, 1)}

func (l *penLogState) ensure() {
	l.startOnce.Do(func() {
		l.path = resolvePenLogPath()
		// 接上上一次运行留下的笔迹块，日志跨进程仍保留最近 20 笔。
		l.entries, l.seq = loadPenEntries(l.path)
		if exe, err := os.Executable(); err == nil {
			l.exe = exe
		}
		if cwd, err := os.Getwd(); err == nil {
			l.cwd = cwd
		}
		go l.writeLoop()
	})
}

// noteEnv 更新日志头的设备信息并立即重写一次文件（即使还没有笔迹也先创建文件）。
func (l *penLogState) noteEnv(env penLogEnv) {
	l.ensure()
	l.mu.Lock()
	l.env = env
	l.text = l.renderLocked()
	l.mu.Unlock()
	l.requestWrite()
}

func (l *penLogState) nextSeq() int {
	l.ensure()
	l.mu.Lock()
	l.seq++
	n := l.seq
	l.mu.Unlock()
	return n
}

// push 把一笔追加到文件末尾；超过 20 笔淘汰最旧的一笔，然后异步重写整个文件。
func (l *penLogState) push(rec penStrokeRecord) {
	l.ensure()
	l.mu.Lock()
	l.entries = append(l.entries, renderPenStroke(rec))
	l.entries = trimPenEntries(l.entries, penLogKeep)
	l.text = l.renderLocked()
	l.mu.Unlock()
	l.requestWrite()
}

// trimPenEntries 只保留最近的 keep 笔。
func trimPenEntries(list []string, keep int) []string {
	over := len(list) - keep
	if over <= 0 {
		return list
	}
	return append([]string(nil), list[over:]...)
}

// requestWrite 只投一个“有更新”的信号；队列满说明已有一轮待写，
// 那一轮落盘时会读到最新文本，不重复排队。
func (l *penLogState) requestWrite() {
	select {
	case l.kick <- struct{}{}:
	default:
	}
}

func (l *penLogState) writeLoop() {
	for range l.kick {
		l.writeLatest()
	}
}

func (l *penLogState) writeLatest() {
	l.ensure()
	l.writeMu.Lock()
	defer l.writeMu.Unlock()
	l.mu.Lock()
	text, path := l.text, l.path
	l.mu.Unlock()
	if penLogPathOverride != "" {
		path = penLogPathOverride
	}
	if path == "" || text == "" {
		return
	}
	_ = os.WriteFile(path, []byte(text), 0o644)
}

// PenLogFlush 同步写一次日志，退出进程前调用，避免最后一轮异步写没落盘。
func PenLogFlush() { penLog.writeLatest() }

// resolvePenLogPath 优先放在 exe 同级；目录只读时退回 %TEMP%，保证有日志可看。
func resolvePenLogPath() string {
	if penLogPathOverride != "" {
		return penLogPathOverride
	}
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), penLogName)
		if f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
			f.Close()
			return p
		}
	}
	return filepath.Join(os.TempDir(), penLogName)
}

// loadPenEntries 从旧日志里恢复每笔的文本块。格式自己的渲染器写出来的：
// 一笔以 “[#n]” 开头，后续明细行是 6 个空格缩进，空行分块。
// 文件不存在、被改坏或为空时返回空列表，不影响启动。
func loadPenEntries(path string) ([]string, int) {
	body, err := os.ReadFile(path)
	if err != nil {
		return nil, 0
	}
	text := strings.ReplaceAll(string(body), "\r\n", "\n")
	var entries []string
	var cur []string
	maxSeq := 0
	flush := func() {
		if len(cur) == 0 {
			return
		}
		entries = append(entries, strings.Join(cur, "\n"))
		cur = nil
	}
	for _, line := range strings.Split(text, "\n") {
		switch {
		case strings.HasPrefix(line, "[#"):
			flush()
			if n, ok := parsePenSeq(line); ok && n > maxSeq {
				maxSeq = n
			}
			cur = []string{line}
		case len(cur) > 0 && strings.HasPrefix(line, "      "):
			cur = append(cur, line)
		case len(cur) > 0:
			flush()
		}
	}
	flush()
	if len(entries) > penLogKeep {
		entries = entries[len(entries)-penLogKeep:]
	}
	return entries, maxSeq
}

func parsePenSeq(line string) (int, bool) {
	end := strings.IndexByte(line, ']')
	if end <= 2 {
		return 0, false
	}
	n, err := strconv.Atoi(line[2:end])
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

func (l *penLogState) renderLocked() string {
	dropped := l.seq - len(l.entries)
	if dropped < 0 {
		dropped = 0
	}
	return renderPenLog(penLogHeader{
		version: app.Version,
		started: processStart,
		exe:     l.exe,
		cwd:     l.cwd,
		env:     l.env,
	}, l.entries, dropped)
}

// renderPenLog 是纯函数，方便测试直接校验保留条数和输出字段。
func renderPenLog(h penLogHeader, entries []string, dropped int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "速写截图 %s · 笔识别与压力输入记录\n", h.version)
	if h.exe != "" {
		fmt.Fprintf(&b, "exe %s", h.exe)
	}
	if h.cwd != "" {
		fmt.Fprintf(&b, " · 工作目录 %s", h.cwd)
	}
	if h.exe != "" || h.cwd != "" {
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "进程启动 %s\n", h.started.Format("2006-01-02 15:04:05"))
	if h.env.wintabDLL != "" {
		fmt.Fprintf(&b, "WinTab DLL：%s\n", h.env.wintabDLL)
	}
	if h.env.inputMode != "" {
		ink := "关"
		if h.env.inkEnabled {
			ink = "开"
		}
		fmt.Fprintf(&b, "输入模式：%s（WinTab=%v，Windows Ink=%s）\n", h.env.inputMode, !h.env.wintabDisabled, ink)
	}
	if h.env.wintabSelection != "" {
		fmt.Fprintf(&b, "驱动选择：%s\n", h.env.wintabSelection)
	}
	if h.env.wintabConflict {
		b.WriteString("驱动冲突：OTD 与 Wacom 服务同时在运行；请只保留一个驱动。\n")
	}

	if h.env.wintabDisabled {
		b.WriteString("WinTab：已禁用（输入模式=ink 或 SKETCHSHOT_NO_WINTAB=1）\n")
	} else if h.env.wintabReady {
		c := h.env.ctx
		pressureLabel := "无"
		if c.HasPressure {
			pressureLabel = "有"
		}
		fmt.Fprintf(&b, "WinTab：上下文=开 类型=%s dev=%d 尝试=%v 压力位=%s msg=0x%X PktData=0x%X PktMode=0x%X\n",
			c.Context, c.Device, c.Tried, pressureLabel, c.MsgBase, c.PktData, c.PktMode)
		for _, candidate := range c.Candidates {
			fmt.Fprintf(&b, "        候选 %s\n", candidate)
		}
		fmt.Fprintf(&b, "        In org=(%d,%d) ext=(%d,%d) Out org=(%d,%d) ext=(%d,%d)\n",
			c.InOrgX, c.InOrgY, c.InExtX, c.InExtY, c.OutOrgX, c.OutOrgY, c.OutExtX, c.OutExtY)
		if c.AxisOK {
			fmt.Fprintf(&b, "        压力轴 %d..%d units=%d res=%d（DVC %d）\n",
				c.Axis.Min, c.Axis.Max, c.Axis.Units, c.Axis.Resolution, c.AxisIndex)
		} else {
			b.WriteString("        压力轴未知\n")
		}
	} else if h.env.ctx.Attempts > 0 {
		fmt.Fprintf(&b, "WinTab：上下文打开失败（尝试 %d 次）\n", h.env.ctx.Attempts)
	} else {
		b.WriteString("WinTab：不可用（wintab32.dll 缺失或未打开）\n")
	}
	if h.env.mouseInPointer {
		b.WriteString("鼠标输入：WM_POINTER（SKETCHSHOT_MOUSE_IN_POINTER=1）\n")
	} else {
		b.WriteString("鼠标输入：WM_MOUSE 兜底（EnableMouseInPointer=关）\n")
	}
	fgLabel, focusLabel := "否", "否"
	if h.env.overlayForeground {
		fgLabel = "是"
	}
	if h.env.overlayFocus {
		focusLabel = "是"
	}
	fmt.Fprintf(&b, "覆盖层：前台=%s 键盘焦点=%s\n", fgLabel, focusLabel)
	if h.env.captureFallback {
		b.WriteString("抓屏：CAPTUREBLT 黑帧，已回退普通 BitBlt\n")
	}

	if len(h.env.devices) == 0 {
		b.WriteString("设备：未枚举到（wintab32.dll 或驱动没报设备）\n")
	} else {
		for _, d := range h.env.devices {
			fmt.Fprintf(&b, "设备%d %q 支持包=0x%X 光标包=0x%X 游标=%d+%d", d.Index, d.Name, d.PacketData, d.CursorData, d.CursorFirst, d.CursorCount)
			if d.AxisOK {
				fmt.Fprintf(&b, " 压力轴 %d..%d units=%d res=%d（DVC %d）\n",
					d.Axis.Min, d.Axis.Max, d.Axis.Units, d.Axis.Resolution, d.AxisIndex)
			} else {
				b.WriteString(" 压力轴未知\n")
			}
		}
	}

	fmt.Fprintf(&b, "只保留最近 %d 笔，跨进程保留；每笔抬笔后在后台重写本文件，消息循环不做文件 IO。\n", penLogKeep)
	if dropped > 0 {
		fmt.Fprintf(&b, "已淘汰 %d 笔更早的记录。\n", dropped)
	}
	b.WriteString("识别=这一笔被当成什么；来源=每个采样实际使用的压力通道（WT / Ink / 鼠标 / 其它兜底）。\n")
	b.WriteString("WinTab 首包 w0..w15：w0 status，w3 buttons（最低位=笔尖接触），w4 X，w5 Y，w6 压力（紧凑包布局）。\n")
	b.WriteString(strings.Repeat("-", 80))
	b.WriteString("\n")
	if len(entries) == 0 {
		b.WriteString("（暂无记录：画一笔后这里会出现该笔的识别与压力数据）\n")
		return b.String()
	}
	for i, e := range entries {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(e)
		b.WriteString("\n")
	}
	return b.String()
}

// renderPenStroke 生成一笔的文本块，日志文件和测试共用同一份格式。
func renderPenStroke(r penStrokeRecord) string {
	var b strings.Builder
	fmt.Fprintf(&b, "[#%d] %s  时长 %s  识别=%s  路径=%s  指针ID=%d  起点 (%.0f,%.0f) → (%.0f,%.0f)  采样 %d\n",
		r.seq, r.start.Format("2006-01-02 15:04:05.000"), fmtPenDur(r.dur), r.kind, r.path,
		r.pointerID, r.x0, r.y0, r.x1, r.y1, r.samples)

	fmt.Fprintf(&b, "      依据 %s；WinTab=%s", r.via, winTabState(r))
	if r.wintab {
		fmt.Fprintf(&b, "（dev=%d msg=0x%X PktData=0x%X）", r.wtDevice, r.wtMsgBase, r.wtPktData)
	}
	b.WriteString("\n")

	fmt.Fprintf(&b, "      按下 PointerFlags=0x%X，penInfo=%s Mask=0x%X Pressure=%d PenFlags=0x%X；末次 PointerFlags=0x%X\n",
		r.pointerFlags, okLabel(r.penOK), r.penMask, r.penRawPressure, r.penFlags, r.pointerFlagsLast)
	fmt.Fprintf(&b, "      笔信息 成功=%d 失败=%d；Mask 含压力位=%d；Pressure>0=%d；原始压力 %d..%d 末 %d\n",
		r.inkSamples, r.inkFails, r.inkMaskSamples, r.inkPositive, r.inkRawMin, r.inkRawMax, r.inkRawLast)

	age := "无采样"
	if r.wtAgeDownMs >= 0 {
		age = fmt.Sprintf("%dms", r.wtAgeDownMs)
	}
	fmt.Fprintf(&b, "      按下时 WT near=%s down=%s pressure=%s 距今=%s\n",
		yesNo(r.wtNearDown), yesNo(r.wtDownDown), fmtP(r.wtPressureDown), age)
	fmt.Fprintf(&b, "      WinTab 包 消息=%d 有效=%d 空包=%d 轮询=%d；按下包=%d 悬停包=%d；原始压力 %d..%d\n",
		r.wtMsgCalls, r.wtPackets, r.wtEmpty, r.wtPolled, r.wtDownPkts, r.wtNearPkts, r.wtRawMin, r.wtRawMax)
	if r.wtSeed {
		b.WriteString("      （起笔前已取走的首包已补记，所以有效包可能大于消息数）\n")
	}
	if r.wtHasRaw {
		fmt.Fprintf(&b, "      首包 %s\n", fmtWintabWords(r.wtFirst))
		fmt.Fprintf(&b, "      末包 %s\n", fmtWintabWords(r.wtLast))
	} else {
		b.WriteString("      首包 未收到（整笔 0 个有效 WinTab 包）\n")
	}
	if r.mouseIgnored > 0 {
		fmt.Fprintf(&b, "      WM_MOUSE 兼容副本=%d\n", r.mouseIgnored)
	}

	b.WriteString("      压力")
	if r.dabFixed {
		fmt.Fprintf(&b, " 首针 %s（固定）", fmtP(r.firstDab))
	}
	if r.statN > 0 {
		fmt.Fprintf(&b, "  最小 %s  平均 %s  最大 %s  末值 %s",
			fmtP(r.min), fmtP(r.sum/float64(r.statN)), fmtP(r.max), fmtP(r.last))
	} else {
		b.WriteString("  无后续采样")
	}
	b.WriteString("\n")

	fmt.Fprintf(&b, "      来源 WT=%d  Ink=%d  鼠标=%d  其它=%d\n", r.srcWT, r.srcInk, r.srcMouse, r.srcFallback)
	if len(r.curve) > 0 {
		fmt.Fprintf(&b, "      曲线 %s\n", strings.Join(sampleCurve(r.curve, penLogCurvePoints), " "))
	}
	fmt.Fprintf(&b, "      判定 %s\n", penDiagnosis(r))
	if r.note != "" {
		fmt.Fprintf(&b, "      备注 %s\n", r.note)
	}
	return strings.TrimRight(b.String(), "\n")
}

func winTabState(r penStrokeRecord) string {
	if r.wintabDisabled {
		return "禁用"
	}
	if r.wintab {
		return "开"
	}
	return "关"
}

func penDiagnosis(r penStrokeRecord) string {
	if r.wintabDisabled {
		return "WinTab 已禁用，未尝试取笔压"
	}
	if r.wtPackets > 0 {
		if r.srcWT > 0 {
			return "WinTab 有包并供压"
		}
		return "WinTab 有包，但本笔没有用它的压力"
	}
	if r.inkPositive > 0 {
		return "Windows Ink 供压，WinTab 无包"
	}
	if r.kind == "鼠标" {
		return "系统按鼠标上报，笔信息无有效压力，WinTab 整笔无包：驱动/透传/设备未识别"
	}
	if r.inkSamples > 0 || r.penOK {
		return "有笔信息但没有有效压力，WinTab 整笔无包"
	}
	return "没有任何有效压力来源"
}

func fmtWintabWords(w [16]uint32) string {
	var b strings.Builder
	for i, v := range w {
		if i > 0 {
			b.WriteByte(' ')
		}
		fmt.Fprintf(&b, "%08X", v)
	}
	return b.String()
}

func yesNo(v bool) string {
	if v {
		return "是"
	}
	return "否"
}

func fmtPenDur(d time.Duration) string {
	if d <= 0 {
		return "0ms"
	}
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	return fmt.Sprintf("%.2fs", d.Seconds())
}

// fmtP 把压力写成紧凑的 .xxx，省掉每行都重复的 0。
func fmtP(v float64) string {
	s := fmt.Sprintf("%.3f", v)
	if strings.HasPrefix(s, "0.") {
		return s[1:]
	}
	if strings.HasPrefix(s, "-0.") {
		return "-" + s[2:]
	}
	return s
}

// sampleCurve 把整笔曲线等距抽成最多 n 个点，首尾一定保留。
func sampleCurve(vals []float64, n int) []string {
	if n < 1 || len(vals) == 0 {
		return nil
	}
	if len(vals) <= n {
		out := make([]string, len(vals))
		for i, v := range vals {
			out[i] = fmtP(v)
		}
		return out
	}
	out := make([]string, 0, n)
	for i := 0; i < n; i++ {
		idx := int(float64(i) * float64(len(vals)-1) / float64(n-1))
		out = append(out, fmtP(vals[idx]))
	}
	return out
}

// pointerTypeLabel 翻译 POINTER_TYPE 的数字，日志里不用再对照常量。
func pointerTypeLabel(t uint32) string {
	switch t {
	case pointerTypePen:
		return "笔"
	case pointerTypeTouch:
		return "触摸"
	case pointerTypeMouse:
		return "鼠标"
	case pointerTypeTouchpad:
		return "触摸板"
	case 0:
		return "未知"
	default:
		return fmt.Sprintf("类型%d", t)
	}
}

func okLabel(ok bool) string {
	if ok {
		return "成功"
	}
	return "失败"
}

// penRecognition 把 Pointer 路径这一笔的识别结果翻成日志里的“识别=…”和依据。
// rescued 表示 PointerType 报的不是笔，是 WinTab 的悬停/按下包把它认回来的。
func penRecognition(pointerType uint32, penInfoOK, isPen, rescued, hover bool) (kind, via string) {
	name := pointerTypeLabel(pointerType)
	via = fmt.Sprintf("PointerType=%s(%d)，penInfo=%s", name, pointerType, okLabel(penInfoOK))
	if hover {
		via += "，按下前已悬停认笔"
	}
	if !isPen {
		return name, via
	}
	if pointerType == pointerTypePen {
		return "笔", via
	}
	if rescued {
		return "笔（WinTab 认回）", via + "，WinTab 悬停/按下包认出"
	}
	return "笔（penInfo 判定）", via
}

// mousePenRecognition 是 WM_MOUSE 兜底路径的识别说明。
func mousePenRecognition(penInput, wtNear bool) (kind, via string) {
	if !penInput {
		return "鼠标", "WM_MOUSE 兜底，WinTab 没有当前笔包"
	}
	if wtNear {
		return "笔（WinTab 认回）", "WM_MOUSE 兜底；WinTab 悬停已认出"
	}
	return "笔（WinTab 认回）", "WM_MOUSE 兜底；WinTab 按下包认出"
}

// penStrokeStart 是按下时一次性收集的识别信息。
type penStrokeStart struct {
	path         string
	pointerID    uint32
	pointerType  uint32
	pointerFlags uint32
	penInfoOK    bool
	penMask      uint32
	penRaw       uint32
	penFlags     uint32
	kind         string
	via          string
	pen          bool // 这一笔最终按笔处理（决定首针是否固定）
	wtNear       bool
	wtDown       bool
	wtPressure   float64
	wtAgeMs      int64
	x, y         float64
}

func (w *Window) beginPenStroke(st penStrokeStart, pressure float64, src string) {
	w.penCur = &penStrokeRecord{
		seq:              penLog.nextSeq(),
		start:            time.Now(),
		path:             st.path,
		pointerID:        st.pointerID,
		pointerType:      st.pointerType,
		pointerFlags:     st.pointerFlags,
		pointerFlagsLast: st.pointerFlags,
		kind:             st.kind,
		via:              st.via,
		penOK:            st.penInfoOK,
		penMask:          st.penMask,
		penRawPressure:   st.penRaw,
		penFlags:         st.penFlags,
		penMaskAny:       st.penMask,
		wintab:           w.wtCtx != 0,
		wintabDisabled:   w.wtDisabled,
		wtDevice:         w.wtInfo.Device,
		wtMsgBase:        w.wtInfo.MsgBase,
		wtPktData:        w.wtInfo.PktData,
		wtNearDown:       st.wtNear,
		wtDownDown:       st.wtDown,
		wtPressureDown:   st.wtPressure,
		wtAgeDownMs:      st.wtAgeMs,
		dabFixed:         st.pen,
		x0:               st.x,
		y0:               st.y,
		x1:               st.x,
		y1:               st.y,
	}
	w.penCur.add(pressure, src)
	// 起笔前 handlePointer/handleMouse 会先 pollWintab 排空队列。那一包如果在
	// 开笔前就被取走，本笔的 WT 计数会从 0 开始，日志看起来像“WinTab 没供压”。
	// 这里把 250ms 内、确实是笔尖接触的最后一包补记进来，并标 wtSeed。
	if st.wtDown && st.wtPressure > 0 && st.wtAgeMs >= 0 && st.wtAgeMs <= 250 &&
		w.wtLastValid && w.wtLastRaw.Down {
		w.penCur.noteWintab(w.wtLastRaw, true, st.wtNear)
		w.penCur.wtSeed = true
	}
}

func (w *Window) notePenStroke(pressure float64, src string, x, y float64) {
	if w.penCur == nil {
		return
	}
	w.penCur.add(pressure, src)
	w.penCur.x1, w.penCur.y1 = x, y
}

func (w *Window) notePointerPen(pen pointerPenInfo, ok bool, flags uint32) {
	if w.penCur == nil {
		return
	}
	w.penCur.notePointer(pen, ok, flags)
}

func (w *Window) endPenStroke(note string) {
	if w.penCur == nil {
		return
	}
	w.penCur.dur = time.Since(w.penCur.start)
	w.penCur.note = note
	penLog.push(*w.penCur)
	w.penCur = nil
}
