package winui

import (
	"sync"
	"unsafe"

	"sketchshot/internal/core"
)

// GdiText 用 GDI 渲染文字：与系统字体一致，中文、Emoji 走系统字体回退，
// 灰度抗锯齿保证截图里的标注文字不发虚。
type GdiText struct {
	DPI   float64
	mu    sync.Mutex
	fonts map[fontKey]uintptr
	cache map[textKey]*core.Image
}

type textKey struct {
	text  string
	px    int32
	bold  bool
	color uint32
}

type fontKey struct {
	size int32
	bold bool
}

func NewGdiText(dpi float64) *GdiText {
	if dpi <= 0 {
		dpi = 96
	}
	return &GdiText{DPI: dpi, fonts: map[fontKey]uintptr{}, cache: map[textKey]*core.Image{}}
}

func (g *GdiText) px(size float64) int32 {
	h := int32(size * 0.98)
	if h < 5 {
		h = 5
	}
	return h
}

func (g *GdiText) font(size float64, bold bool) uintptr {
	k := fontKey{size: g.px(size), bold: bold}
	g.mu.Lock()
	defer g.mu.Unlock()
	if h, ok := g.fonts[k]; ok {
		return h
	}
	weight := uintptr(400)
	if bold {
		weight = 700
	}
	h, _, _ := pCreateFontW.Call(
		uintptr(^uintptr(k.size)+1), // 负值 = 字符高度
		0, 0, 0,
		weight,
		0, 0, 0,
		1, // DEFAULT_CHARSET
		4, // OUT_TT_PRECIS
		0, // CLIP_DEFAULT_PRECIS
		4, // ANTIALIASED_QUALITY（灰度抗锯齿，避免 ClearType 彩边）
		0, // DEFAULT_PITCH
		uintptr(unsafe.Pointer(utf16Ptr("Microsoft YaHei UI"))),
	)
	if h == 0 {
		h, _, _ = pCreateFontW.Call(
			uintptr(^uintptr(k.size)+1), 0, 0, 0, weight, 0, 0, 0,
			1, 4, 0, 4, 0, uintptr(unsafe.Pointer(utf16Ptr("Microsoft YaHei"))))
	}
	if h == 0 {
		h, _, _ = pCreateFontW.Call(
			uintptr(^uintptr(k.size)+1), 0, 0, 0, weight, 0, 0, 0,
			1, 4, 0, 4, 0, uintptr(unsafe.Pointer(utf16Ptr("SimHei"))))
	}
	if h == 0 {
		h, _, _ = pCreateFontW.Call(
			uintptr(^uintptr(k.size)+1), 0, 0, 0, weight, 0, 0, 0,
			1, 4, 0, 4, 0, uintptr(unsafe.Pointer(utf16Ptr("Segoe UI"))))
	}
	g.fonts[k] = h
	return h
}

func (g *GdiText) Measure(text string, size float64, bold bool) (int, int) {
	if text == "" {
		return 0, 0
	}
	mem, _, _ := pCreateCompatibleDC.Call(0)
	if mem == 0 {
		return 0, 0
	}
	defer pDeleteDC.Call(mem)
	f := g.font(size, bold)
	old, _, _ := pSelectObject.Call(mem, f)
	defer pSelectObject.Call(mem, old)

	u := utf16Ptr(text)
	var sz struct{ Cx, Cy int32 }
	pGetTextExtentPoint32W.Call(mem, uintptr(unsafe.Pointer(u)), uintptr(len(text)), uintptr(unsafe.Pointer(&sz)))
	if sz.Cx < 0 {
		sz.Cx = 0
	}
	if sz.Cy < 0 {
		sz.Cy = 0
	}
	// 留 2px 给抗锯齿边
	return int(sz.Cx) + 2, int(sz.Cy) + 2
}

func (g *GdiText) Render(text string, size float64, bold bool, c core.Color) *core.Image {
	k := textKey{text: text, px: g.px(size), bold: bold,
		color: uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B) | uint32(c.A)<<24}
	g.mu.Lock()
	if im, ok := g.cache[k]; ok {
		g.mu.Unlock()
		return im
	}
	g.mu.Unlock()

	w, h := g.Measure(text, size, bold)
	if w <= 0 || h <= 0 {
		return core.NewImage(0, 0)
	}
	if w > 4096 {
		w = 4096
	}
	if h > 4096 {
		h = 4096
	}
	im := core.NewImage(w, h)

	mem, _, _ := pCreateCompatibleDC.Call(0)
	if mem == 0 {
		return im
	}
	defer pDeleteDC.Call(mem)

	bi := bitmapInfo{}
	bi.Header.BiSize = 40
	bi.Header.BiWidth = int32(w)
	bi.Header.BiHeight = -int32(h)
	bi.Header.BiPlanes = 1
	bi.Header.BiBitCount = 32
	bi.Header.BiCompression = biRGB
	var bits unsafe.Pointer
	hbm, _, _ := pCreateDIBSection.Call(mem, uintptr(unsafe.Pointer(&bi)), dibRGBColors, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if hbm == 0 || bits == nil {
		return im
	}
	defer pDeleteObject.Call(hbm)
	old, _, _ := pSelectObject.Call(mem, hbm)
	defer pSelectObject.Call(mem, old)

	f := g.font(size, bold)
	oldFont, _, _ := pSelectObject.Call(mem, f)
	defer pSelectObject.Call(mem, oldFont)

	pSetBkMode.Call(mem, 1) // TRANSPARENT
	pSetTextColor.Call(mem, mkColor(255, 255, 255))
	pTextOutW.Call(mem, 0, 0, uintptr(unsafe.Pointer(utf16Ptr(text))), uintptr(len(text)))

	raw := unsafe.Slice((*uint32)(bits), w*h)
	for i, p := range raw {
		r := uint8(p>>16) & 0xFF
		gg := uint8(p>>8) & 0xFF
		b := uint8(p) & 0xFF
		a := r
		if gg > a {
			a = gg
		}
		if b > a {
			a = b
		}
		if a == 0 {
			continue
		}
		im.Pix[i] = uint32(uint32(c.A)*uint32(a)/255)<<24 |
			uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B)
	}
	g.mu.Lock()
	if len(g.cache) > 256 {
		g.cache = map[textKey]*core.Image{}
	}
	g.cache[k] = im
	g.mu.Unlock()
	return im
}
