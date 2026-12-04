package winui

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"sketchshot/internal/app"
	"sketchshot/internal/core"
)

const (
	className    = "SketchShotOverlayWindow"
	wmAppPaint   = 0x8001 // WM_APP + 1：Run 启动时自绘一次，兜底系统不发 WM_PAINT 的情况
	wmSetFocus   = 0x0007
	wmSetCursor  = 0x0020
	wmActivate   = 0x0006
	wmClose      = 0x0010
	gwlpUserData = -21
)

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

	// tbWin 是工具条的独立顶层窗口，投影由系统画（CS_DROPSHADOW）。
	tbWin *toolbarWindow
	// ppWin 是参数面板的独立窗口，底图用系统菜单色，同样由系统画投影。
	ppWin *popupWindow

	text *GdiText

	lastPointerAt time.Time
	lastPaint     time.Time
	pointerDown   bool
	dragging      bool
	paintPending  bool
	penBuf        []string
	penLogCount   int
	wtBuf         []string
	wtLogs        int
	wtRawLogs     int
	wtHiLogs      int
	wtCtx         uintptr
	wtMsg         uint32
	wtPressure    float64
	wtAt          time.Time
	wtDown        bool
	toast         string
	toastUntil    time.Time
	timerID       uintptr
	closed        bool
	hInst         uintptr
}

var (
	activeWindow *Window
	mainClosed   bool
)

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
	if old, _, _ := pFindWindowW.Call(0, uintptr(unsafe.Pointer(utf16Ptr(className)))); old != 0 {
		tracef("closing stale overlay %v", old)
		pPostMessageW.Call(old, wmClose, 0, 0)
		for i := 0; i < 15; i++ {
			time.Sleep(20 * time.Millisecond)
			old, _, _ = pFindWindowW.Call(0, uintptr(unsafe.Pointer(utf16Ptr(className))))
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
	w.app.OnCopy = func(img *image.RGBA) {
		if err := CopyImageToClipboard(img); err != nil {
			w.showToast("复制失败: " + err.Error())
		} else {
			w.showToast("已复制到剪贴板")
		}
	}
	w.app.OnSave = func(img *image.RGBA) {
		p := defaultSavePath()
		if err := app.SavePNG(p, img); err != nil {
			w.showToast("保存失败: " + err.Error())
		} else {
			w.showToast("已保存: " + p)
		}
	}
	w.app.OnPin = func(img *image.RGBA) {
		// 贴图：把选区钉在光标处，主覆盖层随即关闭，但进程继续为贴图服务
		CreatePin(img, int(w.app.Cursor.X)+w.vx, int(w.app.Cursor.Y)+w.vy)
		w.close()
	}

	// 注册窗口类
	hInst, _, _ := pGetModuleHandleW.Call(0)
	w.hInst = hInst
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
		return nil, fmt.Errorf("RegisterClassExW 失败: %v", err)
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

	// 指针消息：让鼠标也走 WM_POINTER，统一从 GetPointerPenInfo 拿压感。
	if err := pEnableMouseInPointer.Find(); err == nil {
		pEnableMouseInPointer.Call(1)
	}
	tracef("stage mouse-in-pointer ok")

	w.makeBack()
	tracef("stage makeBack ok")
	if w.back != nil {
		tracef("stage prepare start")
		w.app.Prepare(w.back)
		tracef("stage prepare done")
	}
	tracef("stage wtOpen start")
	// Windows Ink 之外再开一条 WinTab：驱动没开 Ink 时靠它拿真实笔压
	if os.Getenv("SKETCHSHOT_NO_WINTAB") == "" {
		if ctx, base := wtOpen(hwnd); ctx != 0 {
			w.wtCtx, w.wtMsg = ctx, base
			if w.app != nil {
				w.app.PenSource = "WT·待包"
			}
		}
	}
	tracef("stage wtOpen done ctx=%v", w.wtCtx != 0)

	// 用真实鼠标位置初始化光标，放大镜才不会停在左上角
	var cur point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&cur)))
	tracef("stage cursor done")
	w.app.Cursor = core.Pt{X: float64(cur.X - int32(vx)), Y: float64(cur.Y - int32(vy))}

	tracef("stage show start")
	pShowWindow.Call(hwnd, swShow)
	tracef("stage show done")
	pSetForegroundWindow.Call(hwnd)
	tracef("stage fg done")
	// 不再在创建阶段同步 UpdateWindow：窗口是全屏 topmost，DWM 会在这里等待窗口处理
	// 合成消息，而消息循环还没开始跑，实测会死锁（窗口出来但完全无响应）。
	// 第一次 WM_PAINT 交给 Run 的消息循环自然触发。
	tracef("READY pen=%s wintab=%v", w.app.PenSource, w.wtCtx != 0)
	// 把光标限制在虚拟桌面内，避免拖到屏幕外
	return w, nil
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
	box, panel, popup := w.app.ToolbarBox()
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
		w.tbWin.set(box, panel, w.app.ProgramImage(), w.app.ProgVersion, w.dpi)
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

func (w *Window) finish(img *image.RGBA, exit bool) {
	copied := CopyImageToClipboard(img) == nil
	p := defaultSavePath()
	err := app.SavePNG(p, img)
	switch {
	case copied && err == nil:
		w.showToast("已复制到剪贴板，并保存到 " + p)
	case copied:
		w.showToast("已复制到剪贴板（保存失败: " + err.Error() + "）")
	case err == nil:
		w.showToast("已保存到 " + p)
	default:
		w.showToast("复制与保存均失败: " + err.Error())
	}
	if exit {
		// 留 1.1 秒让用户看到提示，再退出
		w.timerID, _, _ = pSetTimer.Call(w.hwnd, 0, 1100, 0)
	}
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
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	dir := filepath.Join(home, "Pictures", "速写截图")
	os.MkdirAll(dir, 0o755)
	return filepath.Join(dir, "SketchShot_"+time.Now().Format("20060102_150405")+".png")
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

	case wmPaint:
		var ps paintStruct
		hdc, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		w.paint(hdc)
		pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0

	case wmEraseBkgnd:
		return 1

	case wmSetCursor:
		if w.app != nil && w.app.Mode == app.ModeSelect {
			pSetCursor.Call(w.cursorCross())
		} else {
			pSetCursor.Call(w.cursorArrow())
		}
		return 1

	case wmTimer:
		if wParam == 1 {
			w.paintPending = false
			w.refresh()
			return 0
		}
		if lParam == 0 {
			w.close()
		}
		return 0

	case wmPointerDown, wmPointerUpdate, wmPointerUp:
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

// handleWintab 收一个 WinTab 包。压力为 0 且笔尖抬起视为笔已离开，清掉陈旧值。
func (w *Window) handleWintab(serial uintptr) {
	done := traceEnter("handleWintab")
	defer done()
	raw := wtReadPacket(w.wtCtx, serial)
	if !raw.Valid {
		w.wtPressure = 0
		w.wtAt = time.Time{}
		w.wtDown = false
		return
	}
	p := wtNormalize(raw.Pressure)
	// Wacom 实测：w7 是笔尖接触位（悬停 0、按下 1），w1 的 buttons 恒 0。
	down := raw.Words[7]&1 != 0 || raw.Buttons&1 != 0
	// 原始包采样：驱动到底发的是什么字段，只有看原始值才能定。
	// 前 14 包把整个包的前 10 个 32 位字全部打出来，哪个字随压力变一眼可见。
	if traceOn && (w.wtRawLogs < 500 || (raw.Words[7]&1 != 0 && w.wtRawLogs < 900)) {
		tracef("WTBUF #%d %v", w.wtRawLogs, raw.Words[:16])
		w.wtRawLogs++
	}
	if p <= 0 && !down {
		w.wtPressure = 0
		w.wtAt = time.Time{}
		w.wtDown = false
		return
	}
	w.wtPressure = p
	w.wtAt = time.Now()
	w.wtDown = down
	if w.app != nil {
		w.app.PenSource = "WT"
	}
	// 前 20 个 WinTab 包记到 %TEMP%\sketchshot-wintab.log，用来确认驱动是否真的在发包
	if w.wtLogs < 20 {
		w.wtBuf = append(w.wtBuf, fmt.Sprintf("%.3f down=%v raw=%d/%d", p, down, raw.Buttons, raw.Pressure))
		w.wtLogs++
		if w.wtLogs == 20 {
			body := strings.Join(w.wtBuf, "\n") + "\n"
			go os.WriteFile(filepath.Join(os.TempDir(), "sketchshot-wintab.log"), []byte(body), 0o644)
		}
	}
}

// wtPressureFor 决定这次事件用哪个压力：WinTab 新鲜就用它，否则退回事件自带值。
// 鼠标事件只有在笔尖正按着时才借用 WinTab，避免笔悬停时把鼠标压成极细；
// 笔事件允许多用一点余量，这样起笔第一下也能拿到真实压力。
func (w *Window) wtPressureFor(fallback float64, pen bool) float64 {
	if w.wtCtx == 0 {
		return fallback
	}
	if !w.wtFresh() {
		// WinTab 模式下没有新包：笔事件必须保持细，绝不能退回 Ink 的 1.0，
		// 否则每一笔的起手、收笔都会被画成一个满压粗胶囊（实测就是这个问题）。
		if pen {
			return 0.05
		}
		return fallback
	}
	if !pen {
		if !w.wtDown {
			return fallback
		}
	} else if !w.wtDown {
		// 笔已经按下去，但 WinTab 的按下包还没到（Ink 的 DOWN 总早一两帧）。
		// 这时若退回 Ink 的 1.0，每一笔的起手都会是一个粗胶囊；先给细起笔，
		// 等下一帧 WT 包带来真实压力再自然变粗。
		if w.wtPressure <= 0.02 {
			return 0.05
		}
	}
	p := w.wtPressure
	if p < 0.02 {
		p = 0.02
	}
	return p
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
	var pen pointerPenInfo
	// GetPointerPenInfo 只有两个参数：(pointerId, *POINTER_PEN_INFO)。
	// penMask 是结构体里的出参，不是入参；多传一个参数会让系统把 4 字节的 mask 地址当结构体写，直接写穿栈。
	penOK, _, _ := pGetPointerPenInfo.Call(uintptr(id), uintptr(unsafe.Pointer(&pen)))
	hasPressure := penOK != 0 && pen.PenMask&penMaskPressure != 0 && pen.Pressure > 0

	x := float64(pi.PtPixelLocation.X - int32(w.vx))
	y := float64(pi.PtPixelLocation.Y - int32(w.vy))
	pressure := 1.0
	if hasPressure {
		pressure = float64(pen.Pressure) / 1024.0
		if pressure > 1 {
			pressure = 1
		}
	}
	isPen := penOK != 0
	// WinTab 若能给压力就用它；Windows Ink 开着但设备只报恒定值时也靠它纠偏
	pressure = w.wtPressureFor(pressure, isPen)
	switch {
	case w.wtFresh() && (isPen || w.wtDown):
		w.app.PenSource = "WT"
	case isPen && hasPressure:
		w.app.PenSource = "Ink"
	case w.wtCtx != 0:
		w.app.PenSource = "WT·无包"
	default:
		w.app.PenSource = "无压"
	}
	w.lastPointerAt = time.Now()
	// 所有指针事件都记，pointerType 能区分笔(1)/触摸(2)/鼠标(3)
	w.notePenSample(pen, pen.PenMask, pressure)

	switch message {
	case wmPointerDown:
		pSetCapture.Call(w.hwnd)
		w.pointerDown = true
		w.dragging = true
		tracef("DOWN pen=%v p=%.3f wt=%.3f wtdown=%v src=%s at=%.0f,%.0f", isPen, pressure, w.wtPressure, w.wtDown, w.app.PenSource, x, y)
		w.app.PointerDown(core.Pt{X: x, Y: y}, pressure, isPen)
		w.refresh()
	case wmPointerUpdate:
		w.app.PointerMove(core.Pt{X: x, Y: y}, pressure, isPen)
		w.refreshMove()
	case wmPointerUp:
		if w.pointerDown {
			tracef("UP pen=%v p=%.3f wt=%.3f wtdown=%v src=%s at=%.0f,%.0f", isPen, pressure, w.wtPressure, w.wtDown, w.app.PenSource, x, y)
			w.app.PointerUp(core.Pt{X: x, Y: y}, pressure, isPen)
			w.pointerDown = false
			w.dragging = false
			pReleaseCapture.Call()
		}
		w.refresh()
	}
	return true
}

func (w *Window) handleMouse(message, lParam uintptr) {
	// 笔事件与鼠标事件会成对到达，避免重复处理
	if time.Since(w.lastPointerAt) < 80*time.Millisecond {
		return
	}
	// 鼠标坐标一律取屏幕光标位置：WM_LBUTTONDOWN 转发自工具条/面板窗口时，
	// lParam 是那个小窗口的客户区坐标，直接当覆盖层坐标会把点击算到屏幕左上角，
	// 表现就是"面板突然消失 + 又开了一次选区"。光标位置永远是对的。
	var cp point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&cp)))
	x := float64(cp.X - int32(w.vx))
	y := float64(cp.Y - int32(w.vy))
	pressure := w.wtPressureFor(1.0, false)
	switch {
	case w.wtFresh() && w.wtDown:
		w.app.PenSource = "WT"
	case w.wtCtx != 0:
		w.app.PenSource = "WT·无包"
	default:
		w.app.PenSource = "鼠标"
	}
	switch message {
	case wmLButtonDown:
		pSetCapture.Call(w.hwnd)
		w.dragging = true
		w.app.PointerDown(core.Pt{X: x, Y: y}, pressure, false)
		w.refresh()
	case wmMouseMove:
		w.app.PointerMove(core.Pt{X: x, Y: y}, pressure, false)
		w.refreshMove()
	case wmLButtonUp:
		w.app.PointerUp(core.Pt{X: x, Y: y}, pressure, false)
		w.dragging = false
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
			w.app.Export()
			if err := CopyImageToClipboard(w.app.Export()); err != nil {
				w.showToast("复制失败: " + err.Error())
			} else {
				w.showToast("已复制到剪贴板")
			}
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
