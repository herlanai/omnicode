package main

import (
	"image/color"
	"image/png"
	ui "omnicode/internal/ui"
	"os"
	"path/filepath"
	"testing"
)

// Rendering is checked in the actual application tree, so an editor's default
// field background cannot silently replace the application's document canvas.
func TestWorkspacePreservesDocumentCanvas(t *testing.T) {
	for _, mode := range []string{"浅色", "深色"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "main.go")
			put(t, path, "package main\n\nfunc main() {\n    println(\"hello\")\n}\n")
			a := newApp(root)
			a.prefs.Theme = mode
			a.applyAppearance()
			a.open(path)
			view := ui.NewTester(a.view, 1440, 900)
			defer view.Close()
			img := view.Image()
			got := color.NRGBAModel.Convert(img.At(1000, 300)).(color.NRGBA)
			if got != a.theme.Background.NRGBA() {
				t.Fatalf("document canvas=%v want=%v", got, a.theme.Background.NRGBA())
			}
			tabStrip := color.NRGBAModel.Convert(img.At(1000, 60)).(color.NRGBA)
			if tabStrip != a.theme.Sidebar.NRGBA() {
				t.Fatalf("tab strip=%v want=%v", tabStrip, a.theme.Sidebar.NRGBA())
			}
			if os.Getenv("OMNICODE_STYLE_SCREENSHOT") != "" {
				name := "light"
				if mode == "深色" {
					name = "dark"
				}
				if err := os.MkdirAll("artifacts/style-restored", 0755); err != nil {
					t.Fatal(err)
				}
				f, err := os.Create("artifacts/style-restored/" + name + ".png")
				if err != nil {
					t.Fatal(err)
				}
				err = png.Encode(f, img)
				f.Close()
				if err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
