package core

// 油漆桶：在标注层上做 4 连通种子填充，遇到不同颜色的已画像素就停。
// 因为标注层默认全透明，点在空白处等于"填满整块空白"，点在笔迹上等于"换掉那块颜色"。

// BucketFill 从 (sx,sy) 开始填充，返回实际改动的包围盒。
func BucketFill(layer *Image, sx, sy int, fill Color, tol float64) Rect {
	if layer == nil || !layer.In(sx, sy) {
		return Rect{}
	}
	seed := layer.At(sx, sy)
	if colorDistance(seed, fill) <= tol {
		return Rect{}
	}
	w, h := layer.W, layer.H
	visited := make([]bool, w*h)
	type point struct{ x, y int }
	stack := []point{{sx, sy}}
	minX, minY, maxX, maxY := sx, sy, sx, sy
	for len(stack) > 0 {
		p := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if p.x < 0 || p.y < 0 || p.x >= w || p.y >= h {
			continue
		}
		i := p.y*w + p.x
		if visited[i] {
			continue
		}
		if colorDistance(layer.At(p.x, p.y), seed) > tol {
			continue
		}
		visited[i] = true
		layer.Set(p.x, p.y, fill)
		if p.x < minX {
			minX = p.x
		}
		if p.y < minY {
			minY = p.y
		}
		if p.x > maxX {
			maxX = p.x
		}
		if p.y > maxY {
			maxY = p.y
		}
		stack = append(stack,
			point{p.x + 1, p.y}, point{p.x - 1, p.y},
			point{p.x, p.y + 1}, point{p.x, p.y - 1})
	}
	if maxX < minX || maxY < minY {
		return Rect{}
	}
	return Rect{minX, minY, maxX - minX + 1, maxY - minY + 1}
}

// colorDistance 返回两色在 RGBA 四维上的归一化距离（0..1）。
func colorDistance(a, b Color) float64 {
	dr := float64(int(a.R) - int(b.R))
	dg := float64(int(a.G) - int(b.G))
	db := float64(int(a.B) - int(b.B))
	da := float64(int(a.A) - int(b.A))
	// 每维最大差 255，四维最多 4*255^2，开方后除以 510 大约归一到 0..1。
	return (dr*dr + dg*dg + db*db + da*da) / (4 * 255 * 255)
}
