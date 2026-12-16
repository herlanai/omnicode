package main

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"omnicode/internal/ui"
)

func TestFileSymbols(t *testing.T) {
	for path, want := range map[string]string{"src/go.mod": "package", "go.sum": "shield-check", "src/main.go": "go", "README.MD": "markdown", "demo.PY": "python", "go.work.sum": "shield-check", ".env.local": "file-key", "Dockerfile.dev": "ship", "package.json": "package", "data.json": "braces", "unknown.zzz": ""} {
		if got := symbolForFile(path).name; got != want {
			t.Errorf("%s: got %q, want %q", path, got, want)
		}
	}
	for k, s := range fileSymbols {
		for _, color := range []ui.Color{s.tint.light, s.tint.dark} {
			img, err := s.source().Rasterize(14, 14, color.NRGBA(), 0)
			if err != nil {
				t.Fatal(k, err)
			}
			visible := 0
			for y := 0; y < 14; y++ {
				for x := 0; x < 14; x++ {
					if _, _, _, a := img.At(x, y).RGBA(); a != 0 {
						visible++
					}
				}
			}
			if visible < 10 {
				t.Errorf("empty symbol for %s", k)
			}
		}
	}
}

func TestExplorerFileIcons(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"go.mod", "go.sum", "main.go", "README.md", "server.py", "app.js", "index.ts", "component.vue", "code.cpp", "style.css", "example.json", "Dockerfile", "config.yaml", "demo.php", "unknown.xyz"} {
		put(t, filepath.Join(root, name), "")
	}
	for _, theme := range []string{"浅色", "深色"} {
		a := newApp(root)
		a.prefs.Theme = theme
		a.applyAppearance()
		v := ui.NewTester(a.view, 1100, 750)
		defer v.Close()
		if dir := os.Getenv("OMNICODE_ICON_PREVIEW"); dir != "" {
			f, err := os.Create(filepath.Join(dir, theme+".png"))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(f, v.Image().SubImage(image.Rect(0, 0, 300, 665)))
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
		for _, width := range []int{1100, 1440} {
			v.SetSize(width, 750)
			var x float32
			for _, name := range []string{"go.mod", "go.sum", "main.go", "README.md", "server.py", "unknown.xyz"} {
				var found bool
				for _, node := range v.Runtime.Surface.Accessibility() {
					if node.Role != "text" || node.Label != name {
						continue
					}
					row, ok := v.Find(node.ID)
					if !ok || row.W <= 0 || x != 0 && row.X != x {
						t.Fatalf("misaligned %s %v, want x %g", name, row, x)
					}
					x = row.X
					found = true
					break
				}
				if !found {
					t.Fatal("missing", name)
				}
			}
		}
	}
}
