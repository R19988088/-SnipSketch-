package winui

// 设置页：目前只有一项——截图保存目录。
// 配置写在 %APPDATA%\SketchShot\settings.json，回车 / Ctrl+S 都按它落盘。

import (
	"encoding/json"
	"errors"
	"math"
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
	// 画笔默认值：普通画笔（width）与混合画笔（mix*）各一份，设置页里分开摆。
	Width       *float64 `json:"width,omitempty"`
	MixWidth    *float64 `json:"mixWidth,omitempty"`
	MixBlend    *float64 `json:"mixBlend,omitempty"`
	MixDilution *float64 `json:"mixDilution,omitempty"`
	MixPersist  *float64 `json:"mixPersist,omitempty"`
	// BrushTip 是基础画笔的笔头形状：0 圆形 / 1 三角。
	BrushTip *float64 `json:"brushTip,omitempty"`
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

// persistSettings 把 save_dir 写回指定路径（测试里会换成临时文件）。
// 只合并这一个键：同一个文件里还有画笔参数（app 包写），整份覆盖会把它们抹掉。
func persistSettings(p string, s settingsData) error {
	if err := patchSettingsFile(p, map[string]any{"save_dir": s.SaveDir}); err != nil {
		return err
	}
	if s.Width != nil || s.MixWidth != nil || s.MixBlend != nil || s.MixDilution != nil || s.MixPersist != nil || s.BrushTip != nil {
		patch := map[string]any{}
		if s.Width != nil {
			patch["width"] = *s.Width
		}
		if s.MixWidth != nil {
			patch["mixWidth"] = *s.MixWidth
		}
		if s.MixBlend != nil {
			patch["mixBlend"] = *s.MixBlend
		}
		if s.MixDilution != nil {
			patch["mixDilution"] = *s.MixDilution
		}
		if s.MixPersist != nil {
			patch["mixPersist"] = *s.MixPersist
		}
		if s.BrushTip != nil {
			patch["brushTip"] = *s.BrushTip
		}
		return patchSettingsFile(p, patch)
	}
	return nil
}

// patchSettingsFile 把若干字段合并进 settings.json，保留文件里其它字段。
func patchSettingsFile(p string, patch map[string]any) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	cur := map[string]json.RawMessage{}
	if raw, err := os.ReadFile(p); err == nil {
		_ = json.Unmarshal(raw, &cur)
	}
	if cur == nil {
		cur = map[string]json.RawMessage{}
	}
	for k, v := range patch {
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		cur[k] = b
	}
	raw, err := json.MarshalIndent(cur, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, raw, 0o644)
}

// readSettingsNow 强制重读一遍配置。设置页每次打开都读最新的，
// 否则进程里缓存的 settingsCur 会让刚在工具条改过的笔宽显示成旧值。
func readSettingsNow() settingsData {
	var s settingsData
	raw, err := os.ReadFile(settingsFile())
	if err != nil {
		return s
	}
	_ = json.Unmarshal(raw, &s)
	settingsMu.Lock()
	settingsCur = s
	settingsMu.Unlock()
	return s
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
	dtRight     = 0x0002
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
	// 画笔两组滑块：普通画笔（大小）与混合画笔（大小/混色/稀释/持久）。
	rows          []settingsRow
	dragRow       int
	lastPatchSave bool
	// tip 是基础画笔的笔头形状：0 圆形 / 1 三角（设置页顶部的两个小按钮）。
	tip int
}

// settingsRow 是设置页里一行手绘滑块。key 是写进 settings.json 的字段名；
// pct 为真时界面上按百分比显示，落盘仍是 0..1。
type settingsRow struct {
	Label  string
	Key    string
	Pct    bool
	Min    float64
	Max    float64
	Val    float64
	Y      int
	X0, X1 int
	H      int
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

	st := &settingsState{scale: scale, w: int(520 * scale), h: int(458 * scale), pathText: currentSaveDir()}
	st.rows = buildBrushRows(st)
	st.tip = 0
	if v := readSettingsNow().BrushTip; v != nil {
		if t := int(*v + 0.5); t == 1 {
			st.tip = 1
		}
	}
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

	case 0x0201: // WM_LBUTTONDOWN：笔头小按钮或滑块行
		if st != nil {
			x, y := lparamXY(lParam)
			for i := 0; i < 2; i++ {
				x0, cy, x1, h := tipChipBox(st, i)
				if x >= x0 && x <= x1 && y >= cy && y <= cy+h {
					if st.tip != i {
						st.tip = i
						pInvalidateRect.Call(hwnd, 0, 0)
						if err := patchSettingsFile(settingsFile(), map[string]any{"brushTip": i}); err != nil {
							messageBox("速写截图", "保存画笔设置失败："+err.Error())
						}
					}
					return 0
				}
			}
			for i := range st.rows {
				r := &st.rows[i]
				pad := int(7 * st.scale)
				if y >= r.Y-pad && y <= r.Y+r.H+pad {
					st.dragRow = i
					pSetCapture.Call(hwnd)
					settingsRowFromX(st, i, x)
					break
				}
			}
		}
		return 0

	case 0x0200: // WM_MOUSEMOVE：按住左键才跟手
		if st != nil && st.dragRow >= 0 && wParam&1 != 0 {
			x, _ := lparamXY(lParam)
			settingsRowFromX(st, st.dragRow, x)
		}
		return 0

	case 0x0202: // WM_LBUTTONUP：松手才落盘，拖动过程不写文件
		if st != nil && st.dragRow >= 0 {
			st.dragRow = -1
			pReleaseCapture.Call()
			settingsSaveBrush(st)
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

// lparamXY 把鼠标消息里的 lParam 拆成客户区坐标（低 16 位 x、高 16 位 y，有符号）。
func lparamXY(l uintptr) (int, int) {
	x := int(int16(uint16(l & 0xFFFF)))
	y := int(int16(uint16((l >> 16) & 0xFFFF)))
	return x, y
}

// buildBrushRows 按配置生成两组滑块：普通画笔一组、混合画笔四行。
// 位置按 DPI 缩放算好，鼠标命中和绘制共用同一份矩形，改布局只改这里。
func buildBrushRows(st *settingsState) []settingsRow {
	s := st.scale
	cfg := readSettingsNow()
	num := func(p *float64, def, lo, hi float64) float64 {
		if p != nil && *p >= lo && *p <= hi {
			return *p
		}
		return def
	}
	x0 := int(96 * s)
	x1 := st.w - int(92*s)
	h := int(26 * s)
	row := func(y float64, label, key string, pct bool, min, max, val float64) settingsRow {
		return settingsRow{Label: label, Key: key, Pct: pct, Min: min, Max: max, Val: val,
			Y: int(y * s), X0: x0, X1: x1, H: h}
	}
	return []settingsRow{
		row(160, "大小", "width", false, 1, 500, num(cfg.Width, 4, 1, 500)),
		row(266, "大小", "mixWidth", false, 1, 500, num(cfg.MixWidth, 16, 1, 500)),
		row(298, "混色", "mixBlend", true, 0, 1, num(cfg.MixBlend, 0.6, 0, 1)),
		row(330, "稀释", "mixDilution", true, 0, 1, num(cfg.MixDilution, 0, 0, 1)),
		row(362, "持久", "mixPersist", true, 0, 1, num(cfg.MixPersist, 0.5, 0, 1)),
	}
}

// tipChipBox 是笔头两个小按钮的矩形（0 圆形 / 1 三角），绘制和点击命中共用。
func tipChipBox(st *settingsState, i int) (x0, y, x1, h int) {
	s := st.scale
	x0 = int(96*s) + i*int(100*s)
	y = int(192 * s)
	x1 = x0 + int(92*s)
	h = int(26 * s)
	return
}

// settingsRowFromX 按滑块轨道上的横坐标更新某一行取值（整数像素 / 整数百分比）。
func settingsRowFromX(st *settingsState, i, x int) {
	if i < 0 || i >= len(st.rows) {
		return
	}
	r := &st.rows[i]
	frac := 0.0
	if r.X1 > r.X0 {
		frac = float64(x-r.X0) / float64(r.X1-r.X0)
	}
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	v := r.Min + frac*(r.Max-r.Min)
	if r.Pct {
		v = math.Round(v*100) / 100
	} else {
		v = math.Round(v)
	}
	if v != r.Val {
		r.Val = v
		pInvalidateRect.Call(st.hwnd, 0, 0)
	}
}

// settingsSaveBrush 把两组滑块写回 settings.json（只合并这几个键）。
func settingsSaveBrush(st *settingsState) {
	patch := map[string]any{}
	for _, r := range st.rows {
		v := r.Val
		if r.Pct {
			v = v // 已按 0.01 步进取整，直接落 0..1
		}
		patch[r.Key] = v
	}
	if err := patchSettingsFile(settingsFile(), patch); err != nil {
		messageBox("速写截图", "保存画笔设置失败："+err.Error())
	}
	readSettingsNow()
}

// drawBrushSections 画"画笔"区块：分节标题 + 两组滑块 + 数值。
func drawBrushSections(hdc uintptr, st *settingsState, w int) {
	s := st.scale
	accent := mkColor(40, 124, 255)
	label := mkColor(31, 34, 38)
	muted := mkColor(107, 114, 128)
	trackBg := mkColor(224, 226, 231)

	text := func(str string, x, y, right int, color uintptr, font uintptr, dt uintptr) {
		pSetTextColor.Call(hdc, color)
		pSelectObject.Call(hdc, font)
		r := rect{int32(x), int32(y), int32(right), int32(y) + int32(22*s)}
		pDrawTextW.Call(hdc, uintptr(unsafe.Pointer(utf16Ptr(str))), ^uintptr(0),
			uintptr(unsafe.Pointer(&r)), dtLeft|dtVCenter|dtSingleLine|dt)
	}

	// 区块标题
	text("画笔", int(24*s), int(118*s), w, label, st.fontLabel, 0)
	text("普通画笔", int(24*s), int(142*s), w, muted, st.fontHint, 0)
	text("混合画笔", int(24*s), int(226*s), w, label, st.fontLabel, 0)
	text("混色 / 稀释 / 持久 只影响混合画笔。",
		int(24*s), int(242*s), w, muted, st.fontHint, 0)

	// 笔头形状：两个小按钮，选中填色。
	text("笔头", int(24*s), int(192*s), w, muted, st.fontHint, 0)
	for i, name := range []string{"圆形", "三角"} {
		x0, y, x1, h := tipChipBox(st, i)
		c := rect{int32(x0), int32(y), int32(x1), int32(y + h)}
		if st.tip == i {
			fb, _, _ := pCreateSolidBrush.Call(accent)
			pFillRect.Call(hdc, uintptr(unsafe.Pointer(&c)), fb)
			pDeleteObject.Call(fb)
			ch := rect{int32(x0), int32(y), int32(x1), int32(y + h)}
			pSetTextColor.Call(hdc, mkColor(255, 255, 255))
			pSelectObject.Call(hdc, st.fontHint)
			pDrawTextW.Call(hdc, uintptr(unsafe.Pointer(utf16Ptr(name))), ^uintptr(0),
				uintptr(unsafe.Pointer(&ch)), dtCenter|dtVCenter|dtSingleLine)
		} else {
			fb, _, _ := pCreateSolidBrush.Call(mkColor(238, 240, 243))
			pFillRect.Call(hdc, uintptr(unsafe.Pointer(&c)), fb)
			pDeleteObject.Call(fb)
			ch := rect{int32(x0), int32(y), int32(x1), int32(y + h)}
			pSetTextColor.Call(hdc, mkColor(31, 34, 38))
			pSelectObject.Call(hdc, st.fontHint)
			pDrawTextW.Call(hdc, uintptr(unsafe.Pointer(utf16Ptr(name))), ^uintptr(0),
				uintptr(unsafe.Pointer(&ch)), dtCenter|dtVCenter|dtSingleLine)
		}
	}

	bg, _, _ := pCreateSolidBrush.Call(trackBg)
	for _, r := range st.rows {
		// 轨道
		ty := r.Y + r.H/2 - int(2*s)
		track := rect{int32(r.X0), int32(ty), int32(r.X1), int32(ty + int(4*s))}
		pFillRect.Call(hdc, uintptr(unsafe.Pointer(&track)), bg)
		// 已填充部分
		frac := (r.Val - r.Min) / (r.Max - r.Min)
		if frac > 1 {
			frac = 1
		}
		if frac < 0 {
			frac = 0
		}
		ac, _, _ := pCreateSolidBrush.Call(accent)
		kx := kx0(r, frac, s)
		fill := rect{int32(r.X0), int32(ty), int32(kx), int32(ty + int(4*s))}
		pFillRect.Call(hdc, uintptr(unsafe.Pointer(&fill)), ac)
		// 圆钮
		cy := r.Y + r.H/2
		rad := int(8 * s)
		pen, _, _ := pCreatePen.Call(0, 1, accent)
		oldPen, _, _ := pSelectObject.Call(hdc, pen)
		oldBr, _, _ := pSelectObject.Call(hdc, ac)
		pEllipse.Call(hdc, uintptr(int32(kx-rad)), uintptr(int32(cy-rad)),
			uintptr(int32(kx+rad)), uintptr(int32(cy+rad)))
		pSelectObject.Call(hdc, oldPen)
		pSelectObject.Call(hdc, oldBr)
		pDeleteObject.Call(pen)
		pDeleteObject.Call(ac)
		// 标签在轨道左侧
		text(r.Label, int(24*s), r.Y-int(3*s), r.X0-int(8*s), muted, st.fontHint, 0)
		// 数值
		val := formatRowValue(r)
		text(val, r.X1+int(10*s), r.Y-int(3*s), w-int(24*s), accent, st.fontHint, dtRight)
	}
	pDeleteObject.Call(bg)
}

func kx0(r settingsRow, frac float64, s float64) int {
	return int(float64(r.X0) + float64(r.X1-r.X0)*frac)
}

func formatRowValue(r settingsRow) string {
	if r.Pct {
		return itoaInt(int(r.Val*100+0.5)) + "%"
	}
	return itoaInt(int(r.Val+0.5)) + " px"
}

func itoaInt(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var b [12]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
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

	// 分割线 + 画笔区块
	line, _, _ := pCreateSolidBrush.Call(mkColor(232, 234, 238))
	div := rect{int32(24 * s), int32(108 * s), int32(w - int(24*s)), int32(108*s) + int32(s)}
	pFillRect.Call(hdc, uintptr(unsafe.Pointer(&div)), line)
	pDeleteObject.Call(line)
	drawBrushSections(hdc, st, w)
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
