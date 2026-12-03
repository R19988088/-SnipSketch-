package winui

import (
	"fmt"
	"unsafe"

	"sketchshot/internal/core"
)

// VirtualScreen 返回虚拟桌面的原点与尺寸（物理像素）。
func VirtualScreen() (x, y, w, h int) {
	vx, _, _ := pGetSystemMetrics.Call(smXVirtualScreen)
	vy, _, _ := pGetSystemMetrics.Call(smYVirtualScreen)
	vw, _, _ := pGetSystemMetrics.Call(smCXVirtualScreen)
	vh, _, _ := pGetSystemMetrics.Call(smCYVirtualScreen)
	return int(int32(vx)), int(int32(vy)), int(int32(vw)), int(int32(vh))
}

// SystemDPI 返回主屏 DPI（96 为 100%）。
func SystemDPI() float64 {
	if err := pGetDpiForSystem.Find(); err == nil {
		v, _, _ := pGetDpiForSystem.Call()
		if int(v) > 0 {
			return float64(v)
		}
	}
	return 96
}

// CaptureScreen 用 BitBlt 抓取整个虚拟桌面。CAPTUREBLT 让分层窗口（含贴图）也进画面。
func CaptureScreen() (*core.Image, int, int, error) {
	vx, vy, vw, vh := VirtualScreen()
	if vw <= 0 || vh <= 0 {
		return nil, 0, 0, fmt.Errorf("虚拟桌面尺寸为 0")
	}
	screenDC, _, _ := pGetDC.Call(0)
	if screenDC == 0 {
		return nil, 0, 0, fmt.Errorf("GetDC 失败")
	}
	defer pReleaseDC.Call(0, screenDC)

	memDC, _, _ := pCreateCompatibleDC.Call(screenDC)
	if memDC == 0 {
		return nil, 0, 0, fmt.Errorf("CreateCompatibleDC 失败")
	}
	defer pDeleteDC.Call(memDC)

	bi := bitmapInfo{}
	bi.Header.BiSize = 40
	bi.Header.BiWidth = int32(vw)
	bi.Header.BiHeight = -int32(vh) // top-down，行序与 Go 一致
	bi.Header.BiPlanes = 1
	bi.Header.BiBitCount = 32
	bi.Header.BiCompression = biRGB

	var bits unsafe.Pointer
	hbm, _, _ := pCreateDIBSection.Call(memDC, uintptr(unsafe.Pointer(&bi)), dibRGBColors,
		uintptr(unsafe.Pointer(&bits)), 0, 0)
	if hbm == 0 || bits == nil {
		return nil, 0, 0, fmt.Errorf("CreateDIBSection 失败")
	}
	defer pDeleteObject.Call(hbm)

	old, _, _ := pSelectObject.Call(memDC, hbm)
	defer pSelectObject.Call(memDC, old)

	r1, _, err := pBitBlt.Call(memDC, 0, 0, uintptr(vw), uintptr(vh),
		screenDC, uintptr(int32ToUintptr(vx)), uintptr(int32ToUintptr(vy)), srcCopy|captureBlt)
	if r1 == 0 {
		return nil, 0, 0, fmt.Errorf("BitBlt 失败: %v", err)
	}

	im := core.NewImage(vw, vh)
	n := vw * vh
	src := unsafe.Slice((*uint32)(bits), n)
	for i := 0; i < n; i++ {
		im.Pix[i] = src[i] | 0xFF000000
	}
	return im, vx, vy, nil
}

func int32ToUintptr(v int) uintptr {
	if v < 0 {
		return uintptr(^uintptr(0) - uintptr(-v) + 1)
	}
	return uintptr(v)
}
