package winui

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"unsafe"
)

// CopyImageToClipboard 以 PNG + CF_DIB 两种格式写入剪贴板：
// PNG 保留最高的兼容性（现代应用优先读它），CF_DIB 保证旧软件与 Office 也能粘贴。
func CopyImageToClipboard(img *image.RGBA) error {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return err
	}
	pngData := buf.Bytes()
	dib := encodeDIB(img)

	r1, _, err := pOpenClipboard.Call(0)
	if r1 == 0 {
		return fmt.Errorf("打开剪贴板失败: %v", err)
	}
	defer pCloseClipboard.Call()
	pEmptyClipboard.Call()

	pngFmt, _, _ := pRegisterClipboardFormatW.Call(uintptr(unsafe.Pointer(utf16Ptr("PNG"))))
	if pngFmt != 0 {
		if err := setClipboardBytes(uintptr(pngFmt), pngData); err != nil {
			return err
		}
	}
	if err := setClipboardBytes(cfDIB, dib); err != nil {
		return err
	}
	return nil
}

func setClipboardBytes(format uintptr, data []byte) error {
	n := len(data)
	h, _, _ := pGlobalAlloc.Call(gmemMoveable, uintptr(n))
	if h == 0 {
		return fmt.Errorf("GlobalAlloc 失败")
	}
	ptr, _, _ := pGlobalLock.Call(h)
	if ptr == 0 {
		pGlobalFree.Call(h)
		return fmt.Errorf("GlobalLock 失败")
	}
	// 拷贝到全局堆
	dst := unsafe.Slice((*byte)(unsafe.Pointer(ptr)), n)
	copy(dst, data)
	pGlobalUnlock.Call(h)
	if r, _, err := pSetClipboardData.Call(format, h); r == 0 {
		pGlobalFree.Call(h)
		return fmt.Errorf("SetClipboardData 失败: %v", err)
	}
	// 成功后句柄归系统所有，不能释放
	return nil
}

// encodeDIB 生成 CF_DIB 数据：40 字节信息头 + 自底向上的 32bpp BGRA 像素。
func encodeDIB(img *image.RGBA) []byte {
	w := img.Rect.Dx()
	h := img.Rect.Dy()
	stride := w * 4
	size := 40 + stride*h
	out := make([]byte, size)

	put32 := func(off int, v uint32) {
		out[off] = byte(v)
		out[off+1] = byte(v >> 8)
		out[off+2] = byte(v >> 16)
		out[off+3] = byte(v >> 24)
	}
	// BITMAPINFOHEADER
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

	for y := 0; y < h; y++ {
		src := img.Pix[(img.Rect.Min.Y+y-img.Rect.Min.Y)*img.Stride:]
		dst := 40 + y*stride
		for x := 0; x < w; x++ {
			i := x * 4
			out[dst+i] = src[i+2]   // B
			out[dst+i+1] = src[i+1] // G
			out[dst+i+2] = src[i]   // R
			out[dst+i+3] = 255
		}
	}
	return out
}
