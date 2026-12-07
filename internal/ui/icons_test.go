package ui

import (
	"testing"

	"sketchshot/internal/core"
)

// 工具条上每个工具都必须有对应的 Material 字形，动作按钮同理。
func TestToolbarGlyphsExist(t *testing.T) {
	for _, tool := range core.ToolOrder {
		name := toolGlyphName(tool)
		if name == "" {
			t.Fatalf("%s 没有对应图标", tool.Name())
		}
		if len(glyphByName(name)) == 0 {
			t.Fatalf("%s 的图标字形 %q 不存在", tool.Name(), name)
		}
	}
	for _, name := range []string{
		"undo_outlined", "redo_outlined", "content_copy_outlined", "save_alt_outlined",
		"push_pin_outlined", "delete_outline_outlined", "close_outlined", "palette_outlined",
		"line_weight_outlined", "opacity_outlined", "tune_outlined",
	} {
		if len(materialGlyphs[name]) == 0 {
			t.Fatalf("缺少字形 %q", name)
		}
	}
}

// 每个工具图标都要真的画出像素，不能因为轮廓方向或数据错误变成空白。
func TestToolIconsRenderSomething(t *testing.T) {
	for _, tool := range core.ToolOrder {
		im := core.NewImage(32, 32)
		drawToolIcon(im, tool, 16, 16, 20, core.RGB(0, 0, 0))
		ink := 0
		for y := 0; y < 32; y++ {
			for x := 0; x < 32; x++ {
				if im.At(x, y).A > 30 {
					ink++
				}
			}
		}
		if ink < 30 {
			t.Errorf("%s 图标只画出 %d 个像素", tool.Name(), ink)
		}
	}
}
