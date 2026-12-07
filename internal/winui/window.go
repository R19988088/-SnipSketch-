package winui

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"sketchshot/internal/app"
	"sketchshot/internal/core"
)

const (
	className    = "SketchShotOverlayWindow"
	wmAppPaint   = 0x8001 // WM_APP + 1：Run 启动时自绘一次，兜底系统不发 WM_PAINT 的情况
	wmAppToast   = 0x8002 // WM_APP + 2：后台复制/保存完成后回主线程显示提示
	wmSetFocus   = 0x0007
	wmSetCursor  = 0x0020
	wmActivate   = 0x0006
	wmClose      = 0x0010
	gwlpUserData = -21
	// penFirstDabPressure 是数位板每次落笔第一针的固定压力。
	// 驱动/指针 API 的首个按下包压力经常是 0 或滞后值，不能拿它定第一颗章。
	penFirstDabPressure = 0.01
	// POINTER_TYPE 的取值：笔 3、触摸 2、鼠标 4、触摸板 5。
	// GetPointerPenInfo 在个别驱动/首包上会误报成功，不能只凭它判断是不是笔。
	pointerTypeTouch    = 2
	pointerTypePen      = 3
	pointerTypeMouse    = 4
	pointerTypeTouchpad = 5
)

// pendingOutputs 记录还在后台写剪贴板/存盘的任务。窗口消息循环退出前必须等它们写完，
// 否则 --screenshot 模式下窗口一关进程就退，PNG 文件可能只落了一半。
var pendingOutputs sync.WaitGroup

// WaitPending 等待所有后台提交任务结束。
func WaitPending() { pendingOutputs.Wait() }

type paintStruct struct {
	Hdc        uintptr
	FErase     int32
	RcPaint    rect
	FRestore   int32
	FIncUpdate int32
	Reserved   [32]byte
}

type Window struct {
	hwnd           uintptr
	app            *app.App
	vx, vy, vw, vh int
	dpi            float64

	back    *core.Image
	backDC  uintptr
	backBmp uintptr
	oldBmp  uintptr

	// tbWin 是工具条的独立分层窗口，面板、描边和外侧投影都按像素 alpha 合成。
	tbWin *toolbarWindow
	// ppWin 是参数面板的独立窗口，底图用系统菜单色，同样由系统画投影。
	ppWin *popupWindow

	text *GdiText

	lastPaint    time.Time
	pointerDown  bool
	mouseDown    bool
	dragging     bool
	paintPending bool
	penBuf       []string
	penLogCount  int
	wtBuf        []string
	wtLogs       int
	wtRawLogs    int
	wtHiLogs     int
	wtCtx        uintptr
	wtMsg        uint32
	wtInfo       wtContextInfo
	wtDisabled   bool
	wtPressure   float64
	wtAt         time.Time
	wtMsgAt      time.Time
	wtDown       bool
	wtLastRaw    wtRawPacket
	wtLastValid  bool
	// wtNear 是 WinTab 的 proximity：笔悬停在板面上方就已经为真，
	// 不依赖按下包或压力。用它认笔，不能用“等到有压力再说”。
	wtNear bool
	// wtAt/wtDown/wtPressure 只反映 WinTab 的当前包；不参与跨帧保持。
	strokeOn bool
	// wtStrokeOn 表示当前这一笔是由 WinTab 包自身驱动坐标的（纯 Wintab 模式）。
	// 这时不能再让 WM_MOUSE 副本落第二笔墨。
	wtStrokeOn bool
	// penCursorShown 记录是否为“方形底色/选区”强制显示过系统光标；
	// 笔接触时 Windows 会把光标藏掉，单纯 SetCursor 有时不生效。
	penCursorShown bool
	wtLastX    float64
	wtLastY    float64
	// penContactAt 是当前接触开始的时间。WinTab 上一笔的最后一包可能还在
	// 250ms 新鲜期内；只有采样时间不早于这次接触，才是这一笔的压力。
	penContactAt time.Time
	// penStrokeActive 表示当前这笔已经确认是数位板（而不是鼠标）。
	// 有些 Wacom 在 Windows Ink 关闭时把笔发成 PT_MOUSE，只能靠 WinTab 的
	// 按下包把它认回来；整笔都要沿用这个判定，不能只在按下那一帧认。
	penStrokeActive bool
	// penCur 是当前这一笔的笔识别/压力记录；抬笔后异步写入 exe 旁的 pen-input.log。
	// 只在窗口线程读写，不加锁。
	penCur     *penStrokeRecord
	toast      string
	toastUntil time.Time
	// toastNext 是后台线程要回主线程显示的那句话；锁只保护这一个字段。
	toastMu   sync.Mutex
	toastNext string
	// committing 防止连按回车重复提交。
	committing bool
	timerID    uintptr
	closed     bool
	hInst      uintptr
}

var (
	activeWindow *Window
	mainClosed   bool

	// overlayClassOnce 保证覆盖层窗口类在一个进程里只注册一次（托盘模式会连开多次截图）。
	overlayClassOnce sync.Once
	overlayClassErr  error
)

const errClassAlreadyExists = syscall.Errno(1410) // ERROR_CLASS_ALREADY_EXISTS

// NewWindow 抓屏、建窗口。
func init() {
	app.TraceEnter = traceEnter
	app.TraceLog = tracef
}

func NewWindow() (*Window, error) {
	TraceInit()
	// DPI 感知已在进程启动时统一设置，这里不再重复（过早调用 GetDpiForWindow
	// 会把上下文固定成 unaware，和 Screen 的物理尺寸打架）。
	dpi := SystemDPI()
	im, vx, vy, err := CaptureScreen()
	if err != nil {
		return nil, err
	}
	vw, vh := im.W, im.H

	// 单例：上一次没退干净的覆盖窗口会挡住整个桌面，启动时先把它关掉，避免叠加。
	// 旧实现固定 sleep 500ms，会把每次托盘截图都拖慢半秒；改成最多 300ms 的短轮询。
	// FindWindowW 的第一个参数才是类名：之前把类名当成了窗口标题，这个兜底从来没生效过。
	if old, _, _ := pFindWindowW.Call(uintptr(unsafe.Pointer(utf16Ptr(className))), 0); old != 0 {
		tracef("closing stale overlay %v", old)
		pPostMessageW.Call(old, wmClose, 0, 0)
		for i := 0; i < 15; i++ {
			time.Sleep(20 * time.Millisecond)
			old, _, _ = pFindWindowW.Call(uintptr(unsafe.Pointer(utf16Ptr(className))), 0)
			if old == 0 {
				break
			}
		}
	}

	w := &Window{
		vx: vx, vy: vy, vw: vw, vh: vh, dpi: dpi,
		app:  app.New(im, vx, vy, dpi),
		text: NewGdiText(dpi),
	}
	// 工具条直接合成在全屏覆盖层里。独立 TOPMOST 小窗在部分 DPI/多屏环境会被
	// 主覆盖层压住，表现为工具条“存在但看不见”；内部合成更稳，也省一层建窗开销。
	w.app.ToolbarOnSeparateWindow = false
	w.app.OnText = w.askText
	w.app.TextR = w.text
	w.app.OnCancel = func() { w.close() }
	w.app.OnDone = func(img *image.RGBA) { w.finish(img, true) }
	w.app.OnCopy = func(img *image.RGBA) { w.copyAsync(img) }
	w.app.OnSave = func(img *image.RGBA) { w.saveAsync(img) }
	w.app.OnPin = func(img *image.RGBA) {
		// 贴图：把选区钉在光标处，主覆盖层随即关闭，但进程继续为贴图服务
		CreatePin(img, int(w.app.Cursor.X)+w.vx, int(w.app.Cursor.Y)+w.vy)
		w.close()
	}

	// 注册窗口类
	hInst, _, _ := pGetModuleHandleW.Call(0)
	w.hInst = hInst
	// 托盘模式一个进程会连开多次截图，类只注册一次；
	// 重复注册会拿到 ERROR_CLASS_ALREADY_EXISTS，第二次截图就起不来。
	// NewCallback 也放进 Once 里，避免每次截图都占一个回调槽。
	overlayClassOnce.Do(func() {
		cursor, _, _ := pLoadCursorW.Call(0, idcCross)
		wc := wndClassEx{
			CbSize:        wndClassExSize,
			Style:         0,
			LpfnWndProc:   syscall.NewCallback(wndProc),
			HInstance:     hInst,
			HCursor:       cursor,
			LpszClassName: utf16Ptr(className),
		}
		if r, _, err := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
			if e, ok := err.(syscall.Errno); !ok || e != errClassAlreadyExists {
				overlayClassErr = fmt.Errorf("RegisterClassExW 失败: %v", err)
			}
		}
	})
	if overlayClassErr != nil {
		return nil, overlayClassErr
	}
	tracef("stage class ok")
	hwnd, _, err := pCreateWindowExW.Call(
		wsExTopmost|wsExToolWindow|wsExAppWindow,
		uintptr(unsafe.Pointer(utf16Ptr(className))),
		uintptr(unsafe.Pointer(utf16Ptr("速写截图"))),
		wsPopup|wsVisible,
		uintptr(int32ToUintptr(vx)), uintptr(int32ToUintptr(vy)),
		uintptr(vw), uintptr(vh),
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return nil, fmt.Errorf("CreateWindowExW 失败: %v", err)
	}
	w.hwnd = hwnd
	activeWindow = w
	tracef("stage hwnd ok")

	// 指针消息：默认只让笔走 WM_POINTER；鼠标走 WM_MOUSE 兜底。
	// EnableMouseInPointer 会改变整个进程的鼠标指针路径，部分 Wacom 驱动在
	// 鼠标模式下会被它卡住（点开截图后笔不能动）。需要旧行为时显式打开：
	// SKETCHSHOT_MOUSE_IN_POINTER=1。笔本身的 WM_POINTER 不受影响。
	mouseInPointer := false
	if os.Getenv("SKETCHSHOT_MOUSE_IN_POINTER") == "1" {
		if err := pEnableMouseInPointer.Find(); err == nil {
			if r, _, _ := pEnableMouseInPointer.Call(1); r != 0 {
				mouseInPointer = true
			}
		}
	}
	tracef("stage mouse-in-pointer=%v", mouseInPointer)

	w.makeBack()
	tracef("stage makeBack ok")
	if w.back != nil {
		tracef("stage prepare start")
		w.app.Prepare(w.back)
		tracef("stage prepare done")
	}
	// 用真实鼠标位置初始化光标，放大镜才不会停在左上角
	var cur point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&cur)))
	tracef("stage cursor done")
	w.app.Cursor = core.Pt{X: float64(cur.X - int32(vx)), Y: float64(cur.Y - int32(vy))}

	// 必须先显示并抢到前台/键盘焦点，再打开 WinTab 上下文。
	// Wacom 实现只有在应用拥有键盘焦点时才把笔数据发给该上下文；
	// 在未聚焦的窗口上 WTOpen，部分驱动会返回一个 PktData=0 的空上下文，
	// 之后即使窗口聚焦也不会恢复，表现就是整笔 WT 0 包、没有压感。
	tracef("stage show start")
	pShowWindow.Call(hwnd, swShow)
	tracef("stage show done")
	activateOverlay(hwnd)
	tracef("stage fg done")
	fgOK, focusOK := overlayFocusState(hwnd)

	tracef("stage wtOpen start")
	// Windows Ink 之外再开一条 WinTab：驱动没开 Ink 时靠它拿真实笔压。
	// SKETCHSHOT_INPUT=ink 时只测 Pointer，不打开 WinTab；=wintab 时只测 WinTab。
	wtDisabled := os.Getenv("SKETCHSHOT_NO_WINTAB") != "" || !inputMode.Wintab
	w.wtDisabled = wtDisabled
	if !wtDisabled {
		ctx, base, info := wtOpen(hwnd)
		w.wtInfo = info
		if ctx != 0 {
			w.wtCtx, w.wtMsg = ctx, base
			if w.app != nil {
				w.app.PenSource = "WT·待包"
			}
		}
	}
	tracef("stage wtOpen done ctx=%v", w.wtCtx != 0)
	// 笔/压力日志：把这次窗口实际拿到的 WinTab 状态和设备名写进 exe 旁的
	// pen-input.log 头，即使一笔没画也先创建文件，方便直接找到。
	penLog.noteEnv(penLogEnv{
		wintabReady:       w.wtCtx != 0,
		wintabDisabled:    wtDisabled,
		ctx:               w.wtInfo,
		devices:           wtDevices(),
		mouseInPointer:    mouseInPointer,
		captureFallback:   captureFallbackUsed,
		wintabDLL:         wtDLLPath(),
		wintabSelection:   wintabSelection,
		wintabConflict:    wintabConflict,
		inputMode:         inputMode.Name,
		inkEnabled:        inputMode.Ink,
		overlayForeground: fgOK,
		overlayFocus:      focusOK,
	})

	// 不再在创建阶段同步 UpdateWindow：窗口是全屏 topmost，DWM 会在这里等待窗口处理
	// 合成消息，而消息循环还没开始跑，实测会死锁（窗口出来但完全无响应）。
	// 第一次 WM_PAINT 交给 Run 的消息循环自然触发。
	tracef("READY pen=%s wintab=%v", w.app.PenSource, w.wtCtx != 0)
	// 把光标限制在虚拟桌面内，避免拖到屏幕外
	return w, nil
}

// activateOverlay 强制把全屏覆盖层变成前台/焦点窗口。
// 只调 SetForegroundWindow 在托盘进程里不一定成功：截图窗口跑在另一个线程，
// 前台锁会让它只显示、不拿键盘焦点，表现就是 [ ] 调笔宽没反应、
// 笔的 WM_POINTER 也可能被别的窗口吃掉。这里临时 attach 到前台线程再设置。
func activateOverlay(hwnd uintptr) {
	pBringWindowToTop.Call(hwnd)
	pSetActiveWindow.Call(hwnd)

	fg, _, _ := pGetForegroundWindow.Call()
	curThread, _, _ := pGetCurrentThreadId.Call()
	fgThread := uintptr(0)
	if fg != 0 {
		fgThread, _, _ = pGetWindowThreadProcessId.Call(fg, 0)
	}
	attached := false
	if fgThread != 0 && fgThread != curThread {
		if r, _, _ := pAttachThreadInput.Call(curThread, fgThread, 1); r != 0 {
			attached = true
		}
	}
	pSetForegroundWindow.Call(hwnd)
	pSetActiveWindow.Call(hwnd)
	pSetFocus.Call(hwnd)
	pBringWindowToTop.Call(hwnd)
	if attached {
		pAttachThreadInput.Call(curThread, fgThread, 0)
	}
}

func overlayFocusState(hwnd uintptr) (bool, bool) {
	foreground, _, _ := pGetForegroundWindow.Call()
	focus, _, _ := pGetFocus.Call()
	return foreground == hwnd, focus == hwnd
}

func (w *Window) makeBack() {
	memDC, _, _ := pCreateCompatibleDC.Call(0)
	bi := bitmapInfo{}
	bi.Header.BiSize = 40
	bi.Header.BiWidth = int32(w.vw)
	bi.Header.BiHeight = -int32(w.vh)
	bi.Header.BiPlanes = 1
	bi.Header.BiBitCount = 32
	bi.Header.BiCompression = biRGB
	var bits unsafe.Pointer
	hbm, _, _ := pCreateDIBSection.Call(memDC, uintptr(unsafe.Pointer(&bi)), dibRGBColors, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if hbm == 0 || bits == nil {
		return
	}
	old, _, _ := pSelectObject.Call(memDC, hbm)
	w.backDC = memDC
	w.backBmp = hbm
	w.oldBmp = old
	w.back = &core.Image{W: w.vw, H: w.vh, Pix: unsafe.Slice((*uint32)(bits), w.vw*w.vh)}
}

// AutoClose 用于冒烟测试：窗口显示 ms 毫秒后自动退出。
func (w *Window) AutoClose(ms uintptr) {
	if ms > 0 {
		w.timerID, _, _ = pSetTimer.Call(w.hwnd, 0, ms, 0)
		// 定时器是双保险：WM_TIMER 万一被别的消息挤掉，这里直接投一条 WM_CLOSE
		time.AfterFunc(time.Duration(ms)*time.Millisecond, func() {
			pPostMessageW.Call(w.hwnd, wmClose, 0, 0)
		})
	}
}

// Run 进入消息循环。
func (w *Window) Run() {
	tracef("RUN enter")
	defer tracef("RUN exit")
	// 窗口关掉时后台可能还在写剪贴板/存盘，等它们写完再让进程退出
	defer pendingOutputs.Wait()
	// 先塞一条自绘消息：实测窗口有时收不到系统 WM_PAINT，屏幕会停在未初始化状态，
	// 看起来就像卡死。PostMessage 不阻塞，不必像 UpdateWindow 那样等窗口过程。
	r0, _, e0 := pPostMessageW.Call(w.hwnd, wmAppPaint, 0, 0)
	tracef("post app paint r=%d err=%v hwnd=0x%X", r0, e0, w.hwnd)
	var m msg
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		switch int32(r) {
		case 0:
			return
		case -1:
			return
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
		if w.closed && len(pinWindows) == 0 {
			return
		}
	}
}

func (w *Window) invalidate() {
	if w.app != nil {
		w.app.InvalidateChrome()
	}
	w.refresh()
}

// refresh 提交脏区并只把脏区拷到窗口，避免每帧整屏 BitBlt。
func (w *Window) refresh() {
	if w.back == nil || w.app == nil || w.hwnd == 0 {
		return
	}
	t0 := time.Now()
	rects := w.app.CommitRects()
	if d := time.Since(t0); d > 15*time.Millisecond {
		if len(rects) > 0 {
			tracef("SLOW Commit %v rects=%d first=%v", d.Round(time.Microsecond), len(rects), rects[0])
		} else {
			tracef("SLOW Commit %v rects=0", d.Round(time.Microsecond))
		}
	}
	if w.paintPending {
		w.paintPending = false
		pKillTimer.Call(w.hwnd, 1)
	}
	if len(rects) == 0 {
		w.syncToolbar()
		return
	}
	hdc, _, _ := pGetDC.Call(w.hwnd)
	t1 := time.Now()
	for _, r := range rects {
		w.blit(hdc, r)
	}
	pReleaseDC.Call(w.hwnd, hdc)
	if d := time.Since(t1); d > 8*time.Millisecond {
		tracef("SLOW blit %v %d块", d.Round(time.Microsecond), len(rects))
	}
	w.lastPaint = time.Now()
	w.syncToolbar()
}

// syncToolbar 把工具条位图与位置同步到独立窗口。
// 工具条隐藏（未选区）时窗口一并隐藏，避免空窗口留在屏幕上。
func (w *Window) syncToolbar() {
	if w.app == nil || !w.app.ToolbarOnSeparateWindow {
		return
	}
	box, _, popup := w.app.ToolbarBox()
	if !box.Empty() && w.tbWin == nil {
		if tb, err := newToolbarWindow(w.hwnd); err == nil {
			w.tbWin = tb
		} else {
			w.app.ToolbarOnSeparateWindow = false
			w.app.InvalidateAll()
			tracef("toolbar window failed: %v", err)
		}
	}
	if !popup.Empty() && w.ppWin == nil {
		if pw, err := newPopupWindow(w.hwnd); err == nil {
			w.ppWin = pw
		} else {
			tracef("popup window failed: %v", err)
		}
	}
	if w.tbWin != nil {
		w.tbWin.set(box, w.app.ProgramImage(), w.app.ProgVersion)
	}
	if w.ppWin != nil {
		w.ppWin.set(popup, w.app.PopupImage(), w.app.PopupVersion(), w.dpi)
	}
}

// refreshMove 指针移动的刷新。笔每分钟可达 240 帧，全速提交会把 DWM 队列压满（表现为越画越卡），
// 所以限到约 160fps；被跳过的那帧用 9ms 定时器兜底，保证最后一个采样一定落屏。
func (w *Window) refreshMove() {
	if time.Since(w.lastPaint) < 6*time.Millisecond {
		if !w.paintPending {
			w.paintPending = true
			pSetTimer.Call(w.hwnd, 1, 9, 0)
		}
		return
	}
	w.refresh()
}

func (w *Window) blit(hdc uintptr, r core.Rect) {
	pBitBlt.Call(hdc, iu(r.X), iu(r.Y), uintptr(r.W), uintptr(r.H), w.backDC, iu(r.X), iu(r.Y), srcCopy)
}

// iu 把可能为负的坐标安全转成 syscall 参数。
func iu(v int) uintptr {
	if v < 0 {
		return uintptr(uint32(v))
	}
	return uintptr(v)
}

func (w *Window) paint(hdc uintptr) {
	if w.back == nil {
		return
	}
	r := w.app.CommitRects()
	if len(r) > 0 {
		for _, rr := range r {
			w.blit(hdc, rr)
		}
		w.syncToolbar()
		return
	}
	pBitBlt.Call(hdc, 0, 0, uintptr(w.vw), uintptr(w.vh), w.backDC, 0, 0, srcCopy)
	w.syncToolbar()
}

// CloseNow 立即销毁窗口（诊断用，不等消息循环）。
func (w *Window) CloseNow() { w.close() }

func (w *Window) close() {
	if w.closed {
		return
	}
	tracef("CLOSE")
	w.closed = true
	// 没等到抬笔就关窗时把当前这一笔收尾，别丢最后一段压力数据。
	w.endPenStroke("窗口关闭，未收到抬笔")
	// 同步关掉 WinTab 上下文：异步关的话驱动可能来不及释放，下一次启动 WTOpen 会失败
	if w.wtCtx != 0 {
		wtClose(w.wtCtx)
		w.wtCtx = 0
	}
	mainClosed = true
	if w.tbWin != nil {
		w.tbWin.destroy()
		w.tbWin = nil
	}
	if w.ppWin != nil {
		w.ppWin.destroy()
		w.ppWin = nil
	}
	pDestroyWindow.Call(w.hwnd)
	if len(pinWindows) == 0 {
		pPostQuitMessage.Call(0)
	}
}

// finish 收起覆盖层，把复制/存盘交给后台线程。
// 消息循环上只剩一次导出（4K 全屏约 30ms）；PNG 编码、DIB 打包和写盘（合计数百毫秒）
// 全部挪走，回车不再等待，覆盖层当帧消失。
func (w *Window) finish(img *image.RGBA, exit bool) {
	if w.committing {
		return
	}
	w.committing = true
	pendingOutputs.Add(1)
	go func() {
		defer pendingOutputs.Done()
		msg, ok := commitShot(img)
		tracef("commit done ok=%v toastMode=%v msg=%q", ok, trayNotifyHWND.Load() != 0, msg)
		if trayNotifyHWND.Load() == 0 {
			// --screenshot 模式窗口一关进程就退，只把失败弹出来
			if !ok {
				messageBox("速写截图", msg)
			}
			return
		}
		if ok {
			msg = "已复制到剪贴板，已保存"
		}
		showResultToast(msg, ok)
	}()
	if exit {
		// 投 WM_CLOSE 而不是就地销毁：当前这条键盘/指针消息先跑完，窗口再按正常流程收尾。
		pPostMessageW.Call(w.hwnd, wmClose, 0, 0)
	}
}

// commitShot 先写 CF_DIB（30ms 级，回车后马上能粘贴），再把同一份 PNG 补进剪贴板并落盘。
// PNG 只编码一次，剪贴板与文件共用。
func commitShot(img *image.RGBA) (string, bool) {
	clipErr := SetClipboardDIB(img)
	pngData, pngErr := EncodePNG(img)
	if clipErr != nil && pngErr == nil {
		// DIB 没写进去（剪贴板被别的程序占着）时，退回 PNG 单独写一次
		clipErr = CopyPNGToClipboard(pngData, img)
	}
	if clipErr == nil && pngErr == nil {
		AppendClipboardPNG(pngData)
	}

	p := defaultSavePath()
	var saveErr error
	if pngErr != nil {
		saveErr = pngErr
	} else {
		saveErr = os.WriteFile(p, pngData, 0o644)
	}
	switch {
	case clipErr == nil && saveErr == nil:
		return "已复制到剪贴板，并保存到 " + p, true
	case clipErr == nil:
		return "已复制到剪贴板（保存失败: " + saveErr.Error() + "）", false
	case saveErr == nil:
		return "已保存到 " + p + "（复制失败: " + clipErr.Error() + "）", false
	default:
		return "复制与保存均失败: " + clipErr.Error(), false
	}
}

// copyAsync 复制按钮/Ctrl+C：剪贴板在后台写，窗口保持可交互，写完再把提示投回主线程。
func (w *Window) copyAsync(img *image.RGBA) {
	pendingOutputs.Add(1)
	go func() {
		defer pendingOutputs.Done()
		err := SetClipboardDIB(img)
		if err == nil {
			if data, encErr := EncodePNG(img); encErr == nil {
				AppendClipboardPNG(data)
			}
		}
		if err != nil {
			w.postToast("复制失败: " + err.Error())
			return
		}
		w.postToast("已复制到剪贴板")
	}()
}

// saveAsync 保存按钮/Ctrl+S：编码与写盘都放后台。
func (w *Window) saveAsync(img *image.RGBA) {
	pendingOutputs.Add(1)
	go func() {
		defer pendingOutputs.Done()
		p := defaultSavePath()
		data, err := EncodePNG(img)
		if err == nil {
			err = os.WriteFile(p, data, 0o644)
		}
		if err != nil {
			w.postToast("保存失败: " + err.Error())
			return
		}
		w.postToast("已保存: " + p)
	}()
}

// postToast 把后台线程的提示送回窗口线程；窗口已经销毁时 PostMessage 失败即可，不补显示。
func (w *Window) postToast(msg string) {
	if w.hwnd == 0 {
		return
	}
	w.toastMu.Lock()
	w.toastNext = msg
	w.toastMu.Unlock()
	pPostMessageW.Call(w.hwnd, wmAppToast, 0, 0)
}

func (w *Window) showToast(s string) {
	w.toast = s
	w.toastUntil = time.Now().Add(1200 * time.Millisecond)
	w.setMessage(s)
	w.invalidate()
}

// message 把提示同步给 app 的 HUD。
func (w *Window) setMessage(s string) {
	if w.app != nil {
		w.app.SetMessage(s)
	}
}

func defaultSavePath() string {
	return saveFilePath()
}

func keyDown(vk uintptr) bool {
	r, _, _ := pGetKeyState.Call(vk)
	return int16(r) < 0
}

// ---------- 窗口过程 ----------

func wndProc(hwnd, message, wParam, lParam uintptr) uintptr {
	if p, ok := pinWindows[hwnd]; ok {
		return p.proc(message, wParam, lParam)
	}
	w := activeWindow
	if w == nil || w.hwnd != hwnd {
		r, _, _ := pDefWindowProcW.Call(hwnd, message, wParam, lParam)
		return r
	}
	// WinTab 包：只取压力/笔尖状态，坐标仍走 Ink 或鼠标
	if w.wtCtx != 0 && message == uintptr(w.wtMsg) {
		w.handleWintab(wParam)
		return 0
	}
	if traceOn {
		switch message {
		case wmPointerDown, wmPointerUpdate, wmPointerUp, wmTimer,
			wmSetCursor, 0x0084 /*WM_NCHITTEST*/, 0x0281, /*WM_IME_SETCONTEXT*/
			0x0282 /*WM_IME_NOTIFY*/, 0x0008 /*WM_KILLFOCUS*/, 0x0007 /*WM_SETFOCUS*/ :
		default:
			tracef("wmsg 0x%04X", message)
		}
	}
	switch message {
	case wmAppPaint:
		if traceOn {
			tracef("APP_PAINT")
		}
		w.app.InvalidateAll()
		w.refresh()
		return 0

	case wmAppToast:
		w.toastMu.Lock()
		msg := w.toastNext
		w.toastNext = ""
		w.toastMu.Unlock()
		if msg != "" {
			w.showToast(msg)
		}
		return 0

	case wmPaint:
		var ps paintStruct
		hdc, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		w.paint(hdc)
		pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0

	case wmEraseBkgnd:
		return 1

	case wmSetCursor:
		if w.app != nil && (w.app.Mode == app.ModeSelect || w.app.Tool == core.ToolBase) {
			pSetCursor.Call(w.cursorCross())
		} else {
			pSetCursor.Call(w.cursorArrow())
		}
		return 1

	case wmTimer:
		if wParam == 1 {
			w.paintPending = false
			// 官方 Wacom 在部分机器上不投 WT_PACKET，只把最新数据缓存到
			// Wintab 队列里；纯 Wintab 模式没有鼠标/Pointer 事件可触发
			// pollWintab，所以用刷新定时器做低频轮询兜底。
			if inputMode.Name == "wintab" && w.wtCtx != 0 &&
				(w.wtMsgAt.IsZero() || time.Since(w.wtMsgAt) > 150*time.Millisecond) {
				w.pollWintab()
			}
			w.refresh()
			return 0
		}
		if lParam == 0 {
			w.close()
		}
		return 0

	case wmPointerDown, wmPointerUpdate, wmPointerUp:
		// 纯 WinTab 测试/使用模式：不允许 Pointer 路径抢走接触，
		// 否则 Wacom 开着 Windows Ink 时鼠标兜底永远拿不到这一笔。
		if !inputMode.Ink {
			return 0
		}
		if !w.handlePointer(message, wParam) {
			break
		}
		return 0

	case wmLButtonDown, wmMouseMove, wmLButtonUp, wmRButtonDown:
		w.handleMouse(message, lParam)
		return 0

	case wmSetFocus:
		// 每次重新获得焦点都把 WinTab overlap 优先级抢回来（PhotoCraft 同做法）
		if w.wtCtx != 0 {
			pWTOverlap.Call(w.wtCtx, 1)
		}
		return 0

	case wmKeyDown:
		if w.handleKey(uint32(wParam), lParam) {
			return 0
		}

	case wmClose:
		w.close()
		return 0

	case wmDestroy:
		if len(pinWindows) == 0 {
			pPostQuitMessage.Call(0)
		}
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, message, wParam, lParam)
	return r
}

// notePenSample 把前 40 个笔事件攒在内存里，攒满一次异步落盘，避免在消息循环里做同步文件 IO。
// 路径：%TEMP%\sketchshot-pen.log
func (w *Window) notePenSample(pen pointerPenInfo, mask uint32, pressure float64) {
	if w.penLogCount >= 40 {
		return
	}
	if w.penLogCount == 0 {
		w.penBuf = append(w.penBuf, "pointerType mask pressure flags")
	}
	w.penLogCount++
	w.penBuf = append(w.penBuf, fmt.Sprintf("%d 0x%X %d (%.3f) 0x%X",
		pen.PointerInfo.PointerType, mask, pen.Pressure, pressure, pen.PenFlags))
	if w.penLogCount >= 40 {
		body := strings.Join(w.penBuf, "\n") + "\n"
		p := filepath.Join(os.TempDir(), "sketchshot-pen.log")
		go os.WriteFile(p, []byte(body), 0o644)
	}
}

// handleWintab 收一个 WinTab 包。
func (w *Window) handleWintab(serial uintptr) {
	done := traceEnter("handleWintab")
	defer done()
	w.wtMsgAt = time.Now()
	if w.penCur != nil {
		w.penCur.wtMsgCalls++
	}
	raw := wtReadPacket(w.wtCtx, serial)
	if !raw.Valid {
		// 读不到包只说明"这一帧没有新包"，不代表笔离开了。
		// 旧实现把状态整个清掉，结果每个空包都会让下一次取压掉进兜底值。
		if w.penCur != nil {
			w.penCur.wtEmpty++
		}
		return
	}
	w.applyWintab(raw)
}

// applyWintab 把一包原始数据写进压力状态。所有来源（消息、主动轮询）都走这里。
func (w *Window) applyWintab(raw wtRawPacket) {
	w.wtLastRaw = raw
	w.wtLastValid = true
	p := wtNormalize(raw.Pressure)
	// 两个后端的接触/proximity 位置不同（Wacom 私有大包是 w7/w0，
	// OTD 紧凑包是 pkButtons/pkStatus），统一在 wtDecodePacket 里解好。
	down := raw.Down
	near := raw.Near
	// 原始包采样：驱动到底发的是什么字段，只有看原始值才能定。
	if traceOn && (w.wtRawLogs < 500 || (down && w.wtRawLogs < 900)) {
		tracef("WTBUF #%d %v", w.wtRawLogs, raw.Words[:16])
		w.wtRawLogs++
	}
	// 笔/压力日志：整笔内收到的包、原始压力范围和首末包都记下来。
	// 这些计数比“WinTab=开”更能说明驱动到底有没有发包。
	if w.penCur != nil {
		w.penCur.noteWintab(raw, down, near)
	}
	// 每一包都更新接触状态：悬停包 down=0，必须把 wtDown 和 wtPressure 一起清掉。
	// 旧逻辑在 strokeOn 时丢掉 0 压包、保留上一包压力，结果笔已经离开板面，
	// 程序还认为在接触，后续事件就会把上一笔的压力当成当前压力。
	w.wtAt = time.Now()
	w.wtDown = down
	w.wtNear = near
	if down {
		w.wtPressure = p
	} else {
		w.wtPressure = 0
	}
	// 方形底色/选区需要看得见光标：Wacom 纯 Wintab 不会更新系统指针位置，
	// 这里每一包都把光标同步到笔尖坐标。
	if x, y, ok := w.wintabPoint(raw); ok {
		w.movePenCursor(x, y)
	}
	// 纯 Wintab 模式下，位置也从这一包的 X/Y 取，不再依赖 WM_MOUSE。
	w.handleWintabStroke(raw, p, down, near)
	// 前 20 个 WinTab 包记到 %TEMP%\sketchshot-wintab.log，用来确认驱动是否真的在发包
	if w.wtLogs < 20 {
		w.wtBuf = append(w.wtBuf, fmt.Sprintf("%.3f down=%v near=%v x=%d y=%d raw=%d/%d w0=%08X w5=%08X w6=%08X w7=%08X w9=%08X",
			p, down, near, raw.X, raw.Y, raw.Buttons, raw.Pressure,
			raw.Words[0], raw.Words[5], raw.Words[6], raw.Words[7], raw.Words[9]))
		w.wtLogs++
		if w.wtLogs == 20 {
			body := strings.Join(w.wtBuf, "\n") + "\n"
			go os.WriteFile(filepath.Join(os.TempDir(), "sketchshot-wintab.log"), []byte(body), 0o644)
		}
	}
}

// pollWintab 在 WinTab 断流时主动问驱动要一次最新包。
// 只在"已经超时"时调用：正常作画由 WT 消息驱动，不去抢队列里的包。
func (w *Window) pollWintab() bool {
	if w.wtCtx == 0 {
		return false
	}
	raw := wtReadPacket(w.wtCtx, 0)
	if !raw.Valid {
		return false
	}
	if w.penCur != nil {
		w.penCur.wtPolled++
	}
	w.applyWintab(raw)
	return true
}

// penPressure 是整条压感链路唯一的取压入口。它只接受"当前接触的当前采样"，
// 不保存也不复用上一帧/上一笔压力——压力不是状态，画板拿到的每个值都必须
// 来自这一次接触里的 WinTab 包或这一次 Pointer 事件的 Ink 压力。
//
//  1. 笔尖没有接触表面 → 不接受任何来源，返回中性值；
//  2. 接触中，本次接触开始后的 WinTab 按下包 → 只认 WinTab；
//  3. 接触中，WinTab 没有当前包 → 用当前 Pointer 事件的 Ink 压力；
//  4. 都没有 → 0.05；鼠标恒为 100%。
func (w *Window) penPressure(pen bool, ink float64, inkOK bool, contact bool) (float64, string) {
	if !pen {
		return 1, "鼠标"
	}
	if !contact {
		return 0.05, "未接触"
	}
	if w.wtCtx != 0 {
		if !w.wtFresh() {
			w.pollWintab()
		}
		// wtAt 早于本次接触开始的包属于上一笔（或悬停），不能拿它的压力。
		wtCurrent := w.penContactAt.IsZero() || !w.wtAt.Before(w.penContactAt)
		if w.wtFresh() && wtCurrent && w.wtDown && w.wtPressure > 0 {
			return w.wtPressure, "WT"
		}
	}
	// 接触中但 WinTab 这一帧没有有效按下包时，用当前 Pointer 事件的 Ink 压力。
	if inkOK && ink > 0 {
		return ink, "Ink"
	}
	return 0.05, "无当前压力"
}

// resetPenPressureForMouse 在鼠标/触摸真正按下时丢掉上一支笔的取压状态。
// 压力链路本身不保存上一笔压力；这里只清 WinTab 的接触缓存，防止鼠标按下
// 时 WinTab 还停在上一支笔的按下包。
// 不清 wtCtx：WinTab 上下文仍然复用，下一支笔真按下时再重新取包。
func (w *Window) resetPenPressureForMouse() {
	w.wtDown = false
	w.wtPressure = 0
	w.wtAt = time.Time{}
	w.wtNear = false
	w.wtLastValid = false
	w.penStrokeActive = false
	w.penContactAt = time.Time{}
}

// wintabPenContact 判断 WinTab 这一帧是否真的有一支笔压着。
// 用于 PointerType 报成鼠标、但实际是笔的 Wacom 兼容模式。
// 只认带压的按下包；笔悬停和鼠标都不会命中。
func (w *Window) wintabPenContact() bool {
	if w.wtCtx == 0 {
		return false
	}
	if !w.wtFresh() {
		w.pollWintab()
	}
	return w.wtFresh() && w.wtDown && w.wtPressure > 0
}

// wintabPenNear 判断笔是否已经进入板面 proximity。
// Wacom 在笔尖还没压下时就会持续发悬停包，状态位已经能认出是笔；
// 按下那一帧即使按下包/压力还没到，也不需要先按鼠标 100% 起笔。
func (w *Window) wintabPenNear() bool {
	if w.wtCtx == 0 || !w.wtFresh() {
		return false
	}
	return w.wtNear
}

// firstDabPressure 给每一笔的第一针定压：数位板固定 0.01，鼠标/触摸固定 100%。
// 首个 pointer/WT 包经常是 0 或滞后压力，直接用会把起笔压成满宽或随机宽度；
// 这里只改按下这一帧，后续移动/抬笔仍然用真实压力。
func firstDabPressure(pen bool, message uintptr, pressure float64) float64 {
	if !pen {
		return 1
	}
	if message == wmPointerDown {
		return penFirstDabPressure
	}
	return pressure
}

// pointerIsPen 用 POINTER_INFO.PointerType 判断输入是不是笔。
// 不能只看 GetPointerPenInfo 的返回值：部分驱动在鼠标指针上也会返回成功，
// 或笔的第一帧还没填好 pen 信息，会把鼠标当笔、把笔当鼠标，首针和笔径都跟着错。
func pointerIsPen(pointerType uint32, penInfoOK bool) bool {
	switch pointerType {
	case pointerTypePen:
		return true
	case pointerTypeTouch, pointerTypeMouse, pointerTypeTouchpad:
		return false
	}
	return penInfoOK
}

func (w *Window) handlePointer(message, wParam uintptr) bool {
	done := traceEnter("handlePointer")
	defer done()
	id := uint32(wParam & 0xFFFF)
	var pi pointerInfo
	r, _, _ := pGetPointerInfo.Call(uintptr(id), uintptr(unsafe.Pointer(&pi)))
	if r == 0 {
		return false
	}
	if w.mouseDown {
		// HandleMouse 已经拥有这次接触，Pointer 消息只是它的兼容副本。
		// 两个方向都必须互斥；否则先到的鼠标 down 会起一笔，后到的 Pointer down
		// 又在同一点起第二笔，第一帧就会叠两遍。
		return true
	}
	if message == wmPointerDown && w.pointerDown {
		// 同一次接触的重复 Pointer down 不能再走一次 PointerDown：
		// beginAnnotation 会重置 mask 并在同一点重新起笔，看起来就是首帧叠了一层。
		return true
	}
	var pen pointerPenInfo
	// GetPointerPenInfo 只有两个参数：(pointerId, *POINTER_PEN_INFO)。
	// penMask 是结构体里的出参，不是入参；多传一个参数会让系统把 4 字节的 mask 地址当结构体写，直接写穿栈。
	penOK, _, _ := pGetPointerPenInfo.Call(uintptr(id), uintptr(unsafe.Pointer(&pen)))
	hasPressure := penOK != 0 && pen.PenMask&penMaskPressure != 0 && pen.Pressure > 0

	x := float64(pi.PtPixelLocation.X - int32(w.vx))
	y := float64(pi.PtPixelLocation.Y - int32(w.vy))
	ink := 1.0
	if hasPressure {
		ink = float64(pen.Pressure) / 1024.0
		if ink > 1 {
			ink = 1
		}
	}
	isPen := pointerIsPen(pi.PointerType, penOK != 0)
	pointerContact := pi.PointerFlags&pointerFlagInContact != 0
	// 新接触按下先把 WinTab 队列排空：驱动常把悬停包和按下包排在一起，
	// 只看到新鲜悬停包就判定“不是笔”，首帧会先按鼠标 100% 起笔，下一帧再切回笔压。
	if message == wmPointerDown {
		w.pollWintab()
	}
	wtContact := w.wintabPenContact()
	wtNear := w.wintabPenNear()
	rescued := false
	if !isPen && (wtContact || wtNear) && (message == wmPointerDown || (pointerContact && w.penStrokeActive)) {
		// 少数 Wacom 驱动在 Ink 关闭时把笔报成 PT_MOUSE。笔悬停时 WinTab
		// proximity 已经为真，按下这一帧直接认笔，不等到压力包才切成笔。
		isPen = true
		rescued = true
	}
	if message == wmPointerDown {
		if isPen {
			w.penStrokeActive = true
			w.penContactAt = time.Now()
		} else {
			w.penStrokeActive = false
			if !w.strokeOn {
				// 鼠标/触摸按下是明确的输入源切换，丢掉上一支笔的旧压力。
				w.resetPenPressureForMouse()
			}
		}
	} else if w.penStrokeActive {
		// 一笔已经确认是笔，后续 update/up 即使 WinTab 这一帧没包、PointerType
		// 仍报鼠标，也必须继续按笔处理，否则抬笔会被压成满压。
		isPen = true
	}
	// 接触判定只认系统 PointerFlags：INCONTACT 是“笔尖确实压在表面上”。
	// 按下/抬起属于接触的起点和终点。不能拿 WinTab 的旧 down 包来补接触状态，
	// 否则抬笔后 250ms 内的悬停仍会被当成接触，把上一笔压力继续接受进来。
	contact := pointerContact || message == wmPointerDown || message == wmPointerUp
	if message == wmPointerUpdate && !contact {
		// 不接触的移动包根本不进入取压和笔画。这样悬停不会接受压力，
		// 也不会把上一笔的压力/坐标带进下一笔。
		return true
	}
	// 落笔这一帧就要把"正在笔画"标上：驱动常常晚一帧才给按下包，
	// 不提前标，首帧只能拿到兜底压力，起笔就有一个细头。
	if message == wmPointerDown {
		w.strokeOn = true
	}
	// 取压只有这一处：只取当前接触的当前包；没有当前包就用当前 Ink，不回退历史值。
	pressure, src := w.penPressure(isPen, ink, hasPressure, contact)
	pressure = firstDabPressure(isPen, message, pressure)
	w.app.PenSource = src
	// 所有指针事件都记，pointerType 能区分笔(3)/触摸(2)/鼠标(4)
	// 判断输入类型以 PointerType 为准，pen 信息只用于取压。
	w.notePenSample(pen, pen.PenMask, pressure)

	// 笔识别与压力输入记录：按下时开一笔，移动/抬笔只往内存里追加采样；
	// 抬笔后异步写入 exe 旁的 pen-input.log（只保留最近 20 笔）。
	wtAgeMs := int64(-1)
	if !w.wtAt.IsZero() {
		wtAgeMs = time.Since(w.wtAt).Milliseconds()
	}
	// 日志只记“取压链路真正会接受”的当前 WT 状态：wtFresh 且不早于本次接触。
	// 否则上一笔留下的 down/pressure 会被写成按下瞬间的状态，误导排查。
	wtCurrent := w.penContactAt.IsZero() || !w.wtAt.Before(w.penContactAt)
	wtDownNow := w.wtDown && w.wtFresh() && wtCurrent
	wtPressureNow := 0.0
	if wtDownNow {
		wtPressureNow = w.wtPressure
	}
	if message == wmPointerDown {
		hoverPen := rescued && wtNear
		kind, via := penRecognition(pi.PointerType, penOK != 0, isPen, rescued, hoverPen)
		w.beginPenStroke(penStrokeStart{
			path:         "Pointer",
			pointerID:    id,
			pointerType:  pi.PointerType,
			pointerFlags: pi.PointerFlags,
			penInfoOK:    penOK != 0,
			penMask:      pen.PenMask,
			penRaw:       pen.Pressure,
			penFlags:     pen.PenFlags,
			kind:         kind,
			via:          via,
			pen:          isPen,
			wtNear:       wtNear,
			wtDown:       wtDownNow,
			wtPressure:   wtPressureNow,
			wtAgeMs:      wtAgeMs,
			x:            x,
			y:            y,
		}, pressure, src)
	} else {
		w.notePenStroke(pressure, src, x, y)
	}
	w.notePointerPen(pen, penOK != 0, pi.PointerFlags)

	switch message {
	case wmPointerDown:
		pSetCapture.Call(w.hwnd)
		w.pointerDown = true
		w.dragging = true
		tracef("DOWN pen=%v pt=%d p=%.3f wt=%.3f wtdown=%v src=%s at=%.0f,%.0f", isPen, pi.PointerType, pressure, w.wtPressure, w.wtDown, w.app.PenSource, x, y)
		w.app.PointerDown(core.Pt{X: x, Y: y}, pressure, isPen)
		w.refresh()
	case wmPointerUpdate:
		w.app.PointerMove(core.Pt{X: x, Y: y}, pressure, isPen)
		w.refreshMove()
	case wmPointerUp:
		if w.pointerDown {
			tracef("UP pen=%v pt=%d p=%.3f wt=%.3f wtdown=%v src=%s at=%.0f,%.0f", isPen, pi.PointerType, pressure, w.wtPressure, w.wtDown, w.app.PenSource, x, y)
			w.app.PointerUp(core.Pt{X: x, Y: y}, pressure, isPen)
			w.pointerDown = false
			w.dragging = false
			w.strokeOn = false
			w.penStrokeActive = false
			w.endPenStroke("")
			pReleaseCapture.Call()
		}
		w.refresh()
	}
	return true
}

// handleMouse 是 WM_MOUSE* 兜底路径。Windows 对触摸/笔通常同时发 Pointer
// 消息和成对的鼠标消息；只要 Pointer 路径已经拥有这次接触，鼠标消息就只是
// 兼容副本，必须整段忽略，不能按时间窗口去重——时间窗口一旦漏掉一个包，
// 同一个物理采样就会被落两次墨，表现就是压力/覆盖率一路累积。
// mouseMessageAllowed 决定 WM_MOUSE* 是否可以进入绘制。Pointer 路径拥有接触时，
// 成对到达的鼠标消息全部是兼容副本；笔画已经开始时也不允许第二个鼠标按下
// 重新起笔，抬笔后则不再接受第二个鼠标抬笔。
func (w *Window) mouseMessageAllowed(message uintptr) bool {
	if w.pointerDown {
		return false
	}
	if message == wmLButtonDown && (w.mouseDown || w.strokeOn) {
		return false
	}
	if message == wmLButtonUp && !w.strokeOn {
		return false
	}
	return true
}

func (w *Window) handleMouse(message, lParam uintptr) {
	// 纯 Wintab 模式下坐标和压力都来自系统 Wintab 包，WM_MOUSE 只是驱动的
	// 兼容副本；不能让它再起一笔，否则同一物理笔迹会画两次。
	if inputMode.Name == "wintab" && (w.wtStrokeOn || w.wintabPenNear()) {
		if w.penCur != nil {
			w.penCur.mouseIgnored++
		}
		return
	}
	if !w.mouseMessageAllowed(message) {
		if w.penCur != nil {
			w.penCur.mouseIgnored++
		}
		return
	}
	// 鼠标坐标一律取屏幕光标位置：WM_LBUTTONDOWN 转发自工具条/面板窗口时，
	// lParam 是那个小窗口的客户区坐标，直接当覆盖层坐标会把点击算到屏幕左上角，
	// 表现就是"面板突然消失 + 又开了一次选区"。光标位置永远是对的。
	var cp point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&cp)))
	x := float64(cp.X - int32(w.vx))
	y := float64(cp.Y - int32(w.vy))
	penInput := false
	wtNear := false
	if message == wmLButtonDown {
		// 同 PointerDown：新接触先排空 WinTab 队列，避免把已排队的按下包漏在悬停包后面。
		w.pollWintab()
		// 鼠标兜底路径也要切断上一支笔的旧压力，避免切换设备后沿用旧笔压。
		// 但笔自己的 pointer down 还在进行时，成对的鼠标消息不能反过来清掉笔压。
		if !w.pointerDown && !w.strokeOn {
			wtNear = w.wintabPenNear()
			penInput = w.wintabPenContact() || wtNear
			if penInput {
				w.penContactAt = time.Now()
			} else {
				w.resetPenPressureForMouse()
			}
		}
		w.penStrokeActive = penInput
		w.strokeOn = true
	} else if message == wmMouseMove || message == wmLButtonUp {
		penInput = w.penStrokeActive
	}
	contact := message == wmLButtonDown || w.strokeOn
	pressure, src := w.penPressure(penInput, 1, false, contact)
	if message == wmLButtonDown {
		pressure = firstDabPressure(penInput, wmPointerDown, pressure)
	}
	w.app.PenSource = src
	// 笔识别与压力输入记录：鼠标兜底路径同样按“一笔”记录，抬笔后统一落盘。
	wtAgeMs := int64(-1)
	if !w.wtAt.IsZero() {
		wtAgeMs = time.Since(w.wtAt).Milliseconds()
	}
	wtCurrent := w.penContactAt.IsZero() || !w.wtAt.Before(w.penContactAt)
	wtDownNow := w.wtDown && w.wtFresh() && wtCurrent
	wtPressureNow := 0.0
	if wtDownNow {
		wtPressureNow = w.wtPressure
	}
	switch message {
	case wmLButtonDown:
		kind, via := mousePenRecognition(penInput, wtNear)
		w.beginPenStroke(penStrokeStart{
			path:       "WM_MOUSE",
			kind:       kind,
			via:        via,
			pen:        penInput,
			wtNear:     wtNear,
			wtDown:     wtDownNow,
			wtPressure: wtPressureNow,
			wtAgeMs:    wtAgeMs,
			x:          x,
			y:          y,
		}, pressure, src)
	case wmMouseMove, wmLButtonUp:
		w.notePenStroke(pressure, src, x, y)
	}
	switch message {
	case wmLButtonDown:
		pSetCapture.Call(w.hwnd)
		w.dragging = true
		w.mouseDown = true
		w.app.PointerDown(core.Pt{X: x, Y: y}, pressure, penInput)
		w.refresh()
	case wmMouseMove:
		w.app.PointerMove(core.Pt{X: x, Y: y}, pressure, penInput)
		w.refreshMove()
	case wmLButtonUp:
		w.app.PointerUp(core.Pt{X: x, Y: y}, pressure, penInput)
		w.dragging = false
		w.strokeOn = false
		w.penStrokeActive = false
		w.mouseDown = false
		w.endPenStroke("")
		pReleaseCapture.Call()
		w.refresh()
	case wmRButtonDown:
		w.app.PointerDown(core.Pt{X: x, Y: y}, pressure, false)
		w.app.PointerUp(core.Pt{X: x, Y: y}, pressure, false)
		w.refresh()
	}
}

func (w *Window) handleKey(vk uint32, lParam uintptr) bool {
	ctrl := keyDown(vkControl)
	shift := keyDown(vkShift)

	if vk == vkEscape {
		if ctrl == false && shift == false {
			w.close()
			return true
		}
	}
	if vk == vkReturn {
		if w.app.Mode == app.ModeEdit {
			w.finish(w.app.Export(), true)
			return true
		}
	}
	if ctrl {
		switch vk {
		case vkZ:
			if shift {
				w.app.RedoLast()
			} else {
				w.app.Undo()
			}
			w.invalidate()
			return true
		case 0x59: // Ctrl+Y 重做
			w.app.RedoLast()
			w.invalidate()
			return true
		case 0x43: // Ctrl+C
			w.app.OnCopy(w.app.Export())
			return true
		case 0x53: // Ctrl+S
			w.app.OnSave(w.app.Export())
			return true
		}
	}
	if vk == vkLeftBracket {
		w.app.KeyWidth(-1)
		w.invalidate()
		return true
	}
	if vk == vkRightBracket {
		w.app.KeyWidth(1)
		w.invalidate()
		return true
	}
	if vk >= 0x41 && vk <= 0x5A {
		if w.app.KeyTool(byte(vk)) {
			w.invalidate()
			return true
		}
	}
	return false
}

func (w *Window) cursorCross() uintptr {
	c, _, _ := pLoadCursorW.Call(0, idcCross)
	return c
}

func (w *Window) cursorArrow() uintptr {
	c, _, _ := pLoadCursorW.Call(0, idcArrow)
	return c
}

// forcePenCursor 在方形底色/选区拖动时把系统光标重新拉出来：
// Wacom 笔接触板面时 Windows 会把指针隐藏，只 SetCursor 不一定会显示。
func (w *Window) forcePenCursor() {
	if !w.penCursorShown {
		pShowCursor.Call(1)
		w.penCursorShown = true
	}
	pSetCursor.Call(w.cursorCross())
}

// movePenCursor 把系统光标移到 Wintab 包对应的屏幕位置。纯 Wintab 模式下
// Wacom 驱动不会像鼠标那样更新 Windows 指针位置，只换光标形状会看到光标
// 固定在原处；所有工具都必须同时 SetCursorPos，方形底色/选区再额外保证
// 光标可见并切成十字。
func (w *Window) movePenCursor(x, y float64) {
	if w.app == nil {
		return
	}
	if w.app.Mode == app.ModeSelect || w.app.Tool == core.ToolBase {
		w.forcePenCursor()
	} else {
		pSetCursor.Call(w.cursorArrow())
	}
	pSetCursorPos.Call(int32ToUintptr(w.vx+int(x)), int32ToUintptr(w.vy+int(y)))
}
