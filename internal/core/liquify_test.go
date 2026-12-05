package core

import "testing"

// 零位移必须"原样返回"：Catmull-Rom 与双线性都得把像素中心坐标换算对，
// 否则整片液化区域会被搬半个像素、发糊——"液化好像变模糊"的根就在这里。
func TestLiquifyZeroOffsetIsExact(t *testing.T) {
	w, h := 64, 40
	im := NewImage(w, h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			im.Pix[y*w+x] = 0xFF000000 | uint32(x*3%256)<<16 | uint32(y*5%256)<<8 | uint32((x+y)%256)
		}
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			cx := float64(x) + 0.5
			cy := float64(y) + 0.5
			if got := sampleCatmullRom(im, cx, cy); got != im.At(x, y) {
				t.Fatalf("Catmull 零位移不原位 (%d,%d): got=%v want=%v", x, y, got, im.At(x, y))
			}
			if got := sampleBilinear(im, cx, cy); got != im.At(x, y) {
				t.Fatalf("双线性零位移不原位 (%d,%d): got=%v want=%v", x, y, got, im.At(x, y))
			}
		}
	}
}

// 液化的提交路径 WarpRect 必须把位移场覆盖的像素搬走，没覆盖的地方原样不动。
func TestWarpRectMovesPixels(t *testing.T) {
	w, h := 160, 120
	snap := NewImage(w, h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			snap.Pix[y*w+x] = 0xFF000000 | uint32(x*7%256)<<16 | uint32(y*11%256)<<8 | uint32((x*3+y*5)%256)
		}
	}
	dst := snap.Clone()
	f := NewLiquifyField(w, h)
	if box := f.Step(snap, dst, 80, 60, 30, 0, 12, 0, 1, 0, true); box.Empty() {
		t.Fatal("Step 没有改动区域")
	}
	dst2 := snap.Clone()
	f.WarpRect(snap, dst2, Rect{X: 0, Y: 0, W: w, H: h})

	diff := 0
	for i := range snap.Pix {
		if dst2.Pix[i] != snap.Pix[i] {
			diff++
		}
	}
	if diff < 100 {
		t.Fatalf("WarpRect 没搬像素，diff=%d", diff)
	}
	// 位移场为 0 的角落必须逐像素原样
	if dst2.At(10, 10) != snap.At(10, 10) {
		t.Fatal("WarpRect 改了零位移处的像素")
	}
}
