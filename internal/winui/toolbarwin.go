package winui

import (
	"fmt"
	"syscall"
	"unsafe"

	"sketchshot/internal/core"
)

// toolbarwin.go 把工具条做成独立的顶层分层窗口：
// 面板、20% 黑描边和外侧小投影都由 UpdateLayeredWindow 按像素 alpha 合成，
// 窗口本身只负责显示。WM_NCHITTEST 返回 HTCLIENT，鼠标/笔消息继续落到主覆盖窗口，
// 命中测试、拖动逻辑都留在 app 里，不需要两套输入路径。

const toolbarClassName = "SketchShotToolbar"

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
			Style:         0,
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
		0, 0, 1, 1, owner, 0, hInst, 0,
	)
	if hwnd == 0 {
		return nil, fmt.Errorf("CreateWindowExW(toolbar) 失败: %v", err)
	}
	t := &toolbarWindow{hwnd: hwnd, hInst: hInst, owner: owner}
	toolbars[hwnd] = t
	return t, nil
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
			pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
			_ = hdc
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

// set 更新窗口位置与像素内容。面板外圈已经含透明留白，不再设圆角窗口区域。
func (t *toolbarWindow) set(box core.Rect, img *core.Image, version int) {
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

	if version != t.version {
		t.version = version
		t.upload(img)
		t.updateLayered(box)
		pInvalidateRect.Call(t.hwnd, 0, 0)
	}

	if !t.visible {
		pShowWindow.Call(t.hwnd, swShowNoActivate)
		t.visible = true
	}
}

// place 把窗口摆到 box 并提到最顶层。
// 注意 SetWindowPos 的 hWndInsertAfter 是"放在它下面"，传主窗口会把工具条藏到全屏窗口背后，
// 所以这里统一用 HWND_TOPMOST。
func (t *toolbarWindow) place(box core.Rect) {
	pSetWindowPos.Call(t.hwnd, hwndTopmost,
		uintptr(int32ToUintptr(box.X)), uintptr(int32ToUintptr(box.Y)),
		uintptr(box.W), uintptr(box.H), 0x0010) // SWP_NOACTIVATE
	// 全屏覆盖层和工具条同为 TOPMOST 时，新建的 TOPMOST 窗不保证一定压在旧窗上面。
	// 把 owner 显式摆到工具条下面，工具条才不会被全屏覆盖层盖住。
	if t.owner != 0 {
		const swpNoMove, swpNoSize, swpNoActivate = 0x0002, 0x0001, 0x0010
		pSetWindowPos.Call(t.owner, t.hwnd, 0, 0, 0, 0,
			swpNoMove|swpNoSize|swpNoActivate)
	}
}

// createRoundRectRgn 用左上角为原点建一个圆角区域（弹出面板仍用它做窗口轮廓）。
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

// upload 把工具条 ARGB 位图转成 UpdateLayeredWindow 需要的预乘 BGRA。
// 透明像素保持全 0，面板/描边/阴影按各自 alpha 交给 DWM 合成，窗口外不会出现底色块。
func (t *toolbarWindow) upload(img *core.Image) {
	if t.bits == nil {
		return
	}
	dst := unsafe.Slice((*uint32)(t.bits), t.w*t.h)
	for i := range dst {
		var s uint32
		if i < len(img.Pix) {
			s = img.Pix[i]
		}
		a := (s >> 24) & 0xFF
		if a == 0 {
			dst[i] = 0
			continue
		}
		r := (s >> 16) & 0xFF
		g := (s >> 8) & 0xFF
		b := s & 0xFF
		if a != 255 {
			r = (r*a + 127) / 255
			g = (g*a + 127) / 255
			b = (b*a + 127) / 255
		}
		dst[i] = a<<24 | r<<16 | g<<8 | b
	}
}

// updateLayered 用一次 UpdateLayeredWindow 同时更新像素 alpha 与窗口位置。
func (t *toolbarWindow) updateLayered(box core.Rect) {
	if t.memDC == 0 || t.w == 0 || t.h == 0 {
		return
	}
	screenDC, _, _ := pGetDC.Call(0)
	if screenDC == 0 {
		return
	}
	defer pReleaseDC.Call(0, screenDC)

	ptDst := point{X: int32(box.X), Y: int32(box.Y)}
	sz := size{CX: int32(t.w), CY: int32(t.h)}
	ptSrc := point{}
	blend := blendFunction{BlendOp: acSrcOver, SourceConstantAlpha: 255, AlphaFormat: acSrcAlpha}
	r, _, err := pUpdateLayeredWindow.Call(
		t.hwnd,
		screenDC,
		uintptr(unsafe.Pointer(&ptDst)),
		uintptr(unsafe.Pointer(&sz)),
		t.memDC,
		uintptr(unsafe.Pointer(&ptSrc)),
		0,
		uintptr(unsafe.Pointer(&blend)),
		ulwAlpha,
	)
	if r == 0 {
		tracef("UpdateLayeredWindow 失败: %v", err)
	}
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
