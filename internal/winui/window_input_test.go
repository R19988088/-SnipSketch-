package winui

import "testing"

// 悬停包（笔或鼠标）不能刷新 lastPointerAt；否则鼠标消息会被 80ms 去重一直挡掉，
// 表现就是笔碰过以后鼠标点不中画笔、也拖不动尺寸。
func TestPointerHoverDoesNotBlockMouse(t *testing.T) {
	var w Window
	w.notePointerActivity(false)
	if !w.lastPointerAt.IsZero() {
		t.Fatal("悬停不应该挡鼠标消息")
	}
	w.notePointerActivity(true)
	if w.lastPointerAt.IsZero() {
		t.Fatal("按下/拖动时必须记录时间用于去重")
	}
}
