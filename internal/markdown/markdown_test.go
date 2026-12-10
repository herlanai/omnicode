package markdown

import (
	ui "omnicode/internal/ui"
	"strings"
	"testing"
)

func TestHeadingNavigationScrollsNativeViewOnce(t *testing.T) {
	options := Options{}
	source := "# 开头\n\n" + strings.Repeat("paragraph text\n\n", 40) + "# 目标标题\n\nend"
	v := ui.NewTester(func(c *ui.Context) {
		ui.Scroll(c).FillWidth().Height(240).Children(func() { View(c, source, &options) })
	}, 500, 260)
	defer v.Close()
	options.Anchor = "目标标题"
	options.AnchorVersion++
	v.Frame()
	found := false
	for _, item := range v.Runtime.Surface.Accessibility() {
		if item.Role == "heading" && strings.Contains(item.Label, "目标标题") {
			found = true
			if item.Bounds.Y < 0 || item.Bounds.Y >= 240 {
				t.Fatalf("heading not revealed: %+v", item.Bounds)
			}
		}
	}
	if !found {
		t.Fatal("missing native heading")
	}
	v.Scroll(200, 100, 0, -10000)
	v.Frame()
	for _, item := range v.Runtime.Surface.Accessibility() {
		if item.Role == "heading" && strings.Contains(item.Label, "开头") && item.Bounds.Y != 0 {
			t.Fatalf("navigation repeated after manual scroll: %+v", item.Bounds)
		}
	}
}
