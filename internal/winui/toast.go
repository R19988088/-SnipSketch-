package winui

// 提交结果提示：回车把覆盖层收起后，复制/存盘在后台完成，
// 结果用一个自绘的小胶囊贴在光标附近显示 1.4 秒。
// 不用系统托盘气泡是因为它受「通知」设置影响，很多机器上根本不显示。

import (
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

const (
	toastClassName = "SketchShotResultToast"
	toastTimerID   = 1
	toastLifeMS    = 1400

	dtCenter      = 0x00000001
	dtVCenter     = 0x00000004
	dtSingleLine  = 0x00000020
	dtCalcRect    = 0x00000400
	dtEndEllipsis = 0x00008000

	swpNoActivate = 0x0010
	swpShowWindow = 0x0040
)

// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = -4
const dpiAwarePerMonitorV2 = ^uintptr(3)

// toastState 是每个提示窗口自己的绘制数据，按窗口句柄取。
type toastState struct {
	text string
	font uintptr
	ok   bool
	brsh uintptr
}

var (
	toastClassOnce sync.Once
	toastClassErr  error
	toastStates    sync.Map // hwnd -> *toastState
	toastHInstance uintptr
)

// showResultToast 在光标附近弹一条结果提示，不抢焦点、不拦鼠标。
func showResultToast(text string, ok bool) {
	tracef("toast request %q ok=%v", text, ok)
	go runResultToast(text, ok)
}

func runResultToast(text string, ok bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	// 这个线程改用物理像素，窗口就不会被系统按缩放比例虚拟化（4K 上不糊）。
	pSetThreadDpiAwarenessContext.Call(dpiAwarePerMonitorV2)

	if err := ensureToastClass(); err != nil {
		tracef("toast class failed: %v", err)
		return
	}

	// 先按临时尺寸建窗，拿到窗口 DC 和真实 DPI 再量字、定尺寸。
	hwnd, _, err := pCreateWindowExW.Call(
		uintptr(wsExTopmost|wsExToolWindow|wsExNoActivate|wsExTransparent),
		uintptr(unsafe.Pointer(utf16Ptr(toastClassName))), 0,
		wsPopup, 0, 0, 200, 40, 0, 0, toastHInstance, 0)
	tracef("toast create hwnd=%v err=%v", hwnd, err)
	if hwnd == 0 {
		return
	}

	scale := 1.0
	if dpi, _, _ := pGetDpiForWindow.Call(hwnd); dpi > 0 {
		scale = float64(dpi) / 96
	}
	fontH := int(13 * scale)
	font, _, _ := pCreateFontW.Call(uintptr(-fontH), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0,
		uintptr(unsafe.Pointer(utf16Ptr("Microsoft YaHei UI"))))
	if font == 0 {
		font, _, _ = pGetStockObject.Call(17) // DEFAULT_GUI_FONT
	}

	padX := int(16 * scale)
	padY := int(9 * scale)
	maxW := int(620 * scale)
	tw, th := measureToast(hwnd, text, font, maxW)
	tw += padX * 2
	th += padY * 2

	var pt point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	x := int(pt.X) + int(14*scale)
	y := int(pt.Y) + int(20*scale)
	vx := getSysMetric(76) // SM_XVIRTUALSCREEN
	vy := getSysMetric(77) // SM_YVIRTUALSCREEN
	vw := getSysMetric(78) // SM_CXVIRTUALSCREEN
	vh := getSysMetric(79) // SM_CYVIRTUALSCREEN
	if vw > 0 && x+tw > vx+vw {
		x = vx + vw - tw - int(8*scale)
	}
	if vh > 0 && y+th > vy+vh {
		y = vy + vh - th - int(8*scale)
	}
	if x < vx {
		x = vx
	}
	if y < vy {
		y = vy
	}

	brsh, _, _ := pCreateSolidBrush.Call(0x002A2A2E) // COLORREF: 深灰
	if brsh == 0 {
		brsh, _, _ = pGetStockObject.Call(4) // DKGRAY_BRUSH
	}
	toastStates.Store(hwnd, &toastState{text: text, font: font, ok: ok, brsh: brsh})

	// 胶囊圆角
	if rgn, _, _ := pCreateRoundRectRgn.Call(0, 0, uintptr(tw+1), uintptr(th+1), uintptr(th), uintptr(th)); rgn != 0 {
		pSetWindowRgn.Call(hwnd, rgn, 1)
	}

	pSetWindowPos.Call(hwnd, hwndTopmost, int32ToUintptr(x), int32ToUintptr(y),
		int32ToUintptr(tw), int32ToUintptr(th), swpNoActivate|swpShowWindow)
	pSetTimer.Call(hwnd, toastTimerID, toastLifeMS, 0)

	var m msg
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func ensureToastClass() error {
	toastClassOnce.Do(func() {
		hinst, _, _ := pGetModuleHandleW.Call(0)
		toastHInstance = hinst
		cursor, _, _ := pLoadCursorW.Call(0, idcArrow)
		wc := wndClassEx{
			CbSize:        wndClassExSize,
			LpfnWndProc:   syscall.NewCallback(toastProc),
			HInstance:     hinst,
			HCursor:       cursor,
			LpszClassName: utf16Ptr(toastClassName),
		}
		if r, _, err := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
			if e, ok := err.(syscall.Errno); !ok || e != errClassAlreadyExists {
				toastClassErr = err
			}
		}
	})
	return toastClassErr
}

func toastProc(hwnd, message, wParam, lParam uintptr) uintptr {
	switch message {
	case wmPaint:
		var ps paintStruct
		hdc, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		st, _ := toastStates.Load(hwnd)
		if s, ok := st.(*toastState); ok && s != nil {
			pFillRect.Call(hdc, uintptr(unsafe.Pointer(&ps.RcPaint)), s.brsh)
			pSetBkMode.Call(hdc, 1) // TRANSPARENT
			if s.ok {
				pSetTextColor.Call(hdc, 0x00F2F2F2)
			} else {
				pSetTextColor.Call(hdc, 0x008080FF) // COLORREF: 浅红
			}
			old, _, _ := pSelectObject.Call(hdc, s.font)
			pDrawTextW.Call(hdc, uintptr(unsafe.Pointer(utf16Ptr(s.text))), ^uintptr(0),
				uintptr(unsafe.Pointer(&ps.RcPaint)),
				dtCenter|dtVCenter|dtSingleLine|dtEndEllipsis)
			pSelectObject.Call(hdc, old)
		}
		pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0

	case wmTimer:
		pKillTimer.Call(hwnd, toastTimerID)
		pDestroyWindow.Call(hwnd)
		return 0

	case wmDestroy:
		if st, ok := toastStates.Load(hwnd); ok {
			if s, ok := st.(*toastState); ok && s != nil {
				pDeleteObject.Call(s.font)
				pDeleteObject.Call(s.brsh)
			}
			toastStates.Delete(hwnd)
		}
		pPostQuitMessage.Call(0)
		return 0

	case 0x0021: // WM_MOUSEACTIVATE
		return 3 // MA_NOACTIVATE
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, message, wParam, lParam)
	return r
}

// measureToast 用窗口自己的 DC 量文本，保证和绘制时的 DPI 一致；
// 超出 maxW 就按 maxW 画，绘制时用省略号截断。
func measureToast(hwnd uintptr, text string, font uintptr, maxW int) (int, int) {
	hdc, _, _ := pGetDC.Call(hwnd)
	if hdc == 0 {
		return maxW, 20
	}
	defer pReleaseDC.Call(hwnd, hdc)
	old, _, _ := pSelectObject.Call(hdc, font)
	rc := rect{Right: 10000}
	pDrawTextW.Call(hdc, uintptr(unsafe.Pointer(utf16Ptr(text))), ^uintptr(0),
		uintptr(unsafe.Pointer(&rc)), dtCalcRect|dtSingleLine)
	pSelectObject.Call(hdc, old)
	w := int(rc.Right)
	if w < 40 {
		w = 40
	}
	if w > maxW {
		w = maxW
	}
	return w, int(rc.Bottom)
}

func getSysMetric(index int) int {
	r, _, _ := pGetSystemMetrics.Call(uintptr(index))
	return int(int32(r))
}
