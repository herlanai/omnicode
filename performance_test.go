package main

import (
	"fmt"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"omnicode/internal/ui"
)

// Includes opening a 7.4 MB document, the real app tree, CPU rendering and PNG
// encoding. Fonts and process startup are warm; this is not input-to-screen latency.
func BenchmarkLargeDocumentFirstImage(b *testing.B) {
	root := b.TempDir()
	path := filepath.Join(root, "document.txt")
	var content strings.Builder
	for i := 0; i < 100000; i++ {
		fmt.Fprintf(&content, "line %06d — editor benchmark: the quick brown fox jumps over the lazy dog\n", i)
	}
	if err := os.WriteFile(path, []byte(content.String()), 0600); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a := newApp(root)
		a.open(path)
		v := ui.NewTester(a.view, 1440, 900)
		if err := png.Encode(io.Discard, v.Image()); err != nil {
			b.Fatal(err)
		}
		v.Close()
		a.closeIntelligence()
		a.closeGit()
	}
}
