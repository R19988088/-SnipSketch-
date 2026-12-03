package winui

import (
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"

	"sketchshot/internal/app"
	"sketchshot/internal/core"
	"sketchshot/internal/ui"
)

// SelfTest 不弹窗地跑一遍完整链路：抓屏 → 压感笔画 → 序号 → 工具条渲染 → 导出 PNG。
// 用来在没有交互的情况下验证渲染与导出是否正常。
func SelfTest(outDir string) error {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	im, vx, vy, err := CaptureScreen()
	if err != nil {
		return err
	}
	dpi := SystemDPI()
	txt := NewGdiText(dpi)

	a := app.New(im, vx, vy, dpi)
	a.TextR = txt

	w := 1100
	h := 640
	if im.W < w+200 || im.H < h+200 {
		w = im.W / 2
		h = im.H / 2
	}
	a.Sel = core.Rect{X: (im.W - w) / 2, Y: (im.H - h) / 2, W: w, H: h}
	a.Mode = app.ModeEdit
	a.Layer = core.NewImage(w, h)
	a.Src = im.SubImage(a.Sel)

	// 1. 压感笔画：正弦曲线，压力由细到粗再回到细
	stroke := makePressureStroke(a.Layer, 40, float64(h)/2, float64(w-80), 12)
	a.Items = append(a.Items, stroke)

	// 2. 铅笔笔画（带颗粒）
	pencil := core.Item{Tool: core.ToolPencil, Color: core.Palette[0], Width: 10, Brush: core.BrushPencil, Seed: 7}
	for i := 0; i <= 160; i++ {
		t := float64(i) / 160
		pencil.Points = append(pencil.Points, core.Pt{X: 60 + t*float64(w-120), Y: float64(h)/2 - 70 + math.Sin(t*6.3)*22})
		pencil.Widths = append(pencil.Widths, 3+9*core.PressureCurve(math.Sin(t*math.Pi), 4.24))
	}
	core.RenderItem(&pencil, a.Layer, a.Src, txt)
	a.Items = append(a.Items, pencil)

	// 2b. 网点带：把经过的内容转成 45° 半调网屏
	tonePts := []core.Pt{
		{X: 60, Y: float64(h)/2 + 120},
		{X: 320, Y: float64(h)/2 + 120},
		{X: 560, Y: float64(h)/2 + 120},
	}
	toneItem := core.Item{Tool: core.ToolTone, Start: tonePts[0], End: tonePts[2], Width: 56, Points: tonePts, Widths: []float64{56, 56, 56}, Color: core.Palette[0]}
	core.RenderItem(&toneItem, a.Layer, a.Src, txt)
	a.Items = append(a.Items, toneItem)

	// 2c. 液化：把铅笔笔迹中段推一下
	liqPts := []core.Pt{
		{X: 240, Y: float64(h)/2 - 96},
		{X: 330, Y: float64(h)/2 - 60},
		{X: 420, Y: float64(h)/2 - 40},
	}
	liqItem := core.Item{Tool: core.ToolLiquify, Start: liqPts[0], End: liqPts[2], Width: 64, Points: liqPts}
	core.RenderItem(&liqItem, a.Layer, a.Src, txt)
	a.Items = append(a.Items, liqItem)

	// 3. 标准 123 序号
	for i, p := range []core.Pt{{X: 120, Y: 120}, {X: 220, Y: 120}, {X: 320, Y: 120}} {
		item := core.Item{Tool: core.ToolNumber, Start: p, End: p, Color: []core.Color{
			core.Palette[2], core.Palette[6], core.Palette[5],
		}[i], Width: 8, FontSize: 30, Number: i + 1}
		core.RenderItem(&item, a.Layer, a.Src, txt)
		a.Items = append(a.Items, item)
	}

	// 4. 矩形 / 椭圆 / 箭头
	rect := core.Item{Tool: core.ToolRect, Start: core.Pt{X: 480, Y: 90}, End: core.Pt{X: 700, Y: 220}, Color: core.Palette[2], Width: 3}
	core.RenderItem(&rect, a.Layer, a.Src, txt)
	a.Items = append(a.Items, rect)

	ell := core.Item{Tool: core.ToolEllipse, Start: core.Pt{X: 730, Y: 90}, End: core.Pt{X: 950, Y: 220}, Color: core.Palette[6], Width: 3}
	core.RenderItem(&ell, a.Layer, a.Src, txt)
	a.Items = append(a.Items, ell)

	arrow := core.Item{Tool: core.ToolArrow, Start: core.Pt{X: 520, Y: 300}, End: core.Pt{X: 900, Y: 300}, Color: core.Palette[1], Width: 5}
	core.RenderItem(&arrow, a.Layer, a.Src, txt)
	a.Items = append(a.Items, arrow)

	// 5. 文字
	textItem := core.Item{Tool: core.ToolText, Start: core.Pt{X: 80, Y: 400}, End: core.Pt{X: 80, Y: 400},
		Color: core.Palette[0], Text: "压感标注 · SketchShot 0.1", FontSize: 26, Width: 6}
	core.RenderItem(&textItem, a.Layer, a.Src, txt)

	a.NumberN = 4
	a.UpdateToolbar()

	// 导出画布结果
	p1 := filepath.Join(outDir, "selftest-canvas.png")
	if err := app.SavePNG(p1, a.Export()); err != nil {
		return err
	}
	// 导出完整覆盖层（含工具条）
	overlay := core.NewImage(im.W, im.H)
	a.Hover = ui.Hit{Kind: ui.HitTool, Tool: core.ToolPen}
	a.Render(overlay)
	p2 := filepath.Join(outDir, "selftest-overlay.png")
	if err := saveCoreImage(p2, overlay); err != nil {
		return err
	}

	// 再导出一张展开"直径"滑块面板的覆盖层，验证 popup 形态
	a.Toolbar.Popup = ui.PopupWidth
	a.UpdateToolbar()
	popup := core.NewImage(im.W, im.H)
	a.Render(popup)
	composePopup(a, popup)
	p3 := filepath.Join(outDir, "selftest-popup.png")
	if err := saveCoreImage(p3, popup); err != nil {
		return err
	}

	// 每个有专属参数的工具各导一张，验证参数面板
	for _, tc := range []struct {
		tool core.Tool
		name string
	}{
		{core.ToolBucket, "selftest-bucket.png"},
		{core.ToolMosaic, "selftest-mosaic.png"},
		{core.ToolLiquify, "selftest-liquify.png"},
		{core.ToolTone, "selftest-tone.png"},
	} {
		a.Tool = tc.tool
		a.Toolbar.Popup = ui.PopupParams
		a.UpdateToolbar()
		dst := core.NewImage(im.W, im.H)
		a.Render(dst)
		composePopup(a, dst)
		if err := saveCoreImage(filepath.Join(outDir, tc.name), dst); err != nil {
			return err
		}
	}

	// 压感曲线抽样，输出到控制台供核对
	fmt.Println("压感曲线 (p → 直径比)：")
	for _, p := range []float64{0, 0.1, 0.2, 0.3, 0.5, 0.7, 0.85, 1} {
		fmt.Printf("  %4.2f → %.3f\n", p, core.PressureCurve(p, 4.24))
	}
	fmt.Println("已生成:", p1)
	fmt.Println("已生成:", p2)
	fmt.Println("已生成:", p3)
	return nil
}

// composePopup 把弹出面板内容贴回自检图：先用系统菜单色铺底，再叠上滑块内容。
// 真实运行时这一步由 popup 窗口完成（系统刷子 + 位图），这里只是让自检图接近实际观感。
func composePopup(a *app.App, dst *core.Image) {
	img := a.PopupImage()
	if img == nil || !img.Valid() {
		return
	}
	r := a.Toolbar.PopupRect()
	menu := core.RGBA(247, 247, 248, 255)
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			dst.Blend(x, y, menu)
		}
	}
	for y := 0; y < img.H; y++ {
		for x := 0; x < img.W; x++ {
			c := img.At(x, y)
			if c.A == 0 {
				continue
			}
			dst.Blend(r.X+x, r.Y+y, c)
		}
	}
}

func makePressureStroke(layer *core.Image, x0, cy, length, base float64) core.Item {	mask := core.NewMask(layer.W, layer.H)
	s := core.NewStroke(mask, nil, 0, 0, core.BrushInk, core.Palette[6], base, core.DefaultPressureSettings(), 99)
	item := core.Item{Tool: core.ToolPen, Color: core.Palette[6], Width: base, Brush: core.BrushInk, Seed: 99}
	n := 160
	for i := 0; i <= n; i++ {
		t := float64(i) / float64(n)
		p := core.Pt{X: x0 + t*length, Y: cy + math.Sin(t*4.4)*46}
		var pressure float64
		if i == 0 || i == n {
			pressure = 0.05
		} else {
			pressure = 0.08 + 0.92*math.Sin(t*math.Pi)
		}
		item.Points = append(item.Points, p)
		item.Widths = append(item.Widths, core.Preset(core.BrushInk).SizeForPressure(pressure, base))
		if i == 0 {
			s.Begin(p, pressure, 0)
		} else {
			s.Move(p, pressure, int64(i))
		}
	}
	s.End(nil, 0, 0)
	core.CompositeMask(layer, mask, 0, 0, core.Palette[6])
	return item
}

func saveCoreImage(path string, im *core.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	rgba := image.NewRGBA(image.Rect(0, 0, im.W, im.H))
	for y := 0; y < im.H; y++ {
		for x := 0; x < im.W; x++ {
			p := im.Pix[y*im.W+x]
			// 覆盖层是半透明合成结果，导出时压到黑底上，接近实际观感
			a := float64(uint8(p>>24)) / 255
			i := y*rgba.Stride + x*4
			rgba.Pix[i] = uint8(float64(uint8(p>>16)) * a)
			rgba.Pix[i+1] = uint8(float64(uint8(p>>8)) * a)
			rgba.Pix[i+2] = uint8(float64(uint8(p)) * a)
			rgba.Pix[i+3] = 255
		}
	}
	return png.Encode(f, rgba)
}
