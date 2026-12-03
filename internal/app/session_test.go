package app

import (
	"testing"
	"time"

	"sketchshot/internal/core"
)

// 模拟一次完整会话：连画 20 笔、放 5 个序号、撤销重做，确认不会越画越慢。
func TestLongSessionStaysFast(t *testing.T) {
	a := newTestApp(t)
	start := time.Now()

	for s := 0; s < 20; s++ {
		a.Tool = core.ToolPen
		a.Width = 6
		ox := 550 + float64(s*20)
		oy := 350 + float64(s*12)
		a.beginAnnotation(core.Pt{X: ox, Y: oy}, 0.5, true)
		for i := 0; i < 120; i++ {
			a.PointerMove(core.Pt{X: ox + float64(i*3), Y: oy + float64(i%17)}, 0.7, true)
			a.Commit()
		}
		a.PointerUp(core.Pt{X: ox + 360, Y: oy}, 0.3, true)
	}

	for n := 0; n < 5; n++ {
		a.Tool = core.ToolNumber
		a.beginAnnotation(core.Pt{X: 620 + float64(n*70), Y: 520}, 1, false)
	}

	for i := 0; i < 5; i++ {
		a.Undo()
	}
	for i := 0; i < 3; i++ {
		a.RedoLast()
	}
	el := time.Since(start)
	t.Logf("20 笔(2400 帧)+5 序号+5 撤销+3 重做：总 %v，items=%d", el, len(a.Items))
	if el > 3*time.Second {
		t.Fatalf("会话耗时 %v 过长", el)
	}
}
