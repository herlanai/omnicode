package markdown

import (
	ui "omnicode/internal/ui"
	"strings"
	"testing"
)

// These include composition, native layout, paint and RGBA snapshot at 800x1000.
func BenchmarkMarkdownDocumentFrame(b *testing.B) {
	source := strings.Repeat("## Section\n\nA **bold** paragraph with [link](https://example.com), `code`, and 中文文本.\n\n", 500)
	t := ui.NewTester(func(c *ui.Context) { ui.Scroll(c).Fill().Children(func() { View(c, source, nil) }) }, 800, 1000)
	t.Frame()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		t.Frame()
	}
}
func BenchmarkMarkdownStreamingFrame(b *testing.B) {
	source := strings.Repeat("Paragraph **bold** and 中文文本 with [link](https://example.com).\n\n", 500)
	n := 0
	t := ui.NewTester(func(c *ui.Context) { ui.Scroll(c).Fill().Children(func() { View(c, source[:n], nil) }) }, 800, 1000)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		n += 16
		if n > len(source) {
			n = 16
		}
		t.Frame()
	}
}
