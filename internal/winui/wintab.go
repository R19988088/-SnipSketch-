package winui

// WinTab 1.4 后端：只补压力与笔尖状态，坐标仍来自 Windows Ink / 鼠标。
// 这样 Windows Ink 开或关都能画：开的时候 WM_POINTER 给坐标和基础压力，
// 关的时候驱动自己移动光标（CXO_SYSTEM），WinTab 提供真实笔压。

import (
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

const (
	wtDefBase     = 0x7FF0
	wtiDefContext = 3
	pkStatus      = 0x0002
	pkTime        = 0x0004
	pkCursor      = 0x0020
	pkButtons     = 0x0040
	pkX           = 0x0080
	pkY           = 0x0100
	pkPressure    = 0x0400
	pkOrientation = 0x1000
	cxoSystem     = 0x0001
	cxoMessages   = 0x0004
)

// GrazySAI / PhotoCraft 的 pen-test 用这一组位向驱动请求完整包：
// 只请求 5 个字段时驱动会把包按它自己的顺序填，读出来就是 x=0、y=时间、压力恒定。
const wtPacketData = pkStatus | pkTime | pkCursor | pkButtons | pkX | pkY | pkPressure | pkOrientation

var (
	wintabDLL  = syscall.NewLazyDLL("wintab32.dll")
	pWTOpen    = wintabDLL.NewProc("WTOpenW")
	pWTClose   = wintabDLL.NewProc("WTClose")
	pWTPacket  = wintabDLL.NewProc("WTPacket")
	pWTInfoW   = wintabDLL.NewProc("WTInfoW")
	pWTOverlap = wintabDLL.NewProc("WTOverlap")
)

const (
	wtiDevices = 100
	dvcName    = 1
)

// wtAxis 是 WinTab 的设备轴（压力、倾斜共用）：取值范围由驱动给出，压力归一化必须用它。
type wtAxis struct {
	Min        int32
	Max        int32
	Units      uint32
	Resolution uint32
}

// wtDeviceName 读第一块数字化仪的名字，用来确认驱动真的挂上了设备。
func wtDeviceName() string {
	if err := pWTInfoW.Find(); err != nil {
		return ""
	}
	var buf [128]uint16
	r, _, _ := pWTInfoW.Call(wtiDevices, dvcName, uintptr(unsafe.Pointer(&buf[0])))
	if r == 0 {
		return ""
	}
	n := int(r) / 2
	if n > len(buf) {
		n = len(buf)
	}
	for n > 0 && buf[n-1] == 0 {
		n--
	}
	return string(utf16.Decode(buf[:n]))
}

// logContext 对应 wintab.h 的 LOGCONTEXT（144 字节）。
type logContext struct {
	Name        [40]byte
	Options     uint32
	Status      uint32
	Locks       uint32
	MsgBase     uint32
	Device      uint32
	PktData     uint32
	PktMode     uint32
	MoveMask    uint32
	BtnDnMask   uint32
	BtnUpMask   uint32
	InOrgX      int32
	InOrgY      int32
	InExtX      int32
	InExtY      int32
	OutOrgX     int32
	OutOrgY     int32
	OutExtX     int32
	OutExtY     int32
	Sensitivity int32
	SysMode     uint32
	SysOrgX     int32
	SysOrgY     int32
	SysExtX     int32
	SysExtY     int32
	SysSensX    int32
	SysSensY    int32
}

// wtPacket 的字段顺序必须与 wtPacketData 的位顺序一致：
// STATUS, TIME, CURSOR, BUTTONS, X, Y, NORMAL_PRESSURE, ORIENTATION[3]。
// 这与 GrazySAI 的 pen-test 实测过的布局逐字段相同。
type wtPacket struct {
	Status      uint32
	Time        uint32
	Cursor      uint32
	Buttons     uint32
	X           int32
	Y           int32
	Pressure    uint32
	Orientation [3]int32
}

// wtOpen 在窗口上打开 WinTab 上下文。失败（没装驱动/没设备/非 64 位 dll）时返回 0，
// 调用方自动退回纯 Windows Ink。
//
// 先向驱动要一份默认 LOGCONTEXT（WTI_DEFCONTEXT），再只覆盖消息基址、包字段和输出选项。
// 手搓一份全零的 LOGCONTEXT 会让输出范围也是零，部分驱动因此一个包都不发。
func wtOpen(hwnd uintptr) (uintptr, uint32) {
	if err := pWTOpen.Find(); err != nil {
		return 0, 0
	}
	if err := pWTInfoW.Find(); err != nil {
		return 0, 0
	}
	// 上一次进程的 context 可能还没被驱动释放，连续启动时 WTOpen 会失败；
	// 隔 150ms 重试几次，代价是启动最多多 450ms。
	for attempt := 0; attempt < 3; attempt++ {
		var lc logContext
		pWTInfoW.Call(wtiDefContext, 0, uintptr(unsafe.Pointer(&lc)))
		lc.Options = cxoSystem | cxoMessages
		lc.MsgBase = wtDefBase
		lc.PktData = wtPacketData
		lc.PktMode = 0
		lc.MoveMask = wtPacketData
		lc.BtnDnMask = 0
		lc.BtnUpMask = 0
		copy(lc.Name[:], "SketchShot WinTab")
		ctx, _, _ := pWTOpen.Call(hwnd, uintptr(unsafe.Pointer(&lc)), 1)
		if ctx != 0 {
			// PhotoCraft 在打开上下文后立刻抢 overlap 优先级，获得焦点时再抢一次。
			// 没有这一步，驱动会把“按下 + 真实压力”的完整包发给别的上下文，
			// 我们这边只剩悬停包：buttons 恒 0、压力恒在悬停值（实测 0.210），看起来就是没压感。
			pWTOverlap.Call(ctx, 1)
			// 压力轴范围必须问设备：Wacom 的 DVC_NPRESSURE 是 15（旧编号 4 读不到）。
			var paxis wtAxis
			if r, _, _ := pWTInfoW.Call(wtiDevices, 15, uintptr(unsafe.Pointer(&paxis))); r != 0 {
				if paxis.Max > 1 {
					wtPressureMax = uint32(paxis.Max)
				}
				tracef("WT pressure axis min=%d max=%d units=%d res=%d", paxis.Min, paxis.Max, paxis.Units, paxis.Resolution)
			}
			// 驱动会回写它实际采用的消息基址、包字段和输出范围，必须按回填值解析包
			tracef("WTOpen ok ctx=0x%X msg=0x%X PktData=0x%X PktMode=0x%X dev=%d",
				ctx, lc.MsgBase, lc.PktData, lc.PktMode, lc.Device)
			tracef("WT range In=%d,%d %dx%d Out=%d,%d %dx%d",
				lc.InOrgX, lc.InOrgY, lc.InExtX, lc.InExtY,
				lc.OutOrgX, lc.OutOrgY, lc.OutExtX, lc.OutExtY)
			// 驱动可能改写消息基址，以回填值为准
			base := lc.MsgBase
			if base == 0 {
				base = wtDefBase
			}
			return ctx, base
		}
		if attempt < 2 {
			time.Sleep(150 * time.Millisecond)
		}
	}
	return 0, 0
}

func wtClose(ctx uintptr) {
	if ctx != 0 {
		pWTClose.Call(ctx)
	}
}

type wtRawPacket struct {
	Words    [16]uint32
	Status   uint32
	Buttons  uint32
	X        int32
	Y        int32
	Pressure uint32
	Valid    bool
}

// wtDecodePacket 把驱动写进缓冲区的一包拆成原始字段。
// 缓冲区给足 256 字节：部分驱动会按完整 PACKET 结构写入，忽略 lcPktData 的裁剪，
// 只按 20 字节接收会被写穿栈，表现为消息循环卡死。
func wtDecodePacket(buf *byte) wtRawPacket {
	pkt := (*wtPacket)(unsafe.Pointer(buf))
	raw := wtRawPacket{}
	raw.Words = *(*[16]uint32)(unsafe.Pointer(buf))
	raw.Status = pkt.Status
	raw.Buttons = pkt.Buttons
	raw.X = pkt.X
	raw.Y = pkt.Y
	// 实测 Wacom 驱动的私有包：w7 是笔尖接触位，w11 才是压力（0..32767，悬停为 0）。
	// w4 恒 13696 是笔尖到板的距离，不是压力。
	raw.Pressure = raw.Words[11]
	raw.Valid = true
	return raw
}

// wtLatestPacket 只读最近一个包（一次 WTPacket），用于 WinTab 断流时补采。
// 正常作画仍由 WT 消息驱动，不去抢队列里的包。
func wtLatestPacket(ctx uintptr) wtRawPacket {
	if ctx == 0 {
		return wtRawPacket{}
	}
	var buf [256]byte
	r, _, _ := pWTPacket.Call(ctx, 0, uintptr(unsafe.Pointer(&buf[0])))
	if r == 0 {
		return wtRawPacket{}
	}
	return wtDecodePacket(&buf[0])
}

// wtReadPacket 读 WinTab 包，返回最新那一包的原始字段。
// 排空最近几个包：一次下笔会在队列里堆好几包，每个 WT 消息只对应其中一个，
// 只读消息自带的那一个会落后在悬停包上。次数必须很小——WTPacket 单次约 0.4ms，
// 排 32 个会让每条 WT 消息卡 12ms，笔迹直接拖不动。
func wtReadPacket(ctx, serial uintptr) wtRawPacket {
	if ctx == 0 {
		return wtRawPacket{}
	}
	var buf [256]byte
	var best wtRawPacket
	got := false
	for i := 0; i < 4; i++ {
		r, _, _ := pWTPacket.Call(ctx, 0, uintptr(unsafe.Pointer(&buf[0])))
		if r == 0 {
			break
		}
		best = wtDecodePacket(&buf[0])
		got = true
	}
	if got {
		return best
	}
	r, _, _ := pWTPacket.Call(ctx, serial, uintptr(unsafe.Pointer(&buf[0])))
	if r == 0 {
		return wtRawPacket{}
	}
	return wtDecodePacket(&buf[0])
}

// wtPressureMax 是设备压力轴的最大值，由 wtOpen 从 DVC_NPRESSURE 读回（这台 Wacom 是 32767）。
// 压力必须按设备的真实量程归一化，写死 1023/65535 会把 20% 的压力显示成 42% 或反之。
var wtPressureMax uint32

// wtNormalize 把压力量程统一到 0..1，优先用设备轴，读不到时按常见量程回退。
func wtNormalize(v uint32) float64 {
	if v == 0 {
		return 0
	}
	if wtPressureMax > 1 {
		n := float64(v) / float64(wtPressureMax)
		if n > 1 {
			return 1
		}
		return n
	}
	if v <= 1023 {
		return float64(v) / 1023.0
	}
	if v <= 65535 {
		return float64(v) / 65535.0
	}
	return 1
}

// wtFresh 判断最近一次 WinTab 采样是否还跟当前这只笔相关。
func (w *Window) wtFresh() bool {
	return w.wtCtx != 0 && !w.wtAt.IsZero() && time.Since(w.wtAt) < 250*time.Millisecond
}

// WinTabReady 报告是否成功打开了 WinTab 上下文（供 --probe 诊断）。
func (w *Window) WinTabReady() bool { return w.wtCtx != 0 }

// WinTabHandle 返回 WinTab 上下文句柄。
func (w *Window) WinTabHandle() uintptr { return w.wtCtx }

// WinTabMsg 返回 WinTab 包消息号。
func (w *Window) WinTabMsg() uint32 { return w.wtMsg }

// WinTabPackets 返回已收到的 WinTab 包数量（诊断用）。
func (w *Window) WinTabPackets() int { return w.wtLogs }

// WinTabDevice 返回数字化仪名字（诊断用）。
func WinTabDevice() string { return wtDeviceName() }
