package core

// 液化：把笔刷半径内的像素沿移动方向推走，权重按距离平方衰减。
// 对齐 picSSS 的 liquify 手感——拖动即"推像素"，不落颜色。

// LiquifyPush 在 (cx,cy) 处以 radius 为半径，把像素沿 (dx,dy) 推移。
// 返回实际改动的包围盒。
func LiquifyPush(layer *Image, cx, cy, radius, dx, dy float64) Rect {
	if layer == nil || radius < 0.5 {
		return Rect{}
	}
	if dx*dx+dy*dy < 0.01 {
		return Rect{}
	}
	if !isFinite(cx) || !isFinite(cy) || !isFinite(dx) || !isFinite(dy) {
		return Rect{}
	}
	pad := int(ceil(radius)) + 2
	x0 := maxInt(0, int(floor(cx))-pad)
	y0 := maxInt(0, int(floor(cy))-pad)
	x1 := mini(layer.W, int(ceil(cx))+pad)
	y1 := mini(layer.H, int(ceil(cy))+pad)
	if x1 <= x0 || y1 <= y0 {
		return Rect{}
	}
	w, h := x1-x0, y1-y0
	src := layer.SubImage(Rect{x0, y0, w, h})
	if src == nil || !src.Valid() {
		return Rect{}
	}
	r2 := radius * radius
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			ddx := float64(x) + 0.5 - cx
			ddy := float64(y) + 0.5 - cy
			d2 := ddx*ddx + ddy*ddy
			if d2 >= r2 {
				continue
			}
			wgt := 1 - sqrt(d2)/radius
			wgt *= wgt
			px := float64(x) + 0.5 - dx*wgt
			py := float64(y) + 0.5 - dy*wgt
			sx := int(px) - x0
			sy := int(py) - y0
			if sx < 0 || sy < 0 || sx >= w || sy >= h {
				continue
			}
			layer.Set(x, y, src.At(sx, sy))
		}
	}
	return Rect{x0, y0, w, h}
}

// LiquifyReplay 重放一条液化记录：按 Points 的相邻差分逐步推移。
func LiquifyReplay(layer *Image, it *Item) Rect {
	if len(it.Points) < 2 {
		return Rect{}
	}
	var box Rect
	prev := it.Points[0]
	for _, p := range it.Points[1:] {
		dx := p.X - prev.X
		dy := p.Y - prev.Y
		if dx*dx+dy*dy >= 0.25 {
			box = unionRect(box, LiquifyPush(layer, p.X, p.Y, it.Width/2, dx, dy))
		}
		prev = p
	}
	return box
}
