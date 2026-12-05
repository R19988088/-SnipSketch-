package winui

// 设置页：目前只有一项——截图保存目录。
// 配置写在 %APPDATA%\SketchShot\settings.json，回车 / Ctrl+S 都按它落盘。

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

// ---------- 配置读写 ----------

type settingsData struct {
	SaveDir string `json:"save_dir"`
}

var (
	settingsOnce sync.Once
	settingsMu   sync.Mutex
	settingsCur  settingsData
)

func settingsFile() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		dir = filepath.Join(os.Getenv("USERPROFILE"), "AppData", "Roaming")
	}
	return filepath.Join(dir, "SketchShot", "settings.json")
}

func loadSettings() {
	settingsOnce.Do(func() {
		raw, err := os.ReadFile(settingsFile())
		if err != nil {
			return
		}
		var s settingsData
		if json.Unmarshal(raw, &s) == nil {
			settingsMu.Lock()
			settingsCur = s
			settingsMu.Unlock()
		}
	})
}

// configuredSaveDir 返回用户手动选过的目录；没配置过就是空串。
func configuredSaveDir() string {
	loadSettings()
	settingsMu.Lock()
	defer settingsMu.Unlock()
	return settingsCur.SaveDir
}

func setSaveDir(dir string) error {
	loadSettings()
	settingsMu.Lock()
	settingsCur.SaveDir = dir
	cur := settingsCur
	settingsMu.Unlock()

	return persistSettings(settingsFile(), cur)
}

// persistSettings 把配置写到指定路径（测试里会换成临时文件）。
func persistSettings(p string, s settingsData) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, raw, 0o644)
}

// defaultSaveDir 是没有配置时的默认目录：图片\速写截图。
func defaultSaveDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, "Pictures", "速写截图")
}

// currentSaveDir 是当前生效的保存目录。
func currentSaveDir() string {
	if d := configuredSaveDir(); d != "" {
		return d
	}
	return defaultSaveDir()
}

// saveFilePath 生成这次要写入的文件路径，顺带保证目录存在。
func saveFilePath() string {
	dir := currentSaveDir()
	os.MkdirAll(dir, 0o755)
	return filepath.Join(dir, "SketchShot_"+time.Now().Format("20060102_150405")+".png")
}

// ---------- 设置窗口 ----------

const (
	settingsClassName = "SketchShotSettingsWnd"
	settingsTitle     = "速写截图 · 设置"

	btnPickDir  = 3001
	btnRestore  = 3002
	btnCloseSet = 3003

	wsOverlapped = 0x00000000
	wsCaption    = 0x00C00000
	wsSysMenu    = 0x00080000

	wmCommand  = 0x0111
	wmKeyDownS = 0x0100

	bsPushButton    = 0x00000000
	bsDefPushButton = 0x00000001

	dtLeft      = 0x0000
	dtPathEllip = 0x00002000

	hwndNotTopmost   = ^uintptr(1) // -2
	swpNoSize        = 0x0001
	swpNoMove        = 0x0002
	sigdnFileSysPath = 0x80058000
	fosPickFolders   = 0x00000020
	fosForceFileSys  = 0x00000040
	fosPathMustExist = 0x00000800
	fosNoLink        = 0x10000000
)

type guid struct {
	D1 uint32
	D2 uint16
	D3 uint16
	D4 [8]byte
}

var (
	clsidFileOpenDialog = guid{0xDC1C5A9C, 0xE88A, 0x4DDE, [8]byte{0xA5, 0xA1, 0x60, 0xF8, 0x2A, 0x20, 0xAE, 0xF7}}
	iidIFileOpenDialog  = guid{0xD57C7288, 0xD4AD, 0x4768, [8]byte{0xBE, 0x02, 0x9D, 0x96, 0x95, 0x32, 0xD9, 0x60}}

	settingsClassOnce sync.Once
	settingsClassErr  error
	settingsHInstance uintptr
	settingsOpenFlag  atomic.Bool
	settingsLive      *settingsState
)

type settingsState struct {
	hwnd      uintptr
	fontLabel uintptr
	fontHint  uintptr
	fontPath  uintptr
	fontBtn   uintptr
	scale     float64
	w, h      int
	pathText  string
}

// OpenSettings 在当前线程直接跑设置页（命令行 --settings 用），窗口关掉才返回。
func OpenSettings() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pOleInitialize.Call(0)
	defer pOleUninitialize.Call()
	runSettingsWindow()
}

// openSettings 打开设置页；已经开着就把它提到前面。
func openSettings() {
	if hwnd, _, _ := pFindWindowW.Call(uintptr(unsafe.Pointer(utf16Ptr(settingsClassName))), 0); hwnd != 0 {
		pShowWindow.Call(hwnd, 9) // SW_RESTORE
		pSetForegroundWindow.Call(hwnd)
		return
	}
	if !settingsOpenFlag.CompareAndSwap(false, true) {
		return
	}
	go func() {
		// 设置窗口有自己的消息循环，必须独占一个 OS 线程。
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer settingsOpenFlag.Store(false)
		pOleInitialize.Call(0)
		defer pOleUninitialize.Call()
		runSettingsWindow()
	}()
}

func runSettingsWindow() {
	if err := ensureSettingsClass(); err != nil {
		messageBox("速写截图", "打开设置失败："+err.Error())
		return
	}

	scale := 1.0
	if dpi, _, _ := pGetDpiForSystem.Call(); dpi > 0 {
		scale = float64(dpi) / 96
	}

	st := &settingsState{scale: scale, w: int(520 * scale), h: int(214 * scale), pathText: currentSaveDir()}
	style := uintptr(wsOverlapped | wsCaption | wsSysMenu)

	var wr rect
	wr.Right = int32(st.w)
	wr.Bottom = int32(st.h)
	pAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&wr)), style, 0, 0)
	outerW := int(wr.Right - wr.Left)
	outerH := int(wr.Bottom - wr.Top)

	sw := getSysMetric(0)
	sh := getSysMetric(1)
	x := (sw - outerW) / 2
	y := (sh-outerH)/2 - int(40*scale)
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}

	hwnd, _, err := pCreateWindowExW.Call(0,
		uintptr(unsafe.Pointer(utf16Ptr(settingsClassName))),
		uintptr(unsafe.Pointer(utf16Ptr(settingsTitle))),
		style, int32ToUintptr(x), int32ToUintptr(y),
		int32ToUintptr(outerW), int32ToUintptr(outerH), 0, 0, settingsHInstance, 0)
	if hwnd == 0 {
		messageBox("速写截图", "创建设置窗口失败："+err.Error())
		return
	}
	st.hwnd = hwnd

	st.fontLabel, _, _ = pCreateFontW.Call(uintptr(-int(15*scale)), 0, 0, 0, 600, 0, 0, 0, 1, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(utf16Ptr("Microsoft YaHei UI"))))
	st.fontHint, _, _ = pCreateFontW.Call(uintptr(-int(12*scale)), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(utf16Ptr("Microsoft YaHei UI"))))
	st.fontPath, _, _ = pCreateFontW.Call(uintptr(-int(13*scale)), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(utf16Ptr("Microsoft YaHei UI"))))
	st.fontBtn, _, _ = pCreateFontW.Call(uintptr(-int(13*scale)), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(utf16Ptr("Microsoft YaHei UI"))))

	btnH := int(32 * scale)
	btnY := st.h - int(20*scale) - btnH
	mkButton := func(id uintptr, label string, bx, bw int, def bool) {
		bs := uintptr(bsPushButton)
		if def {
			bs = bsDefPushButton
		}
		bh, _, _ := pCreateWindowExW.Call(0,
			uintptr(unsafe.Pointer(utf16Ptr("BUTTON"))),
			uintptr(unsafe.Pointer(utf16Ptr(label))),
			wsChild|wsVisible|wsTabStop|bs,
			int32ToUintptr(bx), int32ToUintptr(btnY), int32ToUintptr(bw), int32ToUintptr(btnH),
			hwnd, id, settingsHInstance, 0)
		if bh != 0 && st.fontBtn != 0 {
			pSendMessageW.Call(bh, wmSetFont, st.fontBtn, 1)
		}
	}
	mkButton(btnPickDir, "选择目录…", int(20*scale), int(116*scale), false)
	mkButton(btnRestore, "恢复默认", int(144*scale), int(104*scale), false)
	mkButton(btnCloseSet, "关闭", st.w-int(20*scale)-int(84*scale), int(84*scale), true)

	settingsLive = st
	pShowWindow.Call(hwnd, 5) // SW_SHOW
	// 后台进程直接 SetForegroundWindow 会被系统拦下，窗口会开在别的窗口后面。
	// 先用「置顶→取消置顶」把它抬到普通窗口最上层，再尝试给焦点。
	pSetWindowPos.Call(hwnd, hwndTopmost, 0, 0, 0, 0, swpNoActivate|swpNoMove|swpNoSize)
	pSetWindowPos.Call(hwnd, hwndNotTopmost, 0, 0, 0, 0, swpNoActivate|swpNoMove|swpNoSize)
	pSetForegroundWindow.Call(hwnd)
	pInvalidateRect.Call(hwnd, 0, 0)

	var m msg
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			settingsLive = nil
			return
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func ensureSettingsClass() error {
	settingsClassOnce.Do(func() {
		hinst, _, _ := pGetModuleHandleW.Call(0)
		settingsHInstance = hinst
		cursor, _, _ := pLoadCursorW.Call(0, idcArrow)
		wc := wndClassEx{
			CbSize:        wndClassExSize,
			LpfnWndProc:   syscall.NewCallback(settingsProc),
			HInstance:     hinst,
			HCursor:       cursor,
			LpszClassName: utf16Ptr(settingsClassName),
		}
		if r, _, err := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
			if e, ok := err.(syscall.Errno); !ok || e != errClassAlreadyExists {
				settingsClassErr = err
			}
		}
	})
	return settingsClassErr
}

func settingsProc(hwnd, message, wParam, lParam uintptr) uintptr {
	st := settingsLive
	switch message {
	case wmEraseBkgnd:
		return 1

	case wmPaint:
		if st == nil {
			break
		}
		paintSettings(st)
		return 0

	case wmCommand:
		id := int(wParam & 0xFFFF)
		switch id {
		case btnPickDir:
			if dir, err := pickFolder(hwnd); err != nil {
				messageBox("速写截图", "选择目录失败："+err.Error())
			} else if dir != "" {
				if err := setSaveDir(dir); err != nil {
					messageBox("速写截图", "保存设置失败："+err.Error())
				}
				st.pathText = dir
				pInvalidateRect.Call(hwnd, 0, 0)
			}
		case btnRestore:
			if err := setSaveDir(""); err != nil {
				messageBox("速写截图", "保存设置失败："+err.Error())
			}
			st.pathText = defaultSaveDir()
			pInvalidateRect.Call(hwnd, 0, 0)
		case btnCloseSet:
			pDestroyWindow.Call(hwnd)
		}
		return 0

	case wmKeyDownS:
		if wParam == 0x1B { // VK_ESCAPE
			pDestroyWindow.Call(hwnd)
			return 0
		}

	case 0x0010: // WM_CLOSE
		pDestroyWindow.Call(hwnd)
		return 0

	case 0x0002: // WM_DESTROY
		if st != nil {
			pDeleteObject.Call(st.fontLabel)
			pDeleteObject.Call(st.fontHint)
			pDeleteObject.Call(st.fontPath)
			pDeleteObject.Call(st.fontBtn)
		}
		settingsLive = nil
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, message, wParam, lParam)
	return r
}

func paintSettings(st *settingsState) {
	var ps paintStruct
	hdc, _, _ := pBeginPaint.Call(st.hwnd, uintptr(unsafe.Pointer(&ps)))
	if hdc == 0 {
		return
	}
	defer pEndPaint.Call(st.hwnd, uintptr(unsafe.Pointer(&ps)))

	var rc rect
	pGetClientRect.Call(st.hwnd, uintptr(unsafe.Pointer(&rc)))
	w := int(rc.Right)
	s := st.scale

	bg, _, _ := pCreateSolidBrush.Call(mkColor(255, 255, 255))
	pFillRect.Call(hdc, uintptr(unsafe.Pointer(&rc)), bg)
	pDeleteObject.Call(bg)

	pSetBkMode.Call(hdc, 1) // TRANSPARENT

	// 标题
	pSetTextColor.Call(hdc, mkColor(31, 34, 38))
	old, _, _ := pSelectObject.Call(hdc, st.fontLabel)
	r1 := rect{int32(20 * s), int32(16 * s), int32(w - 20), int32((16 + 22) * s)}
	pDrawTextW.Call(hdc, uintptr(unsafe.Pointer(utf16Ptr("截图保存目录"))), ^uintptr(0),
		uintptr(unsafe.Pointer(&r1)), dtLeft|dtVCenter|dtSingleLine)

	// 说明
	pSetTextColor.Call(hdc, mkColor(107, 114, 128))
	pSelectObject.Call(hdc, st.fontHint)
	r2 := rect{int32(20 * s), int32(40 * s), int32(w - 20), int32((40 + 18) * s)}
	pDrawTextW.Call(hdc, uintptr(unsafe.Pointer(utf16Ptr("回车或 Ctrl+S 保存的 PNG 都会写进这个目录，不存在时自动创建。"))), ^uintptr(0),
		uintptr(unsafe.Pointer(&r2)), dtLeft|dtVCenter|dtSingleLine)

	// 路径框
	bx0, by0 := int32(20*s), int32(66*s)
	bx1, by1 := int32(w-int(20*s)), int32(66*s)+int32(36*s)
	box := rect{bx0, by0, bx1, by1}
	boxBg, _, _ := pCreateSolidBrush.Call(mkColor(245, 246, 248))
	pFillRect.Call(hdc, uintptr(unsafe.Pointer(&box)), boxBg)
	pDeleteObject.Call(boxBg)
	border, _, _ := pCreateSolidBrush.Call(mkColor(201, 203, 209))
	for _, r := range []rect{
		{bx0, by0, bx1, by0 + 1}, {bx0, by1 - 1, bx1, by1},
		{bx0, by0, bx0 + 1, by1}, {bx1 - 1, by0, bx1, by1},
	} {
		pFillRect.Call(hdc, uintptr(unsafe.Pointer(&r)), border)
	}
	pDeleteObject.Call(border)

	pSelectObject.Call(hdc, st.fontPath)
	pSetTextColor.Call(hdc, mkColor(31, 34, 38))
	tr := rect{bx0 + int32(12*s), by0, bx1 - int32(12*s), by1}
	pDrawTextW.Call(hdc, uintptr(unsafe.Pointer(utf16Ptr(st.pathText))), ^uintptr(0),
		uintptr(unsafe.Pointer(&tr)), dtLeft|dtVCenter|dtSingleLine|dtPathEllip)
	pSelectObject.Call(hdc, old)
}

// ---------- 选择目录对话框 ----------

func comCall(obj uintptr, index int, args ...uintptr) uintptr {
	vt := *(*uintptr)(unsafe.Pointer(obj))
	fn := *(*uintptr)(unsafe.Pointer(vt + uintptr(index)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{obj}, args...)...)
	return r
}

// pickFolder 弹系统「选择文件夹」对话框；用户取消时返回空串。
func pickFolder(owner uintptr) (string, error) {
	var dlg uintptr
	hr, _, _ := pCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidFileOpenDialog)), 0, 1,
		uintptr(unsafe.Pointer(&iidIFileOpenDialog)), uintptr(unsafe.Pointer(&dlg)))
	if int32(hr) < 0 || dlg == 0 {
		// 老系统没有 IFileOpenDialog，退回 SHBrowseForFolder
		return pickFolderLegacy(owner)
	}
	defer comCall(dlg, 2) // Release

	comCall(dlg, 9, uintptr(fosPickFolders|fosForceFileSys|fosPathMustExist|fosNoLink)) // SetOptions
	comCall(dlg, 17, uintptr(unsafe.Pointer(utf16Ptr("选择截图保存目录"))))                     // SetTitle

	hr = comCall(dlg, 3, owner) // Show
	if int32(hr) != 0 {
		return "", nil // 0x800704C7 = 用户取消
	}
	var item uintptr
	hr = comCall(dlg, 20, uintptr(unsafe.Pointer(&item))) // GetResult
	if int32(hr) < 0 || item == 0 {
		return "", errors.New("没有取到所选目录")
	}
	defer comCall(item, 2)

	var name *uint16
	hr = comCall(item, 5, uintptr(sigdnFileSysPath), uintptr(unsafe.Pointer(&name))) // GetDisplayName
	if int32(hr) < 0 || name == nil {
		return "", errors.New("没有取到所选目录的路径")
	}
	defer pCoTaskMemFree.Call(uintptr(unsafe.Pointer(name)))
	return utf16PtrToString(name), nil
}

type browseInfoW struct {
	Owner       uintptr
	Root        uintptr
	DisplayName *uint16
	Title       *uint16
	Flags       uint32
	Callback    uintptr
	Image       int32
}

func pickFolderLegacy(owner uintptr) (string, error) {
	const bifReturnOnlyFSDirs = 0x0001
	const bifNewDialogStyle = 0x0040
	bi := browseInfoW{Owner: owner, Title: utf16Ptr("选择截图保存目录"), Flags: bifReturnOnlyFSDirs | bifNewDialogStyle}
	pidl, _, _ := pSHBrowseForFolderW.Call(uintptr(unsafe.Pointer(&bi)))
	if pidl == 0 {
		return "", nil
	}
	defer pCoTaskMemFree.Call(pidl)
	buf := make([]uint16, 512)
	if ok, _, _ := pSHGetPathFromIDListW.Call(pidl, uintptr(unsafe.Pointer(&buf[0]))); ok == 0 {
		return "", errors.New("没有取到所选目录的路径")
	}
	return utf16ToString(buf), nil
}

func utf16PtrToString(p *uint16) string {
	if p == nil {
		return ""
	}
	var n int
	for ptr := unsafe.Pointer(p); *(*uint16)(ptr) != 0; ptr = unsafe.Pointer(uintptr(ptr) + 2) {
		n++
		if n > 4096 {
			break
		}
	}
	return syscall.UTF16ToString(unsafe.Slice(p, n))
}
