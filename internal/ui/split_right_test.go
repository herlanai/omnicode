package ui

import (
	"math"
	"testing"
)

func TestSplitReusedSlotChangesSizingMode(t *testing.T) {
	mode := 0
	pixels, percent, right := float32(120), float32(60), float32(180)
	v := NewTester(func(c *Context) {
		first := func() { Text(c, "first") }
		second := func() { Text(c, "second") }
		switch mode {
		case 0:
			Split(c, &pixels, first, second).Fill()
		case 1:
			SplitPercent(c, &percent, first, second).Fill()
		case 2:
			SplitRight(c, &right, first, second).Fill()
		}
	}, 600, 240)
	defer v.Close()
	for _, tc := range []struct {
		mode int
		x    float32
	}{{0, 121}, {1, 360.4}, {2, 420}, {0, 121}, {2, 420}, {1, 360.4}} {
		mode = tc.mode
		v.Frame()
		r, ok := v.Find("second")
		if !ok || math.Abs(float64(r.X-tc.x)) > .01 {
			t.Fatalf("mode %d: got %+v want X=%v", mode, r, tc.x)
		}
	}
}

func TestSplitRightPreservesDesiredWidthAcrossClamping(t *testing.T) {
	width := float32(240)
	v := NewTester(func(c *Context) {
		SplitRight(c, &width, func() { Text(c, "first") }, func() { Text(c, "second") }).Fill()
	}, 600, 240)
	defer v.Close()
	for _, extent := range []int{800, 100, 600} {
		v.Runtime.SetSize(float32(extent), 240)
		v.Runtime.Surface.Resize(extent, 240)
		v.Frame()
		r, _ := v.Find("second")
		if width != 240 {
			t.Fatalf("layout overwrote width preference: %v", width)
		}
		if extent >= 600 && math.Abs(float64(r.X)-float64(extent-240)) > .01 {
			t.Fatalf("right pane moved: %+v", r)
		}
	}
}
