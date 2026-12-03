package winui

import (
	"syscall"
	"unsafe"
)

// 文字输入走原生 EDIT 控件：这样中文输入法（IME）可以直接工作，
// 不需要自己维护候选框与组合串。

const inputClassName = "SketchShotInputWindow"

type textDialog struct {
	hwnd    uintptr
	edit    uintptr
	parent  uintptr
	onDone  func(string)
	dpi     float64
	oldProc uintptr
}

var (
	inputRegistered bool
	dialogs         = map[uintptr]*textDialog{}
	editDialogs     = map[uintptr]*textDialog{}
)

func screenCenter() (int, int) {
	vx, vy, vw, vh := VirtualScreen()
	return vx + vw/2, vy + vh/2
}

func (w *Window) askText(prompt, initial string, onDone func(string)) {
	if !inputRegistered {
		cursor, _, _ := pLoadCursorW.Call(0, idcIBeam)
		wc := wndClassEx{
			CbSize:        wndClassExSize,
			LpfnWndProc:   syscall.NewCallback(inputProc),
			HInstance:     w.hInst,
			HCursor:       cursor,
			LpszClassName: utf16Ptr(inputClassName),
		}
		if r, _, _ := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
			return
		}
		inputRegistered = true
	}

	s := w.dpi / 96
	width := int(520 * s)
	height := int(148 * s)
	cx, cy := screenCenter()
	x := cx - width/2
	y := cy - height/2

	hwnd, _, _ := pCreateWindowExW.Call(
		wsExTopmost|wsExToolWindow|wsExAppWindow,
		uintptr(unsafe.Pointer(utf16Ptr(inputClassName))),
		uintptr(unsafe.Pointer(utf16Ptr("文字标注"))),
		wsPopup|wsVisible,
		uintptr(int32ToUintptr(x)), uintptr(int32ToUintptr(y)),
		uintptr(width), uintptr(height),
		w.hwnd, 0, w.hInst, 0,
	)
	if hwnd == 0 {
		return
	}
	d := &textDialog{hwnd: hwnd, parent: w.hwnd, onDone: onDone, dpi: w.dpi}
	dialogs[hwnd] = d

	pad := int(18 * s)
	label := prompt
	if label == "" {
		label = "文字"
	}
	// 提示文字
	pCreateWindowExW.Call(0,
		uintptr(unsafe.Pointer(utf16Ptr("STATIC"))),
		uintptr(unsafe.Pointer(utf16Ptr(label))),
		wsChild|wsVisible,
		uintptr(int32ToUintptr(x+pad)), uintptr(int32ToUintptr(y+pad)),
		uintptr(width-pad*2), uintptr(int(20*s)),
		hwnd, 0, w.hInst, 0)

	edit, _, _ := pCreateWindowExW.Call(0,
		uintptr(unsafe.Pointer(utf16Ptr("EDIT"))),
		uintptr(unsafe.Pointer(utf16Ptr(initial))),
		wsChild|wsVisible|wsBorder|wsTabStop|0x0080|0x0004, // ES_AUTOHSCROLL | ES_LEFT
		uintptr(int32ToUintptr(x+pad)), uintptr(int32ToUintptr(y+pad+int(24*s))),
		uintptr(width-pad*2), uintptr(int(32*s)),
		hwnd, 0, w.hInst, 0)
	d.edit = edit
	editDialogs[edit] = d

	font := w.text.font(15*s, false)
	pSendMessageW.Call(edit, wmSetFont, font, 1)
	pSendMessageW.Call(edit, emSetSel, 0, ^uintptr(0))
	pSetFocus.Call(edit)
	// 子类化 EDIT 拦截回车与 Esc，其余消息交回原窗口过程，输入法才能正常工作
	d.oldProc, _, _ = pGetWindowLongPtrW.Call(edit, gwlpWndProc)
	pSetWindowLongPtrW.Call(edit, gwlpWndProc, syscall.NewCallback(editProc))
}

func (d *textDialog) confirm() {
	var buf [512]uint16
	n, _, _ := pGetWindowTextW.Call(d.edit, uintptr(unsafe.Pointer(&buf[0])), 512)
	text := ""
	if n > 0 {
		text = string(utf16ToString(buf[:n]))
	}
	d.close()
	if d.onDone != nil && text != "" {
		d.onDone(text)
	}
}

func (d *textDialog) close() {
	if d.hwnd == 0 {
		return
	}
	delete(dialogs, d.hwnd)
	delete(editDialogs, d.edit)
	hw := d.hwnd
	d.hwnd = 0
	pDestroyWindow.Call(hw)
	if d.parent != 0 {
		pSetForegroundWindow.Call(d.parent)
	}
}

func utf16ToString(b []uint16) string {
	return syscall.UTF16ToString(b)
}

func inputProc(hwnd, message, wParam, lParam uintptr) uintptr {
	switch message {
	case wmPaint:
		var ps paintStruct
		hdc, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		var rc rect
		pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
		brush, _, _ := pCreateSolidBrush.Call(mkColor(28, 30, 34))
		pFillRect.Call(hdc, uintptr(unsafe.Pointer(&rc)), brush)
		pDeleteObject.Call(brush)
		pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0
	case wmClose:
		if d, ok := dialogs[hwnd]; ok {
			d.close()
		}
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, message, wParam, lParam)
	return r
}

func editProc(hwnd, message, wParam, lParam uintptr) uintptr {
	d := editDialogs[hwnd]
	if d != nil {
		if message == wmKeyDown {
			switch uint32(wParam) {
			case vkReturn:
				d.confirm()
				return 0
			case vkEscape:
				d.close()
				return 0
			}
		}
		if d.oldProc != 0 {
			r, _, _ := pCallWindowProcW.Call(d.oldProc, hwnd, message, wParam, lParam)
			return r
		}
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, message, wParam, lParam)
	return r
}
