package winui

import (
	"fmt"
	"syscall"
	"unsafe"

	"sketchshot/internal/core"
)

// toolbarwin.go 把工具条做成独立的顶层窗口，投影交给系统（CS_DROPSHADOW + DWM）。
// 窗口本身只负责显示：WM_NCHITTEST 返回 HTTRANSPARENT，鼠标/笔消息继续落到主覆盖窗口，
// 命中测试、拖动逻辑都留在 app 里，不需要两套输入路径。

const toolbarClassName = "SketchShotToolbar"

// toolbarBackdrop 是圆角外侧的合成底色，取 picSSS 面板色，保证窗口内看不到黑边。
const toolbarBackdrop = 0xFFF7F7F8

type toolbarWindow struct {
	hwnd, hInst uintptr
	owner       uintptr // 主覆盖窗口，用来把工具条固定插在它正上方
	w, h        int
	memDC       uintptr
	bmp         uintptr
	bits        unsafe.Pointer
	version     int
	visible     bool
	lastBox     core.Rect
	lastPanel   core.Rect
	lastPopup   core.Rect
	msgLog      int
}

var (
	toolbars    = map[uintptr]*toolbarWindow{}
	tbClassOnce bool
)

func newToolbarWindow(owner uintptr) (*toolbarWindow, error) {
	hInst, _, _ := pGetModuleHandleW.Call(0)
	if !tbClassOnce {
		wc := wndClassEx{
			CbSize:        wndClassExSize,
			Style:         csDropshadow,
			LpfnWndProc:   syscall.NewCallback(toolbarProc),
			HInstance:     hInst,
			LpszClassName: utf16Ptr(toolbarClassName),
		}
		if r, _, err := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
			return nil, fmt.Errorf("RegisterClassExW(toolbar) 失败: %v", err)
		}
		tbClassOnce = true
	}
	hwnd, _, err := pCreateWindowExW.Call(
		wsExTopmost|wsExToolWindow|wsExNoActivate|wsExLayered,
		uintptr(unsafe.Pointer(utf16Ptr(toolbarClassName))),
		uintptr(unsafe.Pointer(utf16Ptr(""))),
		wsPopup,
		0, 0, 1, 1, 0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return nil, fmt.Errorf("CreateWindowExW(toolbar) 失败: %v", err)
	}
	t := &toolbarWindow{hwnd: hwnd, hInst: hInst, owner: owner}
	toolbars[hwnd] = t
	return t, nil
}

// applyOpacity 让工具条跟随整窗透明度，和 picSSS 画布窗口同一 alpha。
func (t *toolbarWindow) applyOpacity(v float64) {
	if v <= 0 {
		v = 1
	}
	if v > 1 {
		v = 1
	}
	if t.hwnd == 0 {
		return
	}
	alpha := uint32(v*255 + 0.5)
	pSetLayeredWindowAttributes.Call(t.hwnd, 0, uintptr(alpha), lwaAlpha)
}

func toolbarProc(hwnd, message, wParam, lParam uintptr) uintptr {
	t := toolbars[hwnd]
	if t != nil && t.msgLog < 6 && message != wmPaint && message != wmNCHitTest {
		t.msgLog++
		tracef("tb proc msg 0x%04X", message)
	}
	switch message {
	case wmPaint:
		if t != nil {
			var ps paintStruct
			hdc, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
			t.paint(hdc)
			pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		}
		return 0
	case wmDestroy:
		delete(toolbars, hwnd)
	case wmEraseBkgnd:
		return 1
	case wmNCHitTest:
		// 这是一个覆盖在画布上的显示窗口，命中测试交给主窗口做，所以永远算客户区
		return 1 // HTCLIENT
	case wmSetCursor:
		if t != nil && t.owner != 0 {
			return wndProc(t.owner, message, wParam, lParam)
		}
	case wmPointerUpdate, wmPointerDown, wmPointerUp,
		wmMouseMove, wmLButtonDown, wmLButtonUp, wmMouseWheel,
		wmRButtonDown, wmRButtonUp:
		// 鼠标被指针化以后不认 HTTRANSPARENT，这里手动把输入转给主覆盖窗口，
		// 坐标是全局的，命中测试和拖动逻辑都不用改。
		if t != nil && t.owner != 0 {
			if message == wmPointerDown || message == wmLButtonDown {
				tracef("tb forward down 0x%04X", message)
			}
			return wndProc(t.owner, message, wParam, lParam)
		}
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, message, wParam, lParam)
	return r
}

func (t *toolbarWindow) rebuild() {
	if t.memDC != 0 {
		pDeleteDC.Call(t.memDC)
		t.memDC = 0
	}
	if t.bmp != 0 {
		pDeleteObject.Call(t.bmp)
		t.bmp = 0
	}
	hdc, _, _ := pCreateCompatibleDC.Call(0)
	bi := bitmapInfo{}
	bi.Header.BiSize = 40
	bi.Header.BiWidth = int32(t.w)
	bi.Header.BiHeight = -int32(t.h)
	bi.Header.BiPlanes = 1
	bi.Header.BiBitCount = 32
	bi.Header.BiCompression = biRGB
	var bits unsafe.Pointer
	hbm, _, _ := pCreateDIBSection.Call(hdc, uintptr(unsafe.Pointer(&bi)), dibRGBColors, uintptr(unsafe.Pointer(&bits)), 0, 0)
	pSelectObject.Call(hdc, hbm)
	t.memDC, t.bmp, t.bits = hdc, hbm, bits
}

// set 更新窗口位置、圆角区域与内容。region 用面板与弹出面板两个圆角矩形做并集，
// 弹窗与工具条之间的空隙保持透明，阴影沿真实轮廓走。
func (t *toolbarWindow) set(box, panel, popup core.Rect, img *core.Image, version int, dpi float64) {
	if box.Empty() || img == nil || !img.Valid() {
		if t.visible {
			pShowWindow.Call(t.hwnd, swHide)
			t.visible = false
		}
		return
	}
	if box.W != t.w || box.H != t.h {
		t.w, t.h = box.W, box.H
		t.rebuild()
		t.lastBox = core.Rect{}
	}
	if box != t.lastBox {
		t.lastBox = box
		tracef("tb box %v", box)
		t.place(box)
	}

	if panel != t.lastPanel || popup != t.lastPopup {
		t.lastPanel, t.lastPopup = panel, popup
		// dpi 这里是系统 DPI（96/120/144/168），圆角半径要先换算成逻辑倍率
		scale := dpi / 96
		if scale <= 0 {
			scale = 1
		}
		radius := int(18 * scale)
		hr := createRoundRectRgn(panel.X-box.X, panel.Y-box.Y, panel.W, panel.H, radius)
		if !popup.Empty() {
			hr2 := createRoundRectRgn(popup.X-box.X, popup.Y-box.Y, popup.W, popup.H, int(14*scale))
			pCombineRgn.Call(hr, hr, hr2, rgnOr)
			pDeleteObject.Call(hr2)
		}
		// SetWindowRgn 成功后区域归系统所有，不再删除
		pSetWindowRgn.Call(t.hwnd, hr, 1)
	}

	if !t.visible {
		pShowWindow.Call(t.hwnd, swShowNoActivate)
		t.visible = true
	}
	if version != t.version {
		t.version = version
		t.upload(img)
		t.place(box)
		pInvalidateRect.Call(t.hwnd, 0, 0)
		pUpdateWindow.Call(t.hwnd)
	}
}

// place 把窗口摆到 box 并提到最顶层。
// 注意 SetWindowPos 的 hWndInsertAfter 是"放在它下面"，传主窗口会把工具条藏到全屏窗口背后，
// 所以这里统一用 HWND_TOPMOST。
func (t *toolbarWindow) place(box core.Rect) {
	pSetWindowPos.Call(t.hwnd, hwndTopmost,
		uintptr(int32ToUintptr(box.X)), uintptr(int32ToUintptr(box.Y)),
		uintptr(box.W), uintptr(box.H), 0x0010) // SWP_NOACTIVATE
}

// createRoundRectRgn 用面板矩形左上角为原点建一个圆角区域。
func createRoundRectRgn(x, y, w, h, radius int) uintptr {
	if radius < 1 {
		radius = 1
	}
	r, _, _ := pCreateRoundRectRgn.Call(
		iu(x), iu(y), iu(x+w+1), iu(y+h+1),
		uintptr(radius*2), uintptr(radius*2),
	)
	return r
}

// upload 把透明背景的工具条位图合成到不透明的窗口位图。
func (t *toolbarWindow) upload(img *core.Image) {
	if t.bits == nil {
		return
	}
	dst := unsafe.Slice((*uint32)(t.bits), t.w*t.h)
	br := uint32(0xF7)
	bg := uint32(0xF7)
	bb := uint32(0xF8)
	for i := range dst {
		var s uint32
		if i < len(img.Pix) {
			s = img.Pix[i]
		}
		a := (s >> 24) & 0xFF
		if a == 0 {
			dst[i] = toolbarBackdrop
			continue
		}
		ia := 255 - a
		r := ((s>>16)&0xFF)*a + br*ia
		g := ((s>>8)&0xFF)*a + bg*ia
		b := (s&0xFF)*a + bb*ia
		dst[i] = 0xFF000000 | (r/255)<<16 | (g/255)<<8 | (b / 255)
	}
}

func (t *toolbarWindow) paint(hdc uintptr) {
	if t.memDC == 0 || t.w == 0 || t.h == 0 {
		return
	}
	pBitBlt.Call(hdc, 0, 0, uintptr(t.w), uintptr(t.h), t.memDC, 0, 0, srcCopy)
}

func (t *toolbarWindow) destroy() {
	if t.hwnd != 0 {
		pDestroyWindow.Call(t.hwnd)
		t.hwnd = 0
	}
	if t.memDC != 0 {
		pDeleteDC.Call(t.memDC)
		t.memDC = 0
	}
	if t.bmp != 0 {
		pDeleteObject.Call(t.bmp)
		t.bmp = 0
	}
}
