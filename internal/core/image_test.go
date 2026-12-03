package core

import "testing"

func TestBlendSemiTransparentOverOpaque(t *testing.T) {
	im := NewImage(20, 20)
	im.Fill(RGB(255, 255, 255))
	im.Blend(10, 10, RGBA(42, 124, 242, 254))
	c := im.At(10, 10)
	if c.R > 60 || c.G > 140 || c.B < 200 {
		t.Fatalf("半透明合成结果不对: %+v", c)
	}
	if c.A != 255 {
		t.Fatalf("不透明底图合成后 alpha 应保持 255: %+v", c)
	}
}

func TestBlendOpaque(t *testing.T) {
	im := NewImage(20, 20)
	im.Fill(RGB(255, 255, 255))
	im.Blend(10, 10, RGBA(42, 124, 242, 255))
	c := im.At(10, 10)
	if c.R != 42 || c.G != 124 || c.B != 242 {
		t.Fatalf("不透明合成结果不对: %+v", c)
	}
}
