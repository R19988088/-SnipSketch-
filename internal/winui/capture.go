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

// captureFallbackUsed 记录本次抓屏是否因为 CAPTUREBLT 黑帧而回退到普通 BitBlt。
// 远端/虚拟显示驱动上 CAPTUREBLT 有时会返回全黑，普通 BitBlt 仍能拿到桌面。
var captureFallbackUsed bool

// CaptureScreen 用 BitBlt 抓取整个虚拟桌面。CAPTUREBLT 让分层窗口（含贴图）也进画面。
func CaptureScreen() (*core.Image, int, int, error) {
	captureFallbackUsed = false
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
		// 有些远端/虚拟显示驱动不接受 CAPTUREBLT，先退回普通 BitBlt 再判定失败。
		r1, _, err = pBitBlt.Call(memDC, 0, 0, uintptr(vw), uintptr(vh),
			screenDC, uintptr(int32ToUintptr(vx)), uintptr(int32ToUintptr(vy)), srcCopy)
		if r1 == 0 {
			return nil, 0, 0, fmt.Errorf("BitBlt 失败: %v", err)
		}
		captureFallbackUsed = true
	}

	im := imageFromBits(bits, vw, vh)
	if imageMostlyBlack(im) {
		// CAPTUREBLT 在部分 Wacom/远端显示链上会成功返回但内容全黑。
		// 普通 BitBlt 不走分层窗口捕获，通常能拿到真实桌面。
		r2, _, _ := pBitBlt.Call(memDC, 0, 0, uintptr(vw), uintptr(vh),
			screenDC, uintptr(int32ToUintptr(vx)), uintptr(int32ToUintptr(vy)), srcCopy)
		if r2 != 0 {
			im = imageFromBits(bits, vw, vh)
			captureFallbackUsed = true
		}
	}
	return im, vx, vy, nil
}

func imageFromBits(bits unsafe.Pointer, w, h int) *core.Image {
	im := core.NewImage(w, h)
	n := w * h
	if n <= 0 || bits == nil {
		return im
	}
	src := unsafe.Slice((*uint32)(bits), n)
	for i := 0; i < n; i++ {
		im.Pix[i] = src[i] | 0xFF000000
	}
	return im
}

// imageMostlyBlack 抽样判断整张图是否几乎全黑；只用于决定要不要重试抓屏，
// 不参与最终图像内容，暗色桌面最多多一次普通 BitBlt。
func imageMostlyBlack(im *core.Image) bool {
	if im == nil || len(im.Pix) == 0 {
		return true
	}
	step := len(im.Pix) / 4096
	if step < 1 {
		step = 1
	}
	samples, black := 0, 0
	for i := 0; i < len(im.Pix); i += step {
		p := im.Pix[i]
		r := (p >> 16) & 0xFF
		g := (p >> 8) & 0xFF
		b := p & 0xFF
		if r < 12 && g < 12 && b < 12 {
			black++
		}
		samples++
	}
	return samples > 0 && black*100 >= samples*95
}

func int32ToUintptr(v int) uintptr {
	if v < 0 {
		return uintptr(^uintptr(0) - uintptr(-v) + 1)
	}
	return uintptr(v)
}
