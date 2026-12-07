package winui

import (
	"encoding/binary"
	"testing"
	"unsafe"
)

// TestWintabPressureDecodePerBackend 锁住两条驱动的压力偏移：
// 官方 Wacom 的私有包在 word 11，OTD 桥严格按紧凑 PktData 写在 PACKET.Pressure（偏移 24）。
// 两边用同一个偏移会表现成“有包但压力恒 0”，正是 OTD 模式最容易踩的坑。
func TestWintabPressureDecodePerBackend(t *testing.T) {
	buf := make([]byte, 256)
	binary.LittleEndian.PutUint32(buf[24:], 12345)
	binary.LittleEndian.PutUint32(buf[44:], 6789)
	binary.LittleEndian.PutUint32(buf[12:], 1) // OTD pkButtons 低位
	binary.LittleEndian.PutUint32(buf[28:], 1) // Wacom w7 笔尖接触

	old := wintabBackend
	defer func() { wintabBackend = old }()

	wintabBackend = "otd"
	binary.LittleEndian.PutUint32(buf[0:], 0)
	if got := wtDecodePacket(&buf[0]); got.Pressure != 12345 || !got.Down || !got.Near {
		t.Fatalf("OTD 解码 = pressure %d down %v near %v，期望 12345/true/true", got.Pressure, got.Down, got.Near)
	}
	wintabBackend = "wacom"
	binary.LittleEndian.PutUint32(buf[0:], 1)
	if got := wtDecodePacket(&buf[0]); got.Pressure != 6789 || !got.Down || !got.Near {
		t.Fatalf("Wacom 解码 = pressure %d down %v near %v，期望 6789/true/true", got.Pressure, got.Down, got.Near)
	}
}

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
