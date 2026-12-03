package core

import "testing"

// 直接盖一个章，确认 stampAt 本身写遮罩。
func TestStampAtWrites(t *testing.T) {
	m := NewMask(64, 64)
	s := NewStroke(m, nil, 0, 0, BrushInk, RGBA(0, 0, 0, 255), 6, DefaultPressureSettings(), 1)
	s.stampAt(32, 32, 2, 1)
	if m.At(32, 32) == 0 {
		t.Fatalf("章心没写上: 32,32=%d", m.At(32, 32))
	}
	t.Logf("center=%d left=%d right=%d up=%d down=%d",
		m.At(32, 32), m.At(31, 32), m.At(33, 32), m.At(32, 31), m.At(32, 33))
}
