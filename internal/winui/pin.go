package winui

// 贴图窗口：把截好的图钉在屏幕最上层，可拖动，双击或右键关闭。
// 这是 SnapClick「贴图」的对应实现。

import (
	"image"
	"math"
	"syscall"
	"unsafe"

	"sketchshot/internal/core"
)

const pinClassName = "SketchShotPinWindow"

var (
	pinWindows   = map[uintptr]*PinWindow{}
	pinClassOnce bool
)

// PinWindow 是一张贴在图。
type PinWindow struct {
	hwnd uintptr
	img  *core.Image
	dc   uintptr
	bmp  uintptr
	old  uintptr
	w, h int

	dragging     bool
	dragPt       point
	dragWinX     int
	dragWinY     int
	closed       bool
}

// CreatePin 在屏幕 (x,y) 处钉一张图，尺寸过大时等比缩到虚拟桌面的 80%。
func CreatePin(rgba *image.RGBA, x, y int) *PinWindow {
	if rgba == nil {
		return nil
	}
	w := rgba.Bounds().Dx()
	h := rgba.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil
	}
	img := rgbaToCore(rgba)
	vw, vh := screenVirtualSize()
	maxW := int(float64(vw) * 0.8)
	maxH := int(float64(vh) * 0.8)
	if maxW > 0 && maxH > 0 && (w > maxW || h > maxH) {
		sc := math.Min(float64(maxW)/float64(w), float64(maxH)/float64(h))
		nw := int(float64(w) * sc)
		if nw < 1 {
			nw = 1
		}
		nh := int(float64(h) * sc)
		if nh < 1 {
			nh = 1
		}
		img = scaleCoreImage(img, nw, nh)
		w, h = nw, nh
	}

	hInst, _, _ := pGetModuleHandleW.Call(0)
	if !pinClassOnce {
		cursor, _, _ := pLoadCursorW.Call(0, idcArrow)
		wc := wndClassEx{
			CbSize:        wndClassExSize,
			Style:         0x0008, // CS_DBLCLKS
			LpfnWndProc:   syscall.NewCallback(wndProc),
			HInstance:     hInst,
			HCursor:       cursor,
			LpszClassName: utf16Ptr(pinClassName),
		}
		if r, _, _ := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
			return nil
		}
		pinClassOnce = true
	}

	hwnd, _, _ := pCreateWindowExW.Call(
		wsExTopmost|wsExToolWindow,
		uintptr(unsafe.Pointer(utf16Ptr(pinClassName))),
		uintptr(unsafe.Pointer(utf16Ptr("速写截图 · 贴图"))),
		wsPopup|wsVisible|wsBorder,
		uintptr(int32ToUintptr(x)), uintptr(int32ToUintptr(y)),
		uintptr(w), uintptr(h),
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return nil
	}
	p := &PinWindow{hwnd: hwnd, img: img, w: w, h: h}
	p.makeDC()
	pinWindows[hwnd] = p
	pShowWindow.Call(hwnd, swShow)
	return p
}

func (p *PinWindow) makeDC() {
	mem, _, _ := pCreateCompatibleDC.Call(0)
	if mem == 0 {
		return
	}
	bi := bitmapInfo{}
	bi.Header.BiSize = 40
	bi.Header.BiWidth = int32(p.w)
	bi.Header.BiHeight = -int32(p.h)
	bi.Header.BiPlanes = 1
	bi.Header.BiBitCount = 32
	bi.Header.BiCompression = biRGB
	var bits unsafe.Pointer
	hbm, _, _ := pCreateDIBSection.Call(mem, uintptr(unsafe.Pointer(&bi)), dibRGBColors, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if hbm == 0 || bits == nil {
		pDeleteDC.Call(mem)
		return
	}
	old, _, _ := pSelectObject.Call(mem, hbm)
	p.dc, p.bmp, p.old = mem, hbm, old
	dib := unsafe.Slice((*uint32)(bits), p.w*p.h)
	copy(dib, p.img.Pix[:p.w*p.h])
}

func (p *PinWindow) close() {
	if p.closed {
		return
	}
	p.closed = true
	delete(pinWindows, p.hwnd)
	pDestroyWindow.Call(p.hwnd)
	if p.dc != 0 {
		pSelectObject.Call(p.dc, p.old)
		pDeleteObject.Call(p.bmp)
		pDeleteDC.Call(p.dc)
		p.dc = 0
	}
	if mainClosed && len(pinWindows) == 0 {
		pPostQuitMessage.Call(0)
	}
}

func (p *PinWindow) proc(message, wParam, lParam uintptr) uintptr {
	switch message {
	case wmPaint:
		var ps paintStruct
		hdc, _, _ := pBeginPaint.Call(p.hwnd, uintptr(unsafe.Pointer(&ps)))
		if p.dc != 0 {
			pBitBlt.Call(hdc, 0, 0, uintptr(p.w), uintptr(p.h), p.dc, 0, 0, srcCopy)
		}
		pEndPaint.Call(p.hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0
	case wmEraseBkgnd:
		return 1
	case wmLButtonDown:
		p.dragging = true
		pGetCursorPos.Call(uintptr(unsafe.Pointer(&p.dragPt)))
		var wr rect
		pGetWindowRect.Call(p.hwnd, uintptr(unsafe.Pointer(&wr)))
		p.dragWinX, p.dragWinY = int(wr.Left), int(wr.Top)
		pSetCapture.Call(p.hwnd)
		return 0
	case wmMouseMove:
		if p.dragging {
			var cur point
			pGetCursorPos.Call(uintptr(unsafe.Pointer(&cur)))
			nx := p.dragWinX + int(cur.X-p.dragPt.X)
			ny := p.dragWinY + int(cur.Y-p.dragPt.Y)
			pSetWindowPos.Call(p.hwnd, hwndTopmost, uintptr(int32ToUintptr(nx)), uintptr(int32ToUintptr(ny)),
				0, 0, 0x0001|0x0004|0x0010) // NOSIZE|NOZORDER|NOACTIVATE
		}
		return 0
	case wmLButtonUp:
		if p.dragging {
			p.dragging = false
			pReleaseCapture.Call()
		}
		return 0
	case wmLButtonDblClk, wmRButtonUp:
		p.close()
		return 0
	case wmDestroy:
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(p.hwnd, message, wParam, lParam)
	return r
}

func screenVirtualSize() (int, int) {
	w, _, _ := pGetSystemMetrics.Call(smCXVirtualScreen)
	h, _, _ := pGetSystemMetrics.Call(smCYVirtualScreen)
	return int(int32(w)), int(int32(h))
}

func rgbaToCore(r *image.RGBA) *core.Image {
	im := core.NewImage(r.Bounds().Dx(), r.Bounds().Dy())
	for y := 0; y < im.H; y++ {
		o := y*r.Stride + (r.Rect.Min.X * 4)
		for x := 0; x < im.W; x++ {
			i := o + x*4
			im.Pix[y*im.W+x] = 0xFF000000 | uint32(r.Pix[i])<<16 | uint32(r.Pix[i+1])<<8 | uint32(r.Pix[i+2])
		}
	}
	return im
}

func scaleCoreImage(src *core.Image, w, h int) *core.Image {
	dst := core.NewImage(w, h)
	for y := 0; y < h; y++ {
		sy := y * src.H / h
		for x := 0; x < w; x++ {
			sx := x * src.W / w
			dst.Pix[y*w+x] = src.Pix[sy*src.W+sx]
		}
	}
	return dst
}
