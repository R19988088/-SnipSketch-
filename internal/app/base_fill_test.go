package app

import (
	"testing"

	"sketchshot/internal/core"
)

// TestBaseRectIsLocalWhitePatch 确认方形底色是“手动画到哪就遮到哪”的白色块：
// 它只盖 BasePatch 里画过的像素，不铺满整个选区；笔触仍在它上面。
func TestBaseRectIsLocalWhitePatch(t *testing.T) {
	screen := core.NewImage(4, 1)
	for i := range screen.Pix {
		screen.Pix[i] = 0xFF646464 // 中灰底图
	}
	base := core.NewImage(4, 1)
	base.Pix[0] = 0x80FFFFFF // 只在第 0 格画白方块，50% 透明度
	layer := core.NewImage(4, 1)
	layer.Pix[1] = 0xFFFF0000 // 第 1 格是红色笔触

	a := &App{
		Screen:     screen,
		Sel:        core.Rect{X: 0, Y: 0, W: 4, H: 1},
		Layer:      layer,
		BasePatch:  base,
		layerEmpty: false,
	}

	got := a.Export()
	// 第 0 格：白底按 50% 叠在灰底上 → 约 178。
	if got.Pix[0] < 174 || got.Pix[0] > 182 {
		t.Fatalf("白方块没有局部叠在底图上: %v", got.Pix[:4])
	}
	// 第 1 格没有底色，红色笔触必须保持原样（底色在笔触下面）。
	if got.Pix[4] != 0xFF || got.Pix[5] != 0x00 || got.Pix[6] != 0x00 {
		t.Fatalf("笔触被底色盖住了: %v", got.Pix[4:8])
	}
	// 第 2、3 格没画底色，保持灰底，证明不是整选区铺底。
	if got.Pix[8] != 0x64 || got.Pix[9] != 0x64 || got.Pix[10] != 0x64 {
		t.Fatalf("底色扩散到了未绘制区域: %v", got.Pix[8:12])
	}
}

// TestBaseRectManualDrag 真正走一遍 PointerDown/Move/Up：
// 用户必须能拖出一个白色方块，而且只遮住拖到的那一块。
func TestBaseRectManualDrag(t *testing.T) {
	a := &App{
		Screen:          core.NewImage(40, 30),
		Sel:             core.Rect{X: 0, Y: 0, W: 40, H: 30},
		Layer:           core.NewImage(40, 30),
		Tone:            core.NewImage(40, 30),
		BasePatch:       core.NewImage(40, 30),
		Mode:            ModeEdit,
		HasSel:          true,
		Tool:            core.ToolBase,
		BaseFillOpacity: 0.5,
	}
	a.PointerDown(core.Pt{X: 5, Y: 5}, 1, false)
	a.PointerMove(core.Pt{X: 30, Y: 20}, 1, false)
	a.PointerUp(core.Pt{X: 30, Y: 20}, 1, false)

	if len(a.Items) != 1 || a.Items[0].Tool != core.ToolBase {
		t.Fatalf("没有提交方形底色图元: %+v", a.Items)
	}
	it := a.Items[0]
	if it.Color.R != 255 || it.Color.G != 255 || it.Color.B != 255 {
		t.Fatalf("底色不是白色: %+v", it.Color)
	}
	if it.Start != (core.Pt{X: 5, Y: 5}) || it.End != (core.Pt{X: 30, Y: 20}) {
		t.Fatalf("方块没有按拖动范围生成: %+v", it)
	}
	if got := a.BasePatch.Pix[10*40+10] >> 24; got < 120 || got > 135 {
		t.Fatalf("方块中心 alpha 不对: %d", got)
	}
	if got := a.BasePatch.Pix[25*40+35] >> 24; got != 0 {
		t.Fatalf("方块外也被涂白了: %d", got)
	}
}

func TestBaseRectOpacityAndClear(t *testing.T) {
	a := &App{
		Screen:    core.NewImage(8, 8),
		Sel:       core.Rect{X: 0, Y: 0, W: 8, H: 8},
		Layer:     core.NewImage(8, 8),
		Tone:      core.NewImage(8, 8),
		BasePatch: core.NewImage(8, 8),
		Items: []core.Item{{
			Tool:    core.ToolBase,
			Start:   core.Pt{X: 1, Y: 1},
			End:     core.Pt{X: 6, Y: 6},
			Color:   core.RGB(255, 255, 255),
			Opacity: 0.8,
		}},
		BaseFillOpacity: 0.8,
	}

	a.setBaseFillOpacity(0.3)
	if a.Items[0].Opacity < 0.29 || a.Items[0].Opacity > 0.31 {
		t.Fatalf("已有方块的透明度没跟着调: %v", a.Items[0].Opacity)
	}
	if got := a.BasePatch.Pix[2*8+2] >> 24; got < 70 || got > 82 {
		t.Fatalf("重画后的白块 alpha 不对: %d", got)
	}

	a.ClearAnnotation()
	if len(a.Items) != 0 {
		t.Fatal("清空后还留着底色图元")
	}
	for _, p := range a.BasePatch.Pix {
		if p != 0 {
			t.Fatal("清空后底色层还有像素")
		}
	}

	a.resetLayer()
	if a.BasePatch == nil || a.BasePatch.W != a.Sel.W || a.BasePatch.H != a.Sel.H {
		t.Fatal("重新框选后没有重建底色层")
	}
	for _, p := range a.BasePatch.Pix {
		if p != 0 {
			t.Fatal("重新框选后旧底色被带过来了")
		}
	}
}
