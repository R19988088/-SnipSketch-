package winui

import (
	"testing"
	"unsafe"
)

// TestLogContextMatchesWintabLayout 锁住 LOGCONTEXTW 的字段偏移。
// 名宽写错（A 的 40 字节 vs W 的 80 字节）或少写 lcPktRate 都不会编译失败，
// 只会让驱动收到一个全空的上下文——远端原版 Wacom 驱动表现为 PktData=0、
// 整笔 0 包，极难从日志反推。
func TestLogContextMatchesWintabLayout(t *testing.T) {
	var lc logContext
	if got := unsafe.Sizeof(lc); got != 212 {
		t.Fatalf("LOGCONTEXTW 大小 = %d，期望 212", got)
	}
	if got := unsafe.Offsetof(lc.PktRate); got != 100 {
		t.Fatalf("lcPktRate 偏移 = %d，期望 100", got)
	}
	if got := unsafe.Offsetof(lc.PktData); got != 104 {
		t.Fatalf("lcPktData 偏移 = %d，期望 104", got)
	}
	if got := unsafe.Offsetof(lc.OutExtX); got != 160 {
		t.Fatalf("lcOutExtX 偏移 = %d，期望 160", got)
	}
}
