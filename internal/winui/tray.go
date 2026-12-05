package winui

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

// 托盘常驻入口。截图窗口由托盘菜单按需创建，退出菜单才结束进程。
// 这里全部走 Win32，不引入第三方依赖，保持单文件小程序体积。

const (
	trayCallbackMessage = 0x8000 + 1 // WM_APP + 1
	trayID              = 1

	nimAdd     = 0
	nimDelete  = 2
	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004

	menuShot = 1001
	menuExit = 1002

	tpmRightButton = 0x0002
	tpmReturnCmd   = 0x0100
	tpmNoNotify    = 0x0080

	idiApplication = 32512
)

var (
	pShellNotifyIconW           = shell32.NewProc("Shell_NotifyIconW")
	pCreatePopupMenu            = user32.NewProc("CreatePopupMenu")
	pAppendMenuW                = user32.NewProc("AppendMenuW")
	pTrackPopupMenu             = user32.NewProc("TrackPopupMenu")
	pDestroyMenu                = user32.NewProc("DestroyMenu")
	pLoadIconW                  = user32.NewProc("LoadIconW")
	pCreateMutexW               = kernel32.NewProc("CreateMutexW")
	pCloseHandle                = kernel32.NewProc("CloseHandle")
	pGetCurrentThreadId         = kernel32.NewProc("GetCurrentThreadId")
	pGetWindowThreadProcessId   = user32.NewProc("GetWindowThreadProcessId")
	pAttachThreadInput          = user32.NewProc("AttachThreadInput")
	pGetForegroundWindow        = user32.NewProc("GetForegroundWindow")
	pSetLayeredWindowAttributes = user32.NewProc("SetLayeredWindowAttributes")
)

type notifyIconData struct {
	CbSize           uint32
	HWnd             uintptr
	UID              uint32
	Flags            uint32
	CallbackMessage  uint32
	HIcon            uintptr
	Tip              [128]uint16
	State            uint32
	StateMask        uint32
	Info             [256]uint16
	TimeoutOrVersion uint32
	InfoTitle        [64]uint16
	InfoFlags        uint32
	GUID             [16]byte
	BalloonIcon      uintptr
}

type tray struct {
	hwnd uintptr
	nid  notifyIconData
}

var (
	trayInstance  *tray
	shotRunning   atomic.Bool
	lastTrayShot  atomic.Int64
	trayClassName = "SketchShotTrayWnd"
	// trayNotifyHWND 非 0 表示当前进程带托盘（RunTray 里写入）。
	// 回车提交在后台完成，靠它区分「托盘模式」与 --screenshot 模式的结果反馈方式。
	trayNotifyHWND atomic.Uintptr
)

func trayUTF16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func trayLog(format string, args ...any) {
	f := filepath.Join(os.TempDir(), "sketchshot-tray.log")
	line := time.Now().Format("15:04:05.000 ") + fmt.Sprintf(format, args...) + "\n"
	fh, err := os.OpenFile(f, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err == nil {
		fh.WriteString(line)
		fh.Close()
	}
}

func trayWndProc(hwnd, msg, wparam, lparam uintptr) uintptr {
	t := trayInstance
	switch msg {
	case trayCallbackMessage:
		// WM_MOUSEMOVE 会随鼠标在托盘图标上移动高频触发；逐条落盘会把消息循环拖慢，
		// 只记录真正需要排查的点击/菜单事件。
		if lparam != 0x0200 {
			trayLog("tray callback lparam=0x%X", lparam)
		}
		switch lparam {
		case wmRButtonUp, 0x007B: // WM_CONTEXTMENU
			t.showMenu()
			return 0
		case wmLButtonUp, wmLButtonDblClk:
			tryTrayShot()
			return 0
		}
	case wmDestroy:
		if t != nil {
			t.removeIcon()
		}
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, msg, wparam, lparam)
	return r
}

func (t *tray) showMenu() {
	openTrayMenu()
}

// ---- 自绘托盘菜单 ----
// 系统 TrackPopupMenu 在无前台权限的后台进程里会返回 0 且不显示，
// 这里直接画一个 topmost 小窗口，点击项后执行，行为可控。

const (
	trayMenuClassName = "SketchShotTrayMenuWnd"
	wmKillFocus       = 0x0008
)

type trayMenu struct {
	hwnd  uintptr
	hover int
}

var trayMenuInstance *trayMenu

func trayMenuWndProc(hwnd, msg, wparam, lparam uintptr) uintptr {
	m := trayMenuInstance
	switch msg {
	case wmPaint:
		paintTrayMenu(hwnd)
		return 0
	case wmMouseMove:
		if m != nil {
			y := int(int16(uint16(lparam >> 16)))
			h := trayMenuMetrics()
			idx := y / h.itemH
			if idx < 0 || idx > 3 {
				idx = -1
			}
			if idx != m.hover {
				m.hover = idx
				pInvalidateRect.Call(hwnd, 0, 0)
			}
		}
		return 0
	case wmLButtonUp:
		if m != nil {
			y := int(int16(uint16(lparam >> 16)))
			m.click(y / trayMenuMetrics().itemH)
		}
		return 0
	case wmKeyDown:
		if m != nil {
			switch wparam {
			case 0x1B: // VK_ESCAPE
				m.close()
			case 0x0D: // VK_RETURN
				m.click(m.hover)
			}
		}
		return 0
	case wmKillFocus, wmActivate:
		if m != nil && (msg == wmKillFocus || (msg == wmActivate && int16(uint16(wparam)) == 0)) {
			m.close()
		}
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, msg, wparam, lparam)
	return r
}

type trayMenuMetric struct {
	scale    float64
	w, itemH int
}

func trayMenuMetrics() trayMenuMetric {
	s := 1.0
	if dpi, _, _ := pGetDpiForWindow.Call(trayInstance.hwnd); dpi > 0 {
		s = float64(dpi) / 96.0
	}
	if s < 1 {
		s = 1
	}
	return trayMenuMetric{scale: s, w: int(150 * s), itemH: int(36 * s)}
}

func openTrayMenu() {
	if trayMenuInstance != nil {
		trayMenuInstance.close()
	}
	var pt point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	met := trayMenuMetrics()
	sw, _, _ := pGetSystemMetrics.Call(0)
	sh, _, _ := pGetSystemMetrics.Call(1)
	x, y := int(pt.X), int(pt.Y)
	// 贴边时向另一侧翻，别压在托盘图标上（否则点菜单会点到通知区域）
	if x+met.w > int(sw) {
		x = x - met.w
	}
	if x < 0 {
		x = int(sw) - met.w
	}
	if y+met.itemH*4 > int(sh) {
		y = y - met.itemH*4 - int(4*met.scale)
	}
	if y < 0 {
		y = int(sh) - met.itemH*4
	}
	hinst, _, _ := pGetModuleHandleW.Call(0)
	hwnd, _, _ := pCreateWindowExW.Call(wsExTopmost|wsExToolWindow,
		uintptr(unsafe.Pointer(trayUTF16(trayMenuClassName))), 0,
		wsPopup, uintptr(x), uintptr(y), uintptr(met.w), uintptr(met.itemH*4), 0, 0, hinst, 0)
	if hwnd == 0 {
		trayLog("custom menu create failed")
		return
	}
	trayMenuInstance = &trayMenu{hwnd: hwnd, hover: -1}
	pShowWindow.Call(hwnd, 5) // SW_SHOW
	pSetForegroundWindow.Call(hwnd)
	pInvalidateRect.Call(hwnd, 0, 0)
}

func (m *trayMenu) click(idx int) {
	if idx == 0 {
		m.close()
		startScreenshot()
		return
	}
	if idx == 1 {
		m.close()
		openSaveFolder()
		return
	}
	if idx == 2 {
		m.close()
		openSettings()
		return
	}
	if idx == 3 {
		m.close()
		if trayInstance != nil {
			pDestroyWindow.Call(trayInstance.hwnd)
		}
	}
}

// openSaveFolder 用资源管理器打开当前的保存目录。
func openSaveFolder() {
	dir := currentSaveDir()
	os.MkdirAll(dir, 0o755)
	pShellExecuteW.Call(0,
		uintptr(unsafe.Pointer(trayUTF16("open"))),
		uintptr(unsafe.Pointer(trayUTF16(dir))),
		0, 0, 1) // SW_SHOWNORMAL
}

func (m *trayMenu) close() {
	if m.hwnd != 0 {
		hwnd := m.hwnd
		m.hwnd = 0
		pDestroyWindow.Call(hwnd)
	}
	if trayMenuInstance == m {
		trayMenuInstance = nil
	}
}

func paintTrayMenu(hwnd uintptr) {
	var ps paintStruct
	hdc, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	if hdc == 0 {
		return
	}
	defer pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	var rc rect
	pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
	w, h := int(rc.Right), int(rc.Bottom)
	met := trayMenuMetrics()

	bg, _, _ := pCreateSolidBrush.Call(mkColor(255, 255, 255))
	pFillRect.Call(hdc, uintptr(unsafe.Pointer(&rc)), bg)
	pDeleteObject.Call(bg)

	// 1px 边框
	border, _, _ := pCreateSolidBrush.Call(mkColor(196, 198, 204))
	for _, r := range []rect{
		{0, 0, int32(w), 1}, {0, int32(h - 1), int32(w), int32(h)},
		{0, 0, 1, int32(h)}, {int32(w - 1), 0, int32(w), int32(h)},
	} {
		pFillRect.Call(hdc, uintptr(unsafe.Pointer(&r)), border)
	}
	pDeleteObject.Call(border)

	if m := trayMenuInstance; m != nil && m.hover >= 0 {
		hr := rect{1, int32(m.hover * met.itemH), int32(w - 1), int32((m.hover + 1) * met.itemH)}
		hb, _, _ := pCreateSolidBrush.Call(mkColor(240, 241, 244))
		pFillRect.Call(hdc, uintptr(unsafe.Pointer(&hr)), hb)
		pDeleteObject.Call(hb)
	}
	// 两项之间细分隔线
	sep, _, _ := pCreateSolidBrush.Call(mkColor(236, 237, 240))
	sr := rect{10, int32(met.itemH * 3), int32(w - 10), int32(met.itemH*3 + 1)}
	pFillRect.Call(hdc, uintptr(unsafe.Pointer(&sr)), sep)
	pDeleteObject.Call(sep)

	font, _, _ := pCreateFontW.Call(uintptr(-int(14*met.scale)), 0, 0, 0, 400, 0, 0, 0,
		1, 0, 0, 0, 0, uintptr(unsafe.Pointer(trayUTF16("Microsoft YaHei UI"))))
	if font != 0 {
		old, _, _ := pSelectObject.Call(hdc, font)
		defer pSelectObject.Call(hdc, old)
		defer pDeleteObject.Call(font)
	}
	pSetBkMode.Call(hdc, 1)
	pSetTextColor.Call(hdc, mkColor(28, 30, 34))
	labels := []string{"截图", "打开作品目录", "设置", "退出"}
	for i, s := range labels {
		r := rect{int32(18 * met.scale), int32(i * met.itemH), int32(w - 8), int32((i + 1) * met.itemH)}
		pDrawTextW.Call(hdc, uintptr(unsafe.Pointer(trayUTF16(s))), ^uintptr(0),
			uintptr(unsafe.Pointer(&r)), 0x0004|0x0020) // DT_VCENTER|DT_SINGLELINE
	}
}

func (t *tray) removeIcon() {
	t.nid.Flags = 0
	pShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&t.nid)))
}

// tryTrayShot 处理托盘单击。双击会连续发 WM_LBUTTONUP / WM_LBUTTONDBLCLK，
// 用 700ms 时间去抖，保证一次点击只进一次截图。
func tryTrayShot() {
	now := time.Now().UnixNano()
	prev := lastTrayShot.Load()
	if prev != 0 && time.Duration(now-prev) < 700*time.Millisecond {
		return
	}
	if !lastTrayShot.CompareAndSwap(prev, now) {
		return
	}
	startScreenshot()
}

func startScreenshot() {
	if !shotRunning.CompareAndSwap(false, true) {
		trayLog("shot skipped: running=%v", shotRunning.Load())
		return
	}
	go func() {
		// 截图覆盖层是独立顶层窗口，必须固定在自己的 OS 线程上跑消息循环。
		runtime.LockOSThread()
		defer shotRunning.Store(false)
		t0 := time.Now()
		w, err := NewWindow()
		trayLog("shot window err=%v in %v", err, time.Since(t0).Round(time.Millisecond))
		if err != nil {
			messageBox("速写截图", "启动截图失败："+err.Error())
			return
		}
		w.Run()
		trayLog("shot done")
	}()
}

func messageBox(title, text string) {
	pMessageBoxW.Call(0, uintptr(unsafe.Pointer(trayUTF16(text))),
		uintptr(unsafe.Pointer(trayUTF16(title))), 0x00000010)
}

// RunTray 常驻托盘，右键菜单提供“截图 / 退出”。默认启动走这里。
func RunTray() error {
	runtime.LockOSThread()

	// 单实例：已有托盘进程时直接退出，避免任务栏出现多个图标。
	// CreateMutexW 新建对象时不会把 last error 归零，只会保留线程上一次的错误码
	// （实测常见 183 = ERROR_ALREADY_EXISTS），所以先显式清零再判断。
	pSetLastError.Call(0)
	mutex, _, lastErr := pCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(trayUTF16("SketchShotTraySingleton"))))
	if mutex != 0 {
		defer pCloseHandle.Call(mutex)
		if lastErr == syscall.Errno(183) { // ERROR_ALREADY_EXISTS
			return nil
		}
	}

	hinst, _, _ := pGetModuleHandleW.Call(0)
	icon, _, _ := pLoadIconW.Call(0, idiApplication)
	wc := wndClassEx{
		CbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
		LpfnWndProc:   syscall.NewCallback(trayWndProc),
		HInstance:     hinst,
		HIcon:         icon,
		HIconSm:       icon,
		LpszClassName: trayUTF16(trayClassName),
	}
	atom, _, err := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	if atom == 0 {
		return fmt.Errorf("注册托盘窗口类失败: %v", err)
	}
	menuWC := wndClassEx{
		CbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
		LpfnWndProc:   syscall.NewCallback(trayMenuWndProc),
		HInstance:     hinst,
		LpszClassName: trayUTF16(trayMenuClassName),
	}
	menuAtom, _, menuErr := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&menuWC)))
	if menuAtom == 0 {
		return fmt.Errorf("注册托盘菜单窗口类失败: %v", menuErr)
	}
	// 隐藏的顶层 WS_POPUP 窗口，只作为托盘图标的消息窗口和单实例宿主。
	// 用 layered 全透明保证它不出现在屏幕上。
	hwnd, _, err := pCreateWindowExW.Call(wsExLayered|wsExToolWindow,
		uintptr(unsafe.Pointer(trayUTF16(trayClassName))), 0,
		wsPopup, 0, 0, 1, 1, 0, 0, hinst, 0)
	if hwnd == 0 {
		return fmt.Errorf("创建托盘窗口失败: %v", err)
	}

	t := &tray{hwnd: hwnd}
	trayInstance = t
	// 0 尺寸放到屏幕外，只为让托盘菜单能拿到前台焦点，不会出现在任务栏。
	pShowWindow.Call(hwnd, 8)                       // SW_SHOWNA
	pSetLayeredWindowAttributes.Call(hwnd, 0, 0, 2) // LWA_ALPHA=2，全透明
	t.nid = notifyIconData{
		HWnd:            hwnd,
		UID:             trayID,
		Flags:           nifMessage | nifIcon | nifTip,
		CallbackMessage: trayCallbackMessage,
		HIcon:           icon,
	}
	t.nid.CbSize = uint32(unsafe.Sizeof(t.nid))
	copy(t.nid.Tip[:], []uint16{'速', '写', '截', '图', ' ', '·', ' ', '右', '键', '菜', '单', '截', '图', 0})
	if ok, _, err := pShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&t.nid))); ok == 0 {
		return fmt.Errorf("添加托盘图标失败: %v", err)
	}
	defer t.removeIcon()
	trayNotifyHWND.Store(hwnd)
	defer trayNotifyHWND.Store(0)

	var m msg
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		switch int32(r) {
		case 0, -1:
			return nil
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}
