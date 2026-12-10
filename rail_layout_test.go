package main

import (
	"image/color"
	"testing"

	"omnicode/internal/ui"
)

func TestRailAndShellInsetRemainStableAcrossCollapse(t *testing.T) {
	for _, width := range []int{800, 1500} {
		a := newApp(t.TempDir())
		v := ui.NewTester(a.view, width, 850)
		initial := aiLayoutBounds(t, v, "定时任务")
		for _, schedules := range []bool{false, true} {
			a.schedules.open = schedules
			for _, expanded := range []bool{true, false, true, false} {
				a.sidebar = expanded
				v.Frame()
				button := aiLayoutBounds(t, v, "定时任务")
				if button != initial {
					t.Fatalf("width %d schedules %v expanded %v: rail button moved: %+v -> %+v", width, schedules, expanded, initial, button)
				}
				// Both states reserve the same six pixels between the 42px
				// activity rail and the content, including below the corner.
				got := color.NRGBAModel.Convert(v.Image().At(45, 200)).(color.NRGBA)
				if want := a.theme.Surface.NRGBA(); got != want {
					t.Fatalf("width %d schedules %v expanded %v: shell inset = %v, want %v", width, schedules, expanded, got, want)
				}
			}
		}
		v.Close()
	}
}
