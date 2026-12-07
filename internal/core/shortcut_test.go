package core

import "testing"

// 工具条上四个常用工具必须用单字母直接切换：画笔 B / 橡皮 E / 液化 L / 网点 P。
func TestToolbarShortcuts(t *testing.T) {
	want := map[Tool]byte{
		ToolPen:     'B',
		ToolEraser:  'E',
		ToolLiquify: 'L',
		ToolTone:    'P',
	}
	for tool, key := range want {
		if got := tool.Shortcut(); got != key {
			t.Errorf("%s 快捷键 = %q，期望 %q", tool.Name(), got, key)
		}
	}
}

// 椭圆是形状工具、不在工具条上；键位必须是 O，不能和橡皮的 E 冲突。
func TestEllipseShortcutIsO(t *testing.T) {
	if got := ToolEllipse.Shortcut(); got != 'O' {
		t.Fatalf("椭圆快捷键 = %q，期望 O", got)
	}
}

// 所有工具的键位必须唯一，避免按一个键只能选中排在前面的那个。
func TestToolShortcutsUnique(t *testing.T) {
	seen := map[byte]Tool{}
	for tool := Tool(0); tool < toolCount; tool++ {
		key := tool.Shortcut()
		if key == 0 {
			continue
		}
		if prev, ok := seen[key]; ok {
			t.Errorf("%q 同时绑定 %s 与 %s", key, prev.Name(), tool.Name())
		}
		seen[key] = tool
	}
	// ToolOrder 里的工具都必须有键位，键盘才能切到。
	for _, tool := range ToolOrder {
		if tool.Shortcut() == 0 {
			t.Errorf("%s 没有快捷键", tool.Name())
		}
	}
}
