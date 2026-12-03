package core

import "testing"

// TestRenderItemBucketUsesTolerance 确认重放油漆桶时读 Item 里记录的容差，
// 而不是永远用默认 0.06。
func TestRenderItemBucketUsesTolerance(t *testing.T) {
	mk := func() *Image {
		im := NewImage(64, 32)
		// 右半透明通道 160，与左半（0）的距离约 0.098：跨过 0.06，但没跨过 0.2。
		for y := 0; y < 32; y++ {
			for x := 32; x < 64; x++ {
				im.Set(x, y, Color{A: 160})
			}
		}
		return im
	}
	ink := RGB(255, 0, 0)

	// 默认（未记录）：容差 0.06，只吃到左半
	l1 := mk()
	it1 := Item{Tool: ToolBucket, Start: Pt{X: 0, Y: 0}, Color: ink}
	RenderItem(&it1, l1, nil, nil)
	if it1.Box.W != 32 {
		t.Fatalf("默认容差 Box.W=%d，期望 32", it1.Box.W)
	}

	// 记录 0.2：整幅都吃进来
	l2 := mk()
	it2 := Item{Tool: ToolBucket, Start: Pt{X: 0, Y: 0}, Color: ink, BucketTol: 0.2, BucketSet: true}
	RenderItem(&it2, l2, nil, nil)
	if it2.Box.W != 64 {
		t.Fatalf("容差 0.2 时 Box.W=%d，期望 64", it2.Box.W)
	}
}
