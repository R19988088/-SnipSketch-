package winui

import (
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")

	pRegisterClassExW              = user32.NewProc("RegisterClassExW")
	pUnregisterClassW              = user32.NewProc("UnregisterClassW")
	pCreateWindowExW               = user32.NewProc("CreateWindowExW")
	pFindWindowW                   = user32.NewProc("FindWindowW")
	pDestroyWindow                 = user32.NewProc("DestroyWindow")
	pDefWindowProcW                = user32.NewProc("DefWindowProcW")
	pShowWindow                    = user32.NewProc("ShowWindow")
	pUpdateWindow                  = user32.NewProc("UpdateWindow")
	pGetMessageW                   = user32.NewProc("GetMessageW")
	pTranslateMessage              = user32.NewProc("TranslateMessage")
	pDispatchMessageW              = user32.NewProc("DispatchMessageW")
	pPostQuitMessage               = user32.NewProc("PostQuitMessage")
	pInvalidateRect                = user32.NewProc("InvalidateRect")
	pGetDC                         = user32.NewProc("GetDC")
	pUpdateLayeredWindow           = user32.NewProc("UpdateLayeredWindow")
	pReleaseDC                     = user32.NewProc("ReleaseDC")
	pGetSystemMetrics              = user32.NewProc("GetSystemMetrics")
	pSetWindowPos                  = user32.NewProc("SetWindowPos")
	pSetForegroundWindow           = user32.NewProc("SetForegroundWindow")
	pSetActiveWindow               = user32.NewProc("SetActiveWindow")
	pBringWindowToTop              = user32.NewProc("BringWindowToTop")
	pGetFocus                      = user32.NewProc("GetFocus")
	pGetModuleHandleW              = kernel32.NewProc("GetModuleHandleW")
	pGetModuleFileNameW            = kernel32.NewProc("GetModuleFileNameW")
	pLoadCursorW                   = user32.NewProc("LoadCursorW")
	pSetCapture                    = user32.NewProc("SetCapture")
	pReleaseCapture                = user32.NewProc("ReleaseCapture")
	pBeginPaint                    = user32.NewProc("BeginPaint")
	pEndPaint                      = user32.NewProc("EndPaint")
	pGetCursorPos                  = user32.NewProc("GetCursorPos")
	pGetWindowRect                 = user32.NewProc("GetWindowRect")
	pScreenToClient                = user32.NewProc("ScreenToClient")
	pClientToScreen                = user32.NewProc("ClientToScreen")
	pSendMessageW                  = user32.NewProc("SendMessageW")
	pSetTimer                      = user32.NewProc("SetTimer")
	pKillTimer                     = user32.NewProc("KillTimer")
	pPostMessageW                  = user32.NewProc("PostMessageW")
	pVkKeyScanW                    = user32.NewProc("VkKeyScanW")
	pEnableMouseInPointer          = user32.NewProc("EnableMouseInPointer")
	pGetPointerInfo                = user32.NewProc("GetPointerInfo")
	pGetPointerPenInfo             = user32.NewProc("GetPointerPenInfo")
	pGetPointerType                = user32.NewProc("GetPointerType")
	pGetPointerDeviceRects         = user32.NewProc("GetPointerDeviceRects")
	pGetDpiForWindow               = user32.NewProc("GetDpiForWindow")
	pGetDpiForSystem               = user32.NewProc("GetDpiForSystem")
	pSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	pSetThreadDpiAwarenessContext  = user32.NewProc("SetThreadDpiAwarenessContext")
	pDrawTextW                     = user32.NewProc("DrawTextW")
	pClipCursor                    = user32.NewProc("ClipCursor")
	pOpenClipboard                 = user32.NewProc("OpenClipboard")
	pCloseClipboard                = user32.NewProc("CloseClipboard")
	pEmptyClipboard                = user32.NewProc("EmptyClipboard")
	pSetClipboardData              = user32.NewProc("SetClipboardData")
	pRegisterClipboardFormatW      = user32.NewProc("RegisterClipboardFormatW")
	pIsClipboardFormatAvailable    = user32.NewProc("IsClipboardFormatAvailable")
	pIsWindowVisible               = user32.NewProc("IsWindowVisible")
	pSetLastError                  = kernel32.NewProc("SetLastError")
	pSetCursor                     = user32.NewProc("SetCursor")
	pShowCursor                    = user32.NewProc("ShowCursor")
	pLoadImageW                    = user32.NewProc("LoadImageW")
	pMessageBoxW                   = user32.NewProc("MessageBoxW")
	pGetKeyState                   = user32.NewProc("GetKeyState")
	pSetCursorPos                  = user32.NewProc("SetCursorPos")
	pMapVirtualKeyW                = user32.NewProc("MapVirtualKeyW")
	pSetWindowLongPtrW             = user32.NewProc("SetWindowLongPtrW")
	pGetWindowLongPtrW             = user32.NewProc("GetWindowLongPtrW")
	pSetFocus                      = user32.NewProc("SetFocus")
	pGetParent                     = user32.NewProc("GetParent")
	pSetWindowTextW                = user32.NewProc("SetWindowTextW")
	pGetWindowTextW                = user32.NewProc("GetWindowTextW")
	pGetWindowTextLengthW          = user32.NewProc("GetWindowTextLengthW")
	pGetClientRect                 = user32.NewProc("GetClientRect")
	pCallWindowProcW               = user32.NewProc("CallWindowProcW")
	pSetWindowRgn                  = user32.NewProc("SetWindowRgn")

	pCreateCompatibleDC    = gdi32.NewProc("CreateCompatibleDC")
	pCreateDCW             = gdi32.NewProc("CreateDCW")
	pDeleteDC              = gdi32.NewProc("DeleteDC")
	pCreateDIBSection      = gdi32.NewProc("CreateDIBSection")
	pSelectObject          = gdi32.NewProc("SelectObject")
	pCreateRoundRectRgn    = gdi32.NewProc("CreateRoundRectRgn")
	pCombineRgn            = gdi32.NewProc("CombineRgn")
	pDeleteObject          = gdi32.NewProc("DeleteObject")
	pBitBlt                = gdi32.NewProc("BitBlt")
	pCreateFontW           = gdi32.NewProc("CreateFontW")
	pSetTextColor          = gdi32.NewProc("SetTextColor")
	pSetBkMode             = gdi32.NewProc("SetBkMode")
	pTextOutW              = gdi32.NewProc("TextOutW")
	pGetTextExtentPoint32W = gdi32.NewProc("GetTextExtentPoint32W")
	pSetBkColor            = gdi32.NewProc("SetBkColor")
	pCreateSolidBrush      = gdi32.NewProc("CreateSolidBrush")
	pCreatePen             = gdi32.NewProc("CreatePen")
	pEllipse               = gdi32.NewProc("Ellipse")
	pFillRect              = user32.NewProc("FillRect")
	pGetStockObject        = gdi32.NewProc("GetStockObject")

	pGlobalAlloc    = kernel32.NewProc("GlobalAlloc")
	pGlobalLock     = kernel32.NewProc("GlobalLock")
	pGlobalUnlock   = kernel32.NewProc("GlobalUnlock")
	pGlobalFree     = kernel32.NewProc("GlobalFree")
	pGetTickCount64 = kernel32.NewProc("GetTickCount64")

	pOleInitialize    = ole32.NewProc("OleInitialize")
	pOleUninitialize  = ole32.NewProc("OleUninitialize")
	pCoCreateInstance = ole32.NewProc("CoCreateInstance")
	pCoTaskMemFree    = ole32.NewProc("CoTaskMemFree")

	pAdjustWindowRectEx   = user32.NewProc("AdjustWindowRectEx")
	pSHBrowseForFolderW   = shell32.NewProc("SHBrowseForFolderW")
	pSHGetPathFromIDListW = shell32.NewProc("SHGetPathFromIDListW")
	pShellExecuteW        = shell32.NewProc("ShellExecuteW")
)

type point struct{ X, Y int32 }

type rect struct{ Left, Top, Right, Bottom int32 }

// size 对应 Win32 的 SIZE（UpdateLayeredWindow 的 psize）。
type size struct{ CX, CY int32 }

// blendFunction 对应 Win32 的 BLENDFUNCTION（4 个字节）。
type blendFunction struct {
	BlendOp             byte
	BlendFlags          byte
	SourceConstantAlpha byte
	AlphaFormat         byte
}

const (
	acSrcOver  = 0
	acSrcAlpha = 1
	ulwAlpha   = 2
)

type msg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
	Private uint32
}

type wndClassEx struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type bitmapInfoHeader struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
}

type bitmapInfo struct {
	Header bitmapInfoHeader
	Colors [4]uint32
}

type pointerInfo struct {
	PointerType        uint32
	PointerID          uint32
	FrameID            uint32
	PointerFlags       uint32
	SourceDevice       uintptr
	HwndTarget         uintptr
	PtPixelLocation    point
	PtHimetricLocation point
	PtPixelLocationRaw point
	PtHimetricRaw      point
	DwTime             uint32
	HistoryCount       uint32
	InputData          int32
	DwKeyStates        uint32
	PerformanceCount   uint64
	ButtonChangeType   int32
}

type pointerPenInfo struct {
	PointerInfo pointerInfo
	PenFlags    uint32
	PenMask     uint32
	Pressure    uint32
	Rotation    uint32
	TiltX       int32
	TiltY       int32
}

const (
	// PEN_MASK_* 是 POINTER_PEN_INFO.PenMask 里的有效位，不是 GetPointerPenInfo 的入参。
	penMaskPressure = 0x00000001
	penMaskRotation = 0x00000002
	penMaskTiltX    = 0x00000004
	penMaskTiltY    = 0x00000008

	// POINTER_INFO.PointerFlags：INCONTACT 表示笔尖/触点确实压在表面上。
	// 悬停只有 INRANGE，没有 INCONTACT；悬停包不能取压，更不能写入笔画。
	pointerFlagInContact = 0x00000004

	wmDestroy       = 0x0002
	wmSize          = 0x0005
	wmPaint         = 0x000F
	wmEraseBkgnd    = 0x0014
	wmNCHitTest     = 0x0084
	wmKeyDown       = 0x0100
	wmChar          = 0x0102
	wmTimer         = 0x0113
	wmLButtonDown   = 0x0201
	wmLButtonUp     = 0x0202
	wmLButtonDblClk = 0x0203
	wmMouseMove     = 0x0200
	wmMouseWheel    = 0x020A
	wmRButtonDown   = 0x0204
	wmRButtonUp     = 0x0205

	wmPointerUpdate = 0x0245
	wmPointerDown   = 0x0246
	wmPointerUp     = 0x0247

	wsPopup   = 0x80000000
	wsVisible = 0x10000000
	wsChild   = 0x40000000
	wsBorder  = 0x00800000
	wsTabStop = 0x00010000
	wsVScroll = 0x00200000

	wsExTopmost     = 0x00000008
	wsExTransparent = 0x00000020
	wsExToolWindow  = 0x00000080
	wsExAppWindow   = 0x00040000
	wsExLayered     = 0x00080000
	wsExNoActivate  = 0x08000000

	swShow           = 5
	swShowNoActivate = 4
	swHide           = 0
	swRestore        = 9

	// CS_DROPSHADOW：让窗口管理器（DWM）给这个顶层窗口画系统小投影。
	csDropshadow = 0x00020000
	// RGN_OR 用于把工具条与弹出面板两块圆角区域合并成一个窗口区域。
	rgnOr         = 2
	htTransparent = ^uintptr(0)

	hwndTopmost = ^uintptr(0) // -1
	hwndTop     = uintptr(0)

	smXVirtualScreen  = 76
	smYVirtualScreen  = 77
	smCXVirtualScreen = 78
	smCYVirtualScreen = 79

	srcCopy    = 0x00CC0020
	captureBlt = 0x40000000

	dibRGBColors = 0
	biRGB        = 0

	gmemMoveable = 0x0042

	cfDIB   = 8
	cfDIBV5 = 17

	idcArrow   = 32512
	idcIBeam   = 32513
	idcCross   = 32515
	idcHand    = 32649
	idcSizeAll = 32646
	idcWait    = 32514

	vkEscape       = 0x1B
	vkReturn       = 0x0D
	vkBack         = 0x08
	vkControl      = 0x11
	vkShift        = 0x10
	vkZ            = 0x5A
	vkA            = 0x41
	vkLeftBracket  = 0xDB
	vkRightBracket = 0xDD

	emSetSel  = 0x00B1
	wmSetFont = 0x0030

	stockNullPen = 8

	gwlpWndProc = ^uintptr(3) // -4
)

func utf16Ptr(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func rgb(c uint32) uint32 { return c }
func mkColor(r, g, b uint8) uintptr {
	return uintptr(uint32(r) | uint32(g)<<8 | uint32(b)<<16)
}

func loWord(v uintptr) uint16 { return uint16(v & 0xFFFF) }

// 结构体尺寸用于 cbSize 字段。
var (
	wndClassExSize = uint32(unsafe.Sizeof(wndClassEx{}))
	bitmapInfoSize = uint32(unsafe.Sizeof(bitmapInfo{}))
)
