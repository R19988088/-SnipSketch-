package winui

import (
	"image"
	"testing"
	"unsafe"
)

var (
	pSetDIBits              = gdi32.NewProc("SetDIBits")
	pGetDIBits              = gdi32.NewProc("GetDIBits")
	pCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
)

func encodeDIBTestImage() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	// 顶行纯红、底行纯蓝，行列颠倒一眼能看出来
	for x := 0; x < 3; x++ {
		i := x * 4
		img.Pix[i] = 255
		img.Pix[i+3] = 255
		j := 3*4 + x*4
		img.Pix[j] = 0
		img.Pix[j+1] = 0
		img.Pix[j+2] = 255
		img.Pix[j+3] = 255
	}
	return img
}

func TestEncodeDIBHeader(t *testing.T) {
	img := encodeDIBTestImage()
	dib := encodeDIB(img)
	if len(dib) != 40+3*2*4 {
		t.Fatalf("DIB 长度=%d，期望 %d", len(dib), 40+3*2*4)
	}
	if v := uint32(dib[0]); v != 40 {
		t.Fatalf("biSize=%d", v)
	}
	if w := int32(uint32(dib[4]) | uint32(dib[5])<<8 | uint32(dib[6])<<16 | uint32(dib[7])<<24); w != 3 {
		t.Fatalf("biWidth=%d", w)
	}
	// 正高度 = 自底向上；行序必须和它一致
	if h := int32(uint32(dib[8]) | uint32(dib[9])<<8 | uint32(dib[10])<<16 | uint32(dib[11])<<24); h != 2 {
		t.Fatalf("biHeight=%d，应为正数（自底向上）", h)
	}
	if dib[14] != 32 {
		t.Fatalf("biBitCount=%d", dib[14])
	}
}

func TestEncodeDIBBottomUpRows(t *testing.T) {
	img := encodeDIBTestImage()
	dib := encodeDIB(img)
	// 第一行（自底向上布局里的第一行）必须是图像最底下那行：蓝色
	first := dib[40 : 40+12]
	for x := 0; x < 3; x++ {
		i := x * 4
		if first[i] != 255 || first[i+1] != 0 || first[i+2] != 0 || first[i+3] != 255 {
			t.Fatalf("第 %d 行不是蓝色底行：BGRA=% X", 0, first[i:i+4])
		}
	}
	// 最后一行必须是顶行：红色
	last := dib[40+12 : 40+24]
	for x := 0; x < 3; x++ {
		i := x * 4
		if last[i] != 0 || last[i+1] != 0 || last[i+2] != 255 || last[i+3] != 255 {
			t.Fatalf("末行不是红色顶行：BGRA=% X", last[i:i+4])
		}
	}
}

func TestEncodeDIBSubImageStride(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 6, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 6; x++ {
			img.Set(x, y, image.Black)
		}
	}
	// (4,2) 起的 2×2 子图，Stride 仍是整幅宽度；编码必须用 PixOffset 取行首
	sub := img.SubImage(image.Rect(4, 2, 6, 4)).(*image.RGBA)
	sub.Set(4, 2, image.White)
	dib := encodeDIB(sub)
	// 子图 2×2：底行对应 y=3（黑），顶行对应 y=2（白）
	first := dib[40 : 40+8]
	if first[0] != 0 || first[1] != 0 || first[2] != 0 {
		t.Fatalf("底行应为黑，得到 BGRA=% X", first[:4])
	}
	last := dib[40+8 : 40+16]
	if last[0] != 255 || last[1] != 255 || last[2] != 255 {
		t.Fatalf("顶行应为白，得到 BGRA=% X", last[:4])
	}
}

// TestEncodeDIBGdiRoundTrip 用 GDI 自己的 BITMAPINFOHEADER 语义把 DIB 填进位图再读回来。
// 只要"正高度 = 自底向上"和写行的顺序有一处不一致，读回的行序就会颠倒，这个测试能直接抓住。
func TestEncodeDIBGdiRoundTrip(t *testing.T) {
	const w, h = 4, 3
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	colors := [h][3]byte{{255, 0, 0}, {0, 255, 0}, {0, 0, 255}} // 顶行红、中间绿、底行蓝
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := y*img.Stride + x*4
			img.Pix[i] = colors[y][0]
			img.Pix[i+1] = colors[y][1]
			img.Pix[i+2] = colors[y][2]
			img.Pix[i+3] = 255
		}
	}
	dib := encodeDIB(img)

	var hdr bitmapInfo
	hdr.Header = *(*bitmapInfoHeader)(unsafe.Pointer(&dib[0]))
	if hdr.Header.BiHeight <= 0 {
		t.Fatal("编码出的 DIB 应为正高度（自底向上）")
	}

	screenDC, _, _ := pGetDC.Call(0)
	if screenDC == 0 {
		t.Fatal("GetDC 失败")
	}
	defer pReleaseDC.Call(0, screenDC)
	mem, _, _ := pCreateCompatibleDC.Call(screenDC)
	if mem == 0 {
		t.Fatal("CreateCompatibleDC 失败")
	}
	defer pDeleteDC.Call(mem)
	// 必须用屏幕 DC 建彩色位图：拿内存 DC 建出来的兼容位图是单色的，读回全黑。
	hbm, _, _ := pCreateCompatibleBitmap.Call(screenDC, w, h)
	if hbm == 0 {
		t.Fatal("CreateCompatibleBitmap 失败")
	}
	defer pDeleteObject.Call(hbm)

	if r, _, _ := pSetDIBits.Call(mem, hbm, 0, h, uintptr(unsafe.Pointer(&dib[40])),
		uintptr(unsafe.Pointer(&hdr)), 0); r == 0 {
		t.Fatal("SetDIBits 失败")
	}

	// 输出正高度（自底向上）的 32bpp DIB；buf 第一行对应图像最底下一行
	outHdr := bitmapInfo{}
	outHdr.Header.BiSize = 40
	outHdr.Header.BiWidth = w
	outHdr.Header.BiHeight = h
	outHdr.Header.BiPlanes = 1
	outHdr.Header.BiBitCount = 32
	outHdr.Header.BiCompression = biRGB
	buf := make([]byte, w*h*4)
	if r, _, _ := pGetDIBits.Call(mem, hbm, 0, h, uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&outHdr)), 0); r == 0 {
		t.Fatal("GetDIBits 失败")
	}
	for y := 0; y < h; y++ {
		imgRow := h - 1 - y
		for x := 0; x < w; x++ {
			i := (y*w + x) * 4
			if buf[i+2] != colors[imgRow][0] || buf[i+1] != colors[imgRow][1] || buf[i] != colors[imgRow][2] {
				t.Fatalf("第 %d 行读回颜色不对：BGRA=% X，期望 RGB=%v", imgRow, buf[i:i+4], colors[imgRow])
			}
		}
	}
}
