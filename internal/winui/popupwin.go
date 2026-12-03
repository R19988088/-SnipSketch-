package winui

// popupwin.go 把参数面板做成独立的顶层窗口：底图用系统菜单色（GetSysColor(COLOR_MENU)），
// 圆角与投影分别交给 SetWindowRgn 和 CS_DROPSHADOW，窗口里只叠图层化好的滑块内容，
// 不再用自绘的圆角矩形 + 手画阴影。

import (
	"fmt"
	"syscall"
	"unsafe"

	"sketchshot/internal/core"
)

const popupClassName = "SketchShotPopup"

type popupWindow struct {
	hwnd, hInst uintptr
	owner       uintptr
	w, h        int
	memDC       uintptr
	bmp         uintptr
	bits        unsafe.Pointer
	version     int
	visible     bool
	lastBox     core.Rect
	alpha       float64
	brush       uintptr
}

var (
	popups      = map[uintptr]*popupWindow{}
	ppClassOnce bool
)

func newPopupWindow(owner uintptr) (*popupWindow, error) {
	hInst, _, _ := pGetModuleHandleW.Call(0)
	if !ppClassOnce {
		wc := wndClassEx{
			CbSize:        wndClassExSize,
			Style:         csDropshadow,
			LpfnWndProc:   syscall.NewCallback(popupProc),
			HInstance:     hInst,
			LpszClassName: utf16Ptr(popupClassName),
		}
		if r, _, err := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
			return nil, fmt.Errorf("RegisterClassExW(popup) 失败: %v", err)
		}
		ppClassOnce = true
	}
	hwnd, _, err := pCreateWindowExW.Call(
		wsExTopmost|wsExToolWindow|wsExNoActivate|wsExLayered,
		uintptr(unsafe.Pointer(utf16Ptr(popupClassName))),
		uintptr(unsafe.Pointer(utf16Ptr(""))),
		wsPopup,
		0, 0, 1, 1, 0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return nil, fmt.Errorf("CreateWindowExW(popup) 失败: %v", err)
	}
	p := &popupWindow{hwnd: hwnd, hInst: hInst, owner: owner, alpha: 1}
	popups[hwnd] = p
	return p, nil
}

func popupProc(hwnd, message, wParam, lParam uintptr) uintptr {
	p := popups[hwnd]
	switch message {
	case wmPaint:
		if p != nil {
			var ps paintStruct
			hdc, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
			p.paint(hdc, &ps)
			pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		}
		return 0
	case wmEraseBkgnd:
		return 1
	case wmDestroy:
		delete(popups, hwnd)
	case wmNCHitTest:
		return 1 // HTCLIENT
	case wmSetCursor:
		if p != nil && p.owner != 0 {
			return wndProc(p.owner, message, wParam, lParam)
		}
	case wmPointerUpdate, wmPointerDown, wmPointerUp,
		wmMouseMove, wmLButtonDown, wmLButtonUp, wmMouseWheel,
		wmRButtonDown, wmRButtonUp:
		if p != nil && p.owner != 0 {
			return wndProc(p.owner, message, wParam, lParam)
		}
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, message, wParam, lParam)
	return r
}

// panelColor 是参数面板的底色，与工具条同为 picSSS 的 0xf7f7f8。
// 面板的圆角与投影仍交给系统（SetWindowRgn + CS_DROPSHADOW），这里只提供一个纯色刷子，
// 不画任何圆角矩形或阴影。
const panelColor = 0x00F7F7F8

// sysMenuColor 兼容旧名：返回面板底色（COLORREF 顺序：低字节 R）。
func sysMenuColor() uint32 { return panelColor }

func (p *popupWindow) rebuild() {
	if p.memDC != 0 {
		pDeleteDC.Call(p.memDC)
		p.memDC = 0
	}
	if p.bmp != 0 {
		pDeleteObject.Call(p.bmp)
		p.bmp = 0
	}
	hdc, _, _ := pCreateCompatibleDC.Call(0)
	bi := bitmapInfo{}
	bi.Header.BiSize = 40
	bi.Header.BiWidth = int32(p.w)
	bi.Header.BiHeight = -int32(p.h)
	bi.Header.BiPlanes = 1
	bi.Header.BiBitCount = 32
	bi.Header.BiCompression = biRGB
	var bits unsafe.Pointer
	hbm, _, _ := pCreateDIBSection.Call(hdc, uintptr(unsafe.Pointer(&bi)), dibRGBColors, uintptr(unsafe.Pointer(&bits)), 0, 0)
	pSelectObject.Call(hdc, hbm)
	p.memDC, p.bmp, p.bits = hdc, hbm, bits
}

// set 更新面板位置、系统圆角与内容。dpi 用于把 14pt 圆角换算成物理像素。
func (p *popupWindow) set(box core.Rect, img *core.Image, version int, dpi float64) {
	if box.Empty() || img == nil || !img.Valid() {
		p.hide()
		return
	}
	if box.W != p.w || box.H != p.h {
		p.w, p.h = box.W, box.H
		p.rebuild()
		p.lastBox = core.Rect{}
	}
	if box != p.lastBox {
		p.lastBox = box
		tracef("pp box %v", box)
		scale := dpi / 96
		if scale <= 0 {
			scale = 1
		}
		hr := createRoundRectRgn(0, 0, box.W, box.H, int(14*scale))
		pSetWindowRgn.Call(p.hwnd, hr, 1)
		pSetWindowPos.Call(p.hwnd, hwndTopmost,
			uintptr(int32ToUintptr(box.X)), uintptr(int32ToUintptr(box.Y)),
			uintptr(box.W), uintptr(box.H), 0x0010)
	}
	if !p.visible {
		pShowWindow.Call(p.hwnd, swShowNoActivate)
		p.visible = true
	}
	if version != p.version {
		p.version = version
		p.upload(img)
		pInvalidateRect.Call(p.hwnd, 0, 0)
		pUpdateWindow.Call(p.hwnd)
	}
}

func (p *popupWindow) hide() {
	if p.visible {
		pShowWindow.Call(p.hwnd, swHide)
		p.visible = false
	}
}

func (p *popupWindow) applyOpacity(v float64) {
	if v <= 0 {
		v = 1
	}
	if v > 1 {
		v = 1
	}
	p.alpha = v
	if p.hwnd == 0 {
		return
	}
	alpha := uint32(v*255 + 0.5)
	pSetLayeredWindowAttributes.Call(p.hwnd, 0, uintptr(alpha), lwaAlpha)
}

// upload 把透明底的滑块内容叠到系统菜单色上。
func (p *popupWindow) upload(img *core.Image) {
	if p.bits == nil {
		return
	}
	mc := sysMenuColor()
	// GetSysColor 返回 COLORREF：低字节是 R，其次 G，再 B
	mr := mc & 0xFF
	mg := (mc >> 8) & 0xFF
	mb := (mc >> 16) & 0xFF
	dst := unsafe.Slice((*uint32)(p.bits), p.w*p.h)
	for i := range dst {
		var s uint32
		if i < len(img.Pix) {
			s = img.Pix[i]
		}
		a := (s >> 24) & 0xFF
		if a == 0 {
			dst[i] = 0xFF000000 | mc
			continue
		}
		ia := 255 - a
		r := ((s>>16)&0xFF)*a + mr*ia
		g := ((s >> 8) & 0xFF)*a + mg*ia
		b := (s & 0xFF) * a + mb*ia
		dst[i] = 0xFF000000 | (r/255)<<16 | (g/255)<<8 | (b / 255)
	}
}

func (p *popupWindow) paint(hdc uintptr, ps *paintStruct) {
	if p.brush == 0 {
		p.brush, _, _ = pCreateSolidBrush.Call(uintptr(panelColor))
	}
	if p.brush != 0 {
		pFillRect.Call(hdc, uintptr(unsafe.Pointer(&ps.RcPaint)), p.brush)
	}
	if p.memDC == 0 || p.w == 0 || p.h == 0 {
		return
	}
	pBitBlt.Call(hdc, 0, 0, uintptr(p.w), uintptr(p.h), p.memDC, 0, 0, srcCopy)
}

func (p *popupWindow) destroy() {
	if p.hwnd != 0 {
		pDestroyWindow.Call(p.hwnd)
		p.hwnd = 0
	}
	if p.brush != 0 {
		pDeleteObject.Call(p.brush)
		p.brush = 0
	}
	if p.memDC != 0 {
		pDeleteDC.Call(p.memDC)
		p.memDC = 0
	}
	if p.bmp != 0 {
		pDeleteObject.Call(p.bmp)
		p.bmp = 0
	}
}
