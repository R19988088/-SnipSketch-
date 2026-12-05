package core

// EraseSegment 把 a→b 的胶囊从图层里擦掉。premult 为 false 时按直通 alpha
// 处理（标注层），true 时按预乘 alpha 处理（网点层）。
// 返回真正被擦到的像素矩形；擦除量按覆盖率做抗锯齿，不会留下硬边。
func EraseSegment(layer *Image, a, b Pt, ra, rb float64, premult bool) Rect {
	if layer == nil || !layer.Valid() {
		return Rect{}
	}
	if ra < 0.3 && rb < 0.3 {
		return Rect{}
	}
	box := BoundsOf([]Pt{a, b}, maxF(ra, rb)+2).ToRect()
	box = box.Intersect(layer.ClipRect())
	if box.Empty() {
		return Rect{}
	}
	cov := make([]float64, box.W*box.H)
	strokeSegmentCover(cov, box, a, b, ra, rb)
	for y := 0; y < box.H; y++ {
		for x := 0; x < box.W; x++ {
			c := cov[y*box.W+x]
			if c <= 0.01 {
				continue
			}
			i := (box.Y+y)*layer.W + (box.X + x)
			p := layer.Pix[i]
			pa := float64(p >> 24)
			if pa == 0 {
				continue
			}
			keep := 1 - c
			na := pa * keep
			if na < 1 {
				layer.Pix[i] = 0
				continue
			}
			r := float64(p>>16&0xff) * keep
			g := float64(p>>8&0xff) * keep
			bb := float64(p&0xff) * keep
			if !premult {
				r = float64(p >> 16 & 0xff)
				g = float64(p >> 8 & 0xff)
				bb = float64(p & 0xff)
			}
			layer.Pix[i] = uint32(byteOf(na))<<24 |
				uint32(byteOf(r))<<16 |
				uint32(byteOf(g))<<8 |
				uint32(byteOf(bb))
		}
	}
	return box
}
