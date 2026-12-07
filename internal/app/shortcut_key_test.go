package app

import (
	"testing"

	"sketchshot/internal/core"
)

// 只保留四个工具快捷键：B 画笔、E 橡皮、L 液化、P 网点。
func TestOnlyFourToolShortcuts(t *testing.T) {
	a := newTestApp(t)
	a.Tool = core.ToolSelect
	for _, b := range []byte{'V', 'J', 'D', 'G', 'T', 'K', 'N', 'U', 'R', 'A', 'S', 'M', 'W', 'F', 'H', 'O'} {
		before := a.Tool
		if a.KeyTool(b) {
			t.Errorf("%c 不应再触发工具切换", b)
		}
		if a.Tool != before {
			t.Errorf("%c 把工具从 %s 改成了 %s", b, before.Name(), a.Tool.Name())
		}
	}
	if !a.KeyTool('E') || a.Tool != core.ToolEraser {
		t.Fatalf("E 没有切到橡皮，当前 %s", a.Tool.Name())
	}
	if !a.KeyTool('l') || a.Tool != core.ToolLiquify {
		t.Fatalf("l 没有切到液化，当前 %s", a.Tool.Name())
	}
	if !a.KeyTool('P') || a.Tool != core.ToolTone {
		t.Fatalf("P 没有切到网点，当前 %s", a.Tool.Name())
	}
	if !a.KeyTool('b') || a.Tool != core.ToolPen {
		t.Fatalf("b 没有回到默认画笔，当前 %s", a.Tool.Name())
	}
}

// 画笔模式下 B 依次换下一支画笔：画笔 → 混合画笔 → 铅笔 → 画笔。
func TestBrushKeyCyclesBrushes(t *testing.T) {
	a := newTestApp(t)
	a.Tool = core.ToolPen
	a.lastBrush = core.ToolPen
	for _, want := range []core.Tool{core.ToolMix, core.ToolPencil, core.ToolPen} {
		if !a.KeyTool('B') {
			t.Fatal("B 没有响应")
		}
		if a.Tool != want {
			t.Fatalf("B 切到 %s，期望 %s", a.Tool.Name(), want.Name())
		}
		if a.lastBrush != want {
			t.Fatalf("lastBrush = %s，期望 %s", a.lastBrush.Name(), want.Name())
		}
	}
}

// 其他工具下 B 切回最后选择的那支画笔（不是固定画笔）。
func TestBrushKeyReturnsLastBrush(t *testing.T) {
	a := newTestApp(t)
	a.Tool = core.ToolPencil
	a.lastBrush = core.ToolPencil
	for _, other := range []core.Tool{core.ToolEraser, core.ToolTone, core.ToolBucket, core.ToolLiquify, core.ToolSelect} {
		a.Tool = other
		if !a.KeyTool('b') {
			t.Fatalf("%s 下 B 没有响应", other.Name())
		}
		if a.Tool != core.ToolPencil {
			t.Fatalf("%s 下 B 切到 %s，期望上次的铅笔", other.Name(), a.Tool.Name())
		}
	}
}

// 混合画笔也算画笔；从混合画笔按 B 继续换铅笔。
func TestBrushKeyFromMix(t *testing.T) {
	a := newTestApp(t)
	a.Tool = core.ToolMix
	a.lastBrush = core.ToolMix
	if !a.KeyTool('B') || a.Tool != core.ToolPencil {
		t.Fatalf("混合画笔按 B 后当前 %s", a.Tool.Name())
	}
}
