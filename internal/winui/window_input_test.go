package winui

import "testing"

// Pointer 路径拥有接触时，成对的 WM_MOUSE* 全是兼容副本；
// 不能靠 80ms 时间窗口去重，否则漏一个包就多落一次墨。
func TestMouseMessagesIgnorePointerOwner(t *testing.T) {
	var w Window
	w.pointerDown = true
	if w.mouseMessageAllowed(wmLButtonDown) || w.mouseMessageAllowed(wmMouseMove) || w.mouseMessageAllowed(wmLButtonUp) {
		t.Fatal("Pointer 接触期间所有鼠标消息都必须忽略")
	}
	w.pointerDown = false
	if !w.mouseMessageAllowed(wmLButtonDown) {
		t.Fatal("没有 Pointer 接触时鼠标按下应走兜底路径")
	}
}

// 一个鼠标笔画只能有一个 down 和一个 up；重复消息不能再次起笔/收笔。
func TestMouseStrokeAcceptsOneDownAndUp(t *testing.T) {
	var w Window
	if !w.mouseMessageAllowed(wmLButtonDown) {
		t.Fatal("第一个鼠标按下应允许")
	}
	w.strokeOn = true
	if w.mouseMessageAllowed(wmLButtonDown) {
		t.Fatal("笔画已开始时第二个鼠标按下必须忽略")
	}
	if !w.mouseMessageAllowed(wmLButtonUp) {
		t.Fatal("笔画进行中鼠标抬笔应允许")
	}
	w.strokeOn = false
	if w.mouseMessageAllowed(wmLButtonUp) {
		t.Fatal("笔画结束后重复的鼠标抬笔必须忽略")
	}
}
