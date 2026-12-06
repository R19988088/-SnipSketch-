package winui

// WinTab 1.4 后端：只补压力与笔尖状态，坐标仍来自 Windows Ink / 鼠标。
// 这样 Windows Ink 开或关都能画：开的时候 WM_POINTER 给坐标和基础压力，
// 关的时候驱动自己移动光标（CXO_SYSTEM），WinTab 提供真实笔压。

import (
	"fmt"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

const (
	wtDefBase     = 0x7FF0
	wtiDefContext = 3
	wtiDefSysCtx  = 4
	// WTI_DDCTXS 是“每块设备的数字化上下文”起始索引（wintab.h: 400）。
	// WTI_DEFCONTEXT 只是虚拟/默认模板；Wacom 文档的逐设备枚举用的是 DDCTXS。
	wtiDdctXs = 400
	// WTI_DSCTXS 是“系统数字化上下文”的逐设备索引（wintab.h: 500）。
	// 个别驱动只实现 DSCTXS，不实现 DDCTXS，所以两条都要问。
	wtiDsctXs     = 500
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

	// 游标（cursor）级别的支持包。设备级 DVC_PKTDATA 在部分 Wacom 机器上
	// 只报 0x1FF（不含压力），但笔形游标本身带 PK_NORMAL_PRESSURE。
	wtiCursors    = 200
	dvcFirstCsr   = 4
	dvcNCsrTypes  = 3
	csrPacketData = 3
)

// GrazySAI / PhotoCraft 的 pen-test 用这一组位向驱动请求完整包：
// 只请求 5 个字段时驱动会把包按它自己的顺序填，读出来就是 x=0、y=时间、压力恒定。
// 不请求 PK_ORIENTATION：部分 Wacom/远程驱动会因不支持的倾斜字段把整个 PktData 清零；
// 压力位 PK_NORMAL_PRESSURE 已包含在这组里，笔压不受影响。
const wtPacketData = pkStatus | pkTime | pkCursor | pkButtons | pkX | pkY | pkPressure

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
	// DVC_PKTDATA 返回该设备支持的包字段掩码。不能直接拿固定 mask 去开上下文：
	// 设备不支持 tilt/orientation 时，部分驱动会把整个 PktData 清零。
	dvcPacketData = 6
	// 压力轴的标准编号是 4；Wacom 驱动实际用 15（旧编号 4 读不到）。
	// 两个都试，优先 15，避免把驱动的另一个轴当成压力轴。
	dvcPressure      = 4
	dvcWacomPressure = 15

	wtiInterface = 1
	ifcWDevices  = 1
)

// wtAxis 是 WinTab 的设备轴（压力、倾斜共用）：取值范围由驱动给出，压力归一化必须用它。
type wtAxis struct {
	Min        int32
	Max        int32
	Units      uint32
	Resolution uint32
}

// wtDeviceInfo 是 WTInfo 枚举出来的一块数字化仪，日志里用来区分
// “驱动有设备名”和“当前上下文实际用哪块设备”。
type wtDeviceInfo struct {
	Index       int
	Name        string
	Axis        wtAxis
	AxisIndex   int // 15（Wacom）或 4（标准）
	AxisOK      bool
	PacketData  uint32
	CursorData  uint32
	CursorFirst int
	CursorCount int
}

// wtDevicePacketData 读设备支持的包字段掩码（DVC_PKTDATA=6）。
// 0 表示驱动不报，调用方回退到固定 mask。
func wtDevicePacketData(device int) uint32 {
	if err := pWTInfoW.Find(); err != nil {
		return 0
	}
	var mask uint32
	r, _, _ := pWTInfoW.Call(uintptr(wtiDevices+device), dvcPacketData, uintptr(unsafe.Pointer(&mask)))
	if r == 0 {
		return 0
	}
	return mask
}

func wtInfoU32(category, index uintptr) uint32 {
	var v uint32
	r, _, _ := pWTInfoW.Call(category, index, uintptr(unsafe.Pointer(&v)))
	if r == 0 {
		return 0
	}
	return v
}

// wtCursorPacketData 读设备下所有游标的 CSR_PKTDATA 并集。
// 笔形游标通常带 PK_NORMAL_PRESSURE，即使设备级 DVC_PKTDATA 只报 0x1FF。
func wtCursorPacketData(device int) (mask uint32, first, count int) {
	if err := pWTInfoW.Find(); err != nil {
		return 0, 0, 0
	}
	first = int(wtInfoU32(uintptr(wtiDevices+device), dvcFirstCsr))
	count = int(wtInfoU32(uintptr(wtiDevices+device), dvcNCsrTypes))
	if count <= 0 || count > 32 {
		return 0, first, count
	}
	for i := 0; i < count; i++ {
		var m uint32
		r, _, _ := pWTInfoW.Call(uintptr(wtiCursors+first+i), csrPacketData, uintptr(unsafe.Pointer(&m)))
		if r != 0 {
			mask |= m
		}
	}
	return mask, first, count
}

func wtDeviceNameAt(index int) string {
	if err := pWTInfoW.Find(); err != nil {
		return ""
	}
	var buf [128]uint16
	r, _, _ := pWTInfoW.Call(uintptr(wtiDevices+index), dvcName, uintptr(unsafe.Pointer(&buf[0])))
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

// wtDeviceName 读第一块数字化仪的名字，用来确认驱动真的挂上了设备。
func wtDeviceName() string { return wtDeviceNameAt(0) }

func wtDeviceCount() int {
	if err := pWTInfoW.Find(); err != nil {
		return 0
	}
	var n uint32
	r, _, _ := pWTInfoW.Call(wtiInterface, ifcWDevices, uintptr(unsafe.Pointer(&n)))
	if r == 0 {
		return 0
	}
	return int(n)
}

// wtDLLPath 返回当前进程实际加载的 wintab32.dll 路径。
// 远端机器上如果应用目录里混进了一个旧的/桩 DLL，路径会直接暴露出来；
// 系统 Wacom 驱动被正常加载时这里通常是 C:\Windows\System32\Wintab32.dll。
func wtDLLPath() string {
	if err := pGetModuleFileNameW.Find(); err != nil {
		return ""
	}
	name, err := syscall.UTF16PtrFromString("wintab32.dll")
	if err != nil {
		return ""
	}
	h, _, _ := pGetModuleHandleW.Call(uintptr(unsafe.Pointer(name)))
	if h == 0 {
		return ""
	}
	var buf [512]uint16
	n, _, _ := pGetModuleFileNameW.Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	if int(n) >= len(buf) {
		n = uintptr(len(buf) - 1)
	}
	return string(utf16.Decode(buf[:n]))
}

// wtAxisAt 读某块设备的压力轴：先试 Wacom 的 15，再试标准的 4。
func wtAxisAt(device int) (wtAxis, int, bool) {
	if err := pWTInfoW.Find(); err != nil {
		return wtAxis{}, 0, false
	}
	for _, idx := range []uintptr{dvcWacomPressure, dvcPressure} {
		var axis wtAxis
		r, _, _ := pWTInfoW.Call(uintptr(wtiDevices+device), idx, uintptr(unsafe.Pointer(&axis)))
		if r != 0 && axis.Max > 1 {
			return axis, int(idx), true
		}
	}
	return wtAxis{}, 0, false
}

// wtDevices 枚举驱动声明的所有设备。日志头会列出每个设备名和压力轴，
// 远程机器上“有设备名但整笔无包”就能和“连设备都没枚举到”区分开。
func wtDevices() []wtDeviceInfo {
	if err := pWTInfoW.Find(); err != nil {
		return nil
	}
	n := wtDeviceCount()
	if n <= 0 {
		n = 1 // 有些驱动不报 IFC_WDEVICES，至少试设备 0
	}
	if n > 16 {
		n = 16
	}
	out := make([]wtDeviceInfo, 0, n)
	for i := 0; i < n; i++ {
		name := wtDeviceNameAt(i)
		axis, axisIdx, axisOK := wtAxisAt(i)
		if name == "" && !axisOK {
			continue
		}
		cursorData, first, count := wtCursorPacketData(i)
		out = append(out, wtDeviceInfo{
			Index: i, Name: name, Axis: axis, AxisIndex: axisIdx, AxisOK: axisOK,
			PacketData: wtDevicePacketData(i),
			CursorData: cursorData, CursorFirst: first, CursorCount: count,
		})
	}
	return out
}

// wtContextInfo 是 WTOpen 回填的上下文信息，写进日志头用来确认
// 消息基址、包字段、设备号和输出范围有没有被驱动改写。
type wtContextInfo struct {
	Open        bool
	Attempts    int
	Device      uint32
	Tried       []int
	MsgBase     uint32
	PktData     uint32
	PktMode     uint32
	HasPressure bool
	Context     string
	Candidates  []string

	InOrgX, InOrgY, InExtX, InExtY     int32
	OutOrgX, OutOrgY, OutExtX, OutExtY int32

	Axis      wtAxis
	AxisIndex int
	AxisOK    bool
}

// logContext 对应 wintab.h 的 LOGCONTEXTW（212 字节）。
// 两个坑都必须避开：
//  1. W 版的 lcName 是 WCHAR[40]，占 80 字节，不是 40 字节；
//  2. lcPktRate 在 lcDevice 和 lcPktData 之间，不能省。
//
// 之前这里按 A 版（40 字节名、无 lcPktRate）写成 144 字节，却调用 WTOpenW，
// 结果驱动在 W 布局的偏移 104 读 lcPktData 时，读到的其实是
// OutExtY/后面的零 —— 请求包为空，原版 Wacom 驱动便一个包都不发。
// OTD 的 Wintab shim 在 PktData=0 时会回退到默认包，所以本机看似正常，
// 这正是远端 PktData=0x0、整笔 0 包而本机有压感的区别。
type logContext struct {
	Name         [40]uint16
	Options      uint32
	Status       uint32
	Locks        uint32
	MsgBase      uint32
	Device       uint32
	PktRate      uint32
	PktData      uint32
	PktMode      uint32
	MoveMask     uint32
	BtnDnMask    uint32
	BtnUpMask    uint32
	InOrgX       int32
	InOrgY       int32
	InOrgZ       int32
	InExtX       int32
	InExtY       int32
	InExtZ       int32
	OutOrgX      int32
	OutOrgY      int32
	OutOrgZ      int32
	OutExtX      int32
	OutExtY      int32
	OutExtZ      int32
	SensitivityX int32
	SensitivityY int32
	SensitivityZ int32
	SysMode      uint32
	SysOrgX      int32
	SysOrgY      int32
	SysExtX      int32
	SysExtY      int32
	SysSensX     int32
	SysSensY     int32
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
//
// 一台机器可能枚举出两个同名 WACOM 设备，其中一个是幽灵/虚拟设备，打开后
// PktData 仍是 0、整笔无包。这里逐个设备尝试，优先选驱动真正回填了包字段
// （PktData != 0）且输出范围非零的上下文；都不可用时保留第一个能打开的。
func wtOpen(hwnd uintptr) (uintptr, uint32, wtContextInfo) {
	var info wtContextInfo
	if err := pWTOpen.Find(); err != nil {
		return 0, 0, info
	}
	if err := pWTInfoW.Find(); err != nil {
		return 0, 0, info
	}

	devs := wtDevices()
	n := len(devs)
	if n == 0 {
		n = wtDeviceCount()
	}
	if n <= 0 {
		n = 1
	}
	if n > 16 {
		n = 16
	}

	// 有的驱动只接受 CXO_MESSAGES，有的只接受 CXO_SYSTEM；两种都试，
	// 只有回填出 PK_NORMAL_PRESSURE 位的上下文才算拿到笔。
	optionModes := []struct {
		name string
		opts uint32
	}{
		{"messages", cxoMessages},
		{"system", cxoSystem},
		{"both", cxoSystem | cxoMessages},
	}

	var bestCtx uintptr
	var bestBase uint32
	var bestInfo wtContextInfo
	var candidates []string
	bestScore := -1

	for device := -1; device < n; device++ {
		info.Tried = append(info.Tried, device)

		// 请求压力位 + 坐标 + 按键；不请求倾斜/方向字段。
		// 设备级 DVC_PKTDATA 只报 0x1FF 时，笔形游标的 CSR_PKTDATA 仍带 0x400，
		// 所以固定请求里必须保留 PK_NORMAL_PRESSURE。
		packetMask := uint32(wtPacketData)

		for _, om := range optionModes {
			// 上一次进程的 context 可能还没被驱动释放，连续启动时 WTOpen 会失败；
			// 隔 150ms 重试，代价是启动最多多 300ms。
			for attempt := 0; attempt < 2; attempt++ {
				info.Attempts++
				var lc logContext
				contextLabel := "system"
				if device < 0 {
					// 先试系统上下文：让驱动自己选当前活动的数字化仪，
					// 比硬编码设备 0 更适合“枚举到多个同名设备”的机器。
					pWTInfoW.Call(wtiDefSysCtx, 0, uintptr(unsafe.Pointer(&lc)))
				} else {
					// 逐设备的数字化上下文（WTI_DDCTXS + device）是 Wacom 文档
					// 推荐的枚举方式；默认模板 WTI_DEFCONTEXT 只是虚拟上下文。
					// 个别驱动只实现 WTI_DSCTXS（系统数字化上下文），所以两条都试。
					contextLabel = "digitizer"
					r, _, _ := pWTInfoW.Call(uintptr(wtiDdctXs+device), 0, uintptr(unsafe.Pointer(&lc)))
					if r == 0 {
						contextLabel = "digitizer-sys"
						r, _, _ = pWTInfoW.Call(uintptr(wtiDsctXs+device), 0, uintptr(unsafe.Pointer(&lc)))
					}
					if r == 0 {
						contextLabel = "default"
						r, _, _ = pWTInfoW.Call(wtiDefContext, uintptr(device), uintptr(unsafe.Pointer(&lc)))
					}
					if r == 0 {
						contextLabel = "default-0"
						pWTInfoW.Call(wtiDefContext, 0, uintptr(unsafe.Pointer(&lc)))
					}
					lc.Device = uint32(device)
				}
				lc.Options = om.opts
				lc.MsgBase = wtDefBase
				lc.PktData = packetMask
				lc.PktMode = 0
				lc.MoveMask = packetMask
				lc.BtnDnMask = 0
				lc.BtnUpMask = 0
				for i, r := range []rune("SketchShot WinTab") {
					if i >= len(lc.Name) {
						break
					}
					lc.Name[i] = uint16(r)
				}
				ctx, _, _ := pWTOpen.Call(hwnd, uintptr(unsafe.Pointer(&lc)), 1)
				if ctx == 0 {
					if attempt < 1 {
						time.Sleep(150 * time.Millisecond)
					}
					continue
				}

				base := lc.MsgBase
				if base == 0 {
					base = wtDefBase
				}
				score := 0
				// 系统上下文在多设备机器上可能只是个空桩：能打开、PktData 却是 0。
				// 只要逐设备上下文能打开，就优先用它。
				if contextLabel != "system" {
					score += 30
				}
				if lc.PktData != 0 {
					score += 100
				}
				// 只有带 PK_NORMAL_PRESSURE 的上下文才是笔上下文；
				// 触控/鼠标设备即使 PktData 非零，也不能拿来当笔用。
				hasPressure := lc.PktData&pkPressure != 0
				if hasPressure {
					score += 200
				}
				if lc.OutExtX != 0 && lc.OutExtY != 0 {
					score += 10
				}
				if lc.InExtX != 0 && lc.InExtY != 0 {
					score += 5
				}
				candidates = append(candidates, fmt.Sprintf("dev=%d 类型=%s PktData=0x%X score=%d msg=0x%X out=%dx%d",
					device, contextLabel, lc.PktData, score, base, lc.OutExtX, lc.OutExtY))
				// 同一设备失败重试时，保留比上次更好的那个上下文。
				if score > bestScore {
					if bestCtx != 0 {
						wtClose(bestCtx)
					}
					bestCtx = ctx
					bestBase = base
					bestScore = score
					bestInfo = info
					bestInfo.Open = true
					bestInfo.Device = lc.Device
					bestInfo.MsgBase = base
					bestInfo.PktData = lc.PktData
					bestInfo.PktMode = lc.PktMode
					bestInfo.HasPressure = hasPressure
					bestInfo.Context = contextLabel
					bestInfo.InOrgX, bestInfo.InOrgY = lc.InOrgX, lc.InOrgY
					bestInfo.InExtX, bestInfo.InExtY = lc.InExtX, lc.InExtY
					bestInfo.OutOrgX, bestInfo.OutOrgY = lc.OutOrgX, lc.OutOrgY
					bestInfo.OutExtX, bestInfo.OutExtY = lc.OutExtX, lc.OutExtY
					// PhotoCraft 在打开上下文后立刻抢 overlap 优先级，获得焦点时再抢一次。
					// 没有这一步，驱动会把“按下 + 真实压力”的完整包发给别的上下文，
					// 我们这边只剩悬停包：buttons 恒 0、压力恒在悬停值（实测 0.210），看起来就是没压感。
					pWTOverlap.Call(ctx, 1)
					tracef("WTOpen candidate dev=%d ok ctx=0x%X msg=0x%X PktData=0x%X PktMode=0x%X score=%d pressure=%v",
						device, ctx, base, lc.PktData, lc.PktMode, score, hasPressure)
				} else {
					wtClose(ctx)
				}

				// 已经拿到带压力位的上下文，不必再试后面的设备。
				if hasPressure {
					break
				}
			}
		}
		if bestInfo.HasPressure {
			break
		}
	}

	if bestCtx == 0 {
		return 0, 0, info
	}

	// info.Tried 在循环中可能因扩容换了底层数组；bestInfo 是早期快照，
	// 这里重新拷一份完整候选列表，日志头才能看到实际试过哪些设备。
	bestInfo.Tried = append([]int(nil), info.Tried...)
	bestInfo.Attempts = info.Attempts
	bestInfo.Candidates = append([]string(nil), candidates...)

	// 压力轴范围必须问设备：Wacom 的 DVC_NPRESSURE 是 15（旧编号 4 读不到）。
	// 先问上下文实际使用的设备，问不到再回退默认设备 0。
	axis, axisIdx, axisOK := wtAxisAt(int(bestInfo.Device))
	if !axisOK && bestInfo.Device != 0 {
		axis, axisIdx, axisOK = wtAxisAt(0)
	}
	if axisOK {
		bestInfo.Axis, bestInfo.AxisIndex, bestInfo.AxisOK = axis, axisIdx, true
		if axis.Max > 1 {
			wtPressureMax = uint32(axis.Max)
		}
		tracef("WT pressure axis min=%d max=%d units=%d res=%d dvc=%d dev=%d",
			axis.Min, axis.Max, axis.Units, axis.Resolution, axisIdx, bestInfo.Device)
	}
	tracef("WTOpen selected ctx=0x%X msg=0x%X PktData=0x%X PktMode=0x%X dev=%d tried=%v",
		bestCtx, bestInfo.MsgBase, bestInfo.PktData, bestInfo.PktMode, bestInfo.Device, info.Tried)
	tracef("WT range In=%d,%d %dx%d Out=%d,%d %dx%d",
		bestInfo.InOrgX, bestInfo.InOrgY, bestInfo.InExtX, bestInfo.InExtY,
		bestInfo.OutOrgX, bestInfo.OutOrgY, bestInfo.OutExtX, bestInfo.OutExtY)
	return bestCtx, bestBase, bestInfo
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

// wtReadPacket 读 WinTab 包。每个 WT 消息对应驱动队列里的一个包，必须按消息
// 自带的 serial 读那一个；先排空 4 包再只取最后一包会跳过中间的压力采样，
// 起笔时压力从 0 直接跳到高值，看起来就是偶尔一次压力失控。
func wtReadPacket(ctx, serial uintptr) wtRawPacket {
	if ctx == 0 {
		return wtRawPacket{}
	}
	var buf [256]byte
	if serial != 0 {
		r, _, _ := pWTPacket.Call(ctx, serial, uintptr(unsafe.Pointer(&buf[0])))
		if r != 0 {
			return wtDecodePacket(&buf[0])
		}
	}
	r, _, _ := pWTPacket.Call(ctx, 0, uintptr(unsafe.Pointer(&buf[0])))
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
