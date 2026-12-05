package app

import (
	"image"
	"testing"

	"sketchshot/internal/core"
)

// 对照组：旧的逐像素浮点合成，用来确认整数快路径的每通道误差不超过 1。
func refExport(a *App) *image.RGBA {
	w, h := a.Sel.W, a.Sel.H
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		sy := a.Sel.Y + y
		if sy < 0 || sy >= a.Screen.H {
			continue
		}
		for x := 0; x < w; x++ {
			sx := a.Sel.X + x
			if sx < 0 || sx >= a.Screen.W {
				continue
			}
			p := a.Screen.Pix[sy*a.Screen.W+sx]
			if a.Layer != nil && a.Layer.In(x, y) {
				sp := a.Layer.Pix[y*a.Layer.W+x]
				sa := float64(uint8(sp >> 24))
				if sa > 0 {
					af := sa / 255
					sr := float64(uint8(sp >> 16))
					sg := float64(uint8(sp >> 8))
					sb := float64(uint8(sp))
					dr := float64(uint8(p >> 16))
					dg := float64(uint8(p >> 8))
					db := float64(uint8(p))
					p = 0xFF000000 |
						uint32(uint8(sr*af+dr*(1-af)))<<16 |
						uint32(uint8(sg*af+dg*(1-af)))<<8 |
						uint32(uint8(sb*af+db*(1-af)))
				}
			}
			i := y*out.Stride + x*4
			out.Pix[i] = uint8((p >> 16) & 0xFF)
			out.Pix[i+1] = uint8((p >> 8) & 0xFF)
			out.Pix[i+2] = uint8(p & 0xFF)
			out.Pix[i+3] = 0xFF
		}
	}
	return out
}

func TestExportMatchesReference(t *testing.T) {
	screen := core.NewImage(9, 7)
	for i := range screen.Pix {
		screen.Pix[i] = 0xFF000000 | uint32((i*37)%256)<<16 | uint32((i*91)%256)<<8 | uint32((i*17)%256)
	}
	a := &App{Screen: screen}
	a.Sel = core.Rect{X: 0, Y: 0, W: 9, H: 7}
	a.Layer = core.NewImage(9, 7)
	// 透明 / 半透明 / 全不透明三种像素都覆盖到
	a.Layer.Pix[0] = 0x00FFFFFF
	a.Layer.Pix[1] = 0x80336699
	a.Layer.Pix[10] = 0xFFAA2211
	a.Layer.Pix[62] = 0x40FFCC00

	got := a.Export()
	want := refExport(a)
	if len(got.Pix) != len(want.Pix) {
		t.Fatalf("尺寸不一致: %d vs %d", len(got.Pix), len(want.Pix))
	}
	for i := range got.Pix {
		d := int(got.Pix[i]) - int(want.Pix[i])
		if d < -1 || d > 1 {
			t.Fatalf("第 %d 个通道差 %d（快路径=%02X 参考=%02X），超出 ±1", i, d, got.Pix[i], want.Pix[i])
		}
	}
}

func TestExportLayerFullyOpaque(t *testing.T) {
	screen := core.NewImage(4, 3)
	for i := range screen.Pix {
		screen.Pix[i] = 0xFF102030
	}
	a := &App{Screen: screen}
	a.Sel = core.Rect{X: 0, Y: 0, W: 4, H: 3}
	a.Layer = core.NewImage(4, 3)
	a.Layer.Pix[5] = 0xFF445566
	got := a.Export()
	// RGBA 字节序：R=0x44 G=0x55 B=0x66 A=0xFF
	i := 5 * 4
	if got.Pix[i] != 0x44 || got.Pix[i+1] != 0x55 || got.Pix[i+2] != 0x66 || got.Pix[i+3] != 0xFF {
		t.Fatalf("不透明标注像素应为原色，得到 % X", got.Pix[i:i+4])
	}
}

func TestExportOutsideScreenIsTransparent(t *testing.T) {
	screen := core.NewImage(4, 4)
	for i := range screen.Pix {
		screen.Pix[i] = 0xFFAAAAAA
	}
	a := &App{Screen: screen}
	// 选区左上角超出桌面 2px
	a.Sel = core.Rect{X: -2, Y: -2, W: 4, H: 4}
	got := a.Export()
	// (0,0)：选区坐标里的 (0,0) 对应屏幕 (-2,-2)，应是透明；屏幕 (0,0) 对应到 (2,2)
	if got.Pix[0*4+3] != 0 {
		t.Fatalf("桌面外像素应保持全透明，alpha=%d", got.Pix[0*4+3])
	}
	i := (2*4 + 2) * 4
	if got.Pix[i] != 0xAA || got.Pix[i+3] != 0xFF {
		t.Fatalf("桌面内像素应是不透明灰，得到 % X", got.Pix[i:i+4])
	}
}

func TestExportEmptySelection(t *testing.T) {
	a := &App{Screen: core.NewImage(2, 2)}
	a.Sel = core.Rect{}
	if got := a.Export(); got.Bounds().Dx() != 0 || got.Bounds().Dy() != 0 {
		t.Fatal("空选区应返回空图")
	}
}
