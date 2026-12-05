package winui

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"time"
	"unsafe"
)

// 剪贴板写入分两步，目标是"按下回车后立刻能粘贴"：
//   1. SetClipboardDIB 只写 CF_DIB —— Windows 原生位图，所有能粘贴图片的应用都认，
//      4K 图编码约 30ms，回车提交时先把它放进去；
//   2. AppendClipboardPNG 在后台把 PNG 补进同一个剪贴板，现代应用会优先读它。
//      补之前先确认剪贴板还归本次截图所有（靠私有格式标记），绝不覆盖别人刚复制的内容。
//
// CF_DIB 的行序：BITMAPINFOHEADER 是正高度，表示像素自底向上存放。
// 之前按自顶向下的行序写，读到这个 DIB 的应用（Office / 画图等）粘贴出来就是上下颠倒的。

const clipOwnerFormatName = "SketchShot.ClipboardOwner"

// EncodePNG 用最快的无损档编码。截图是屏幕内容，BestSpeed 已经足够小，
// 换来的是后台提交更快返回，不会让用户等压缩。
func EncodePNG(img *image.RGBA) ([]byte, error) {
	var buf bytes.Buffer
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	if w > 0 && h > 0 {
		buf.Grow(w * h / 4)
	}
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// CopyImageToClipboard 以 PNG + CF_DIB 两种格式写入剪贴板（同步，供需要立刻完成的调用方使用）。
func CopyImageToClipboard(img *image.RGBA) error {
	data, err := EncodePNG(img)
	if err != nil {
		return err
	}
	return CopyPNGToClipboard(data, img)
}

// CopyPNGToClipboard 用已经编码好的 PNG 和图像一起写剪贴板，避免重复压缩。
func CopyPNGToClipboard(pngData []byte, img *image.RGBA) error {
	dib := encodeDIB(img)
	if err := openClipboard(); err != nil {
		return err
	}
	defer pCloseClipboard.Call()
	pEmptyClipboard.Call()

	if pngFmt := pngClipboardFormat(); pngFmt != 0 {
		if err := setClipboardBytes(pngFmt, pngData); err != nil {
			return err
		}
	}
	return setClipboardBytes(cfDIB, dib)
}

// SetClipboardDIB 只写 CF_DIB，并把这次内容标记成"本程序刚写的剪贴板"。
func SetClipboardDIB(img *image.RGBA) error {
	dib := encodeDIB(img)
	if err := openClipboard(); err != nil {
		return err
	}
	defer pCloseClipboard.Call()
	pEmptyClipboard.Call()

	// 标记只是用来判断剪贴板是否还归本次截图，内容本身没有意义。
	if ownerFmt := ownerClipboardFormat(); ownerFmt != 0 {
		setClipboardBytes(ownerFmt, []byte("sketchshot"))
	}
	return setClipboardBytes(cfDIB, dib)
}

// AppendClipboardPNG 在后台给本次截图补上 PNG 格式。
// 若这期间别的程序复制过东西（标记被清掉），直接放弃，绝不动别人的剪贴板。
func AppendClipboardPNG(data []byte) bool {
	ownerFmt := ownerClipboardFormat()
	if ownerFmt == 0 {
		return false
	}
	if r, _, _ := pIsClipboardFormatAvailable.Call(ownerFmt); r == 0 {
		return false
	}
	if err := openClipboard(); err != nil {
		return false
	}
	defer pCloseClipboard.Call()
	// 打开后再确认一次：等锁期间别人可能刚好清空过剪贴板。
	if r, _, _ := pIsClipboardFormatAvailable.Call(ownerFmt); r == 0 {
		return false
	}
	pngFmt := pngClipboardFormat()
	if pngFmt == 0 {
		return false
	}
	return setClipboardBytes(pngFmt, data) == nil
}

func pngClipboardFormat() uintptr {
	f, _, _ := pRegisterClipboardFormatW.Call(uintptr(unsafe.Pointer(utf16Ptr("PNG"))))
	return f
}

func ownerClipboardFormat() uintptr {
	f, _, _ := pRegisterClipboardFormatW.Call(uintptr(unsafe.Pointer(utf16Ptr(clipOwnerFormatName))))
	return f
}

// openClipboard 带短重试：另一个程序可能正拿着剪贴板做粘贴，等几十毫秒通常就能拿到。
func openClipboard() error {
	var lastErr error
	for i := 0; i < 6; i++ {
		r, _, err := pOpenClipboard.Call(0)
		if r != 0 {
			return nil
		}
		lastErr = err
		time.Sleep(12 * time.Millisecond)
	}
	return fmt.Errorf("打开剪贴板失败: %v", lastErr)
}

func setClipboardBytes(format uintptr, data []byte) error {
	n := len(data)
	if n == 0 {
		n = 1
	}
	h, _, _ := pGlobalAlloc.Call(gmemMoveable, uintptr(n))
	if h == 0 {
		return fmt.Errorf("GlobalAlloc 失败")
	}
	ptr, _, _ := pGlobalLock.Call(h)
	if ptr == 0 {
		pGlobalFree.Call(h)
		return fmt.Errorf("GlobalLock 失败")
	}
	if len(data) > 0 {
		dst := unsafe.Slice((*byte)(unsafe.Pointer(ptr)), len(data))
		copy(dst, data)
	}
	pGlobalUnlock.Call(h)
	if r, _, err := pSetClipboardData.Call(format, h); r == 0 {
		pGlobalFree.Call(h)
		return fmt.Errorf("SetClipboardData 失败: %v", err)
	}
	// 成功后句柄归系统所有，不能释放
	return nil
}

// encodeDIB 生成 CF_DIB：40 字节信息头 + 自底向上的 32bpp BGRA 像素。
func encodeDIB(img *image.RGBA) []byte {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	stride := w * 4
	out := make([]byte, 40+stride*h)

	put32 := func(off int, v uint32) {
		out[off] = byte(v)
		out[off+1] = byte(v >> 8)
		out[off+2] = byte(v >> 16)
		out[off+3] = byte(v >> 24)
	}
	// BITMAPINFOHEADER：正高度 = 自底向上，和下面写行的顺序一致
	put32(0, 40)
	put32(4, uint32(w))
	put32(8, uint32(h))
	out[12] = 1 // planes
	out[13] = 0
	out[14] = 32 // bitcount
	put32(16, 0) // BI_RGB
	put32(20, uint32(stride*h))
	put32(24, 2835) // 72 DPI
	put32(28, 2835)
	put32(32, 0)
	put32(36, 0)

	if w <= 0 || h <= 0 {
		return out
	}
	dst := unsafe.Slice((*uint32)(unsafe.Pointer(&out[40])), w*h)
	for y := 0; y < h; y++ {
		src := img.Pix[img.PixOffset(b.Min.X, b.Min.Y+y):]
		row := dst[(h-1-y)*w:] // 第 0 行写到底部
		for x := 0; x < w; x++ {
			i := x << 2
			// BGRA 小端 32 位 = A<<24 | R<<16 | G<<8 | B
			row[x] = 0xFF000000 | uint32(src[i])<<16 | uint32(src[i+1])<<8 | uint32(src[i+2])
		}
	}
	return out
}
