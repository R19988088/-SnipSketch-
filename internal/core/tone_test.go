package core

import "testing"

// 逐点笔径必须真的改变网屏覆盖宽度：宽度数组不是装饰。
func TestToneApplyFollowsPerPointWidths(t *testing.T) {
	im := NewImage(160, 80)
	pts := []Pt{{X: 20, Y: 40}, {X: 140, Y: 40}}
	widths := []float64{6, 40}
	ToneApply(im, pts, widths, DefaultToneProfile(), RGB(0, 0, 0))

	// 数每一列有多少像素被网屏改写过（alpha 从 0 变正）
	col := func(x int) int {
		n := 0
		for y := 0; y < im.H; y++ {
			if im.Pix[y*im.W+x]>>24 != 0 {
				n++
			}
		}
		return n
	}
	left := col(24)
	right := col(136)
	if left == 0 || right == 0 {
		t.Fatalf("网点没有落墨: left=%d right=%d", left, right)
	}
	if right <= left*2 {
		t.Fatalf("笔径从 6 变 40，覆盖高度却几乎没变: left=%d right=%d", left, right)
	}
}

// 单点网点（点一下不拖动）也要落墨，且按笔径大小生效。
func TestToneSinglePointUsesWidth(t *testing.T) {
	small := NewImage(80, 80)
	big := NewImage(80, 80)
	ToneApply(small, []Pt{{X: 40, Y: 40}}, []float64{8}, DefaultToneProfile(), RGB(0, 0, 0))
	ToneApply(big, []Pt{{X: 40, Y: 40}}, []float64{36}, DefaultToneProfile(), RGB(0, 0, 0))
	count := func(im *Image) int {
		n := 0
		for _, px := range im.Pix {
			if px>>24 != 0 {
				n++
			}
		}
		return n
	}
	if c := count(small); c == 0 {
		t.Fatal("小笔径单点没有落墨")
	}
	if count(big) <= count(small)*3 {
		t.Fatalf("笔径 36 的覆盖面没有明显大于 8: %d vs %d", count(big), count(small))
	}
}
