package main

import (
	"crypto/sha256"
	"fmt"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"omnicode/internal/editor"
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

func BenchmarkLargeEditor(b *testing.B) {
	for _, sample := range []struct{ name, text string }{
		{"generated.go", strings.Repeat("var result = calculate(123, true) // generated\n", 50000)},
		{"compact.json", "[" + strings.Repeat("123,", 25000) + "0]"},
	} {
		b.Run(sample.name, func(b *testing.B) {
			view := func(d *document) *ui.Tester {
				return ui.NewTester(func(c *ui.Context) { editor.View(c.Key("bench"), d.state).Fill().AutoFocus() }, 980, 650)
			}
			b.Run("Open", func(b *testing.B) {
				for b.Loop() {
					v := view(newDocument(sample.name, sample.text))
					v.Close()
				}
			})
			b.Run("PreparedFrame", func(b *testing.B) {
				for b.Loop() {
					b.StopTimer()
					d := newDocument(sample.name, sample.text)
					d.state.Prepare()
					b.StartTimer()
					v := view(d)
					v.Close()
				}
			})
			d := newDocument(sample.name, sample.text)
			v := view(d)
			defer v.Close()
			v.ClickAt(180, 25)
			b.Run("Move", func(b *testing.B) {
				for b.Loop() {
					v.Move(200, 40)
				}
			})
			b.Run("Scroll", func(b *testing.B) {
				for b.Loop() {
					v.Scroll(200, 40, 0, 40)
				}
			})
			b.Run("Type", func(b *testing.B) {
				for b.Loop() {
					v.Type("a")
				}
			})
		})
	}
}

// Simulate one idle file-watcher pass over four unchanged 2 MiB tabs.
func BenchmarkUnchangedTabs(b *testing.B) {
	root := b.TempDir()
	data := []byte(strings.Repeat("line 01\n", 1<<18))
	var reads []documentRead
	for i := 0; i < 4; i++ {
		path := filepath.Join(root, fmt.Sprintf("tab%d.txt", i))
		if err := os.WriteFile(path, data, 0600); err != nil {
			b.Fatal(err)
		}
		reads = append(reads, documentRead{path: path, hash: sha256.Sum256(data)})
	}
	files := newApp("").documentRefresh.files
	b.ReportAllocs()
	for b.Loop() {
		if updates := files.readDocumentUpdates(reads); len(updates) != 0 {
			b.Fatal("unexpected reload")
		}
	}
}
