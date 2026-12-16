package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	native "github.com/herlanai/omnigo/omniui/baseui"
	"omnicode/internal/desktop"
	"omnicode/internal/editor"
	"omnicode/internal/ui"
)

func TestBlameNativeWindowMenu(t *testing.T) {
	if os.Getenv("OMNICODE_BLAME_NATIVE_TEST") != "1" {
		t.Skip("requires macOS window server")
	}
	_, project := gitTestRepo(t)
	source := strings.Repeat("sample\n", 120)
	gitWrite(t, project.Path, "demo.txt", source)
	gitOK(t, project.Path, "add", ".")
	gitOK(t, project.Path, "commit", "-m", "demo")
	done := make(chan error, 1)
	desktop.RunOnMain(func() {
		d := newDocument("demo.txt", source)
		d.path = filepath.Join(project.Path, d.name)
		d.startBlame(blameRef{}, blameOptions{}, time.Time{})
		a := &app{}
		var w *desktop.Window
		scheduled := false
		w = desktop.NewWindow(desktop.WindowOptions{Title: "Annotation menu test", Width: 800, Height: 480, TitleBarStyle: desktop.TitleBarHiddenInset, TrafficLightPosition: &desktop.Point{X: 12, Y: 11}, Content: func(c *ui.Context) {
			a.bindBlame(c, d)
			ui.Column(c).Fill().Children(func() {
				childTitlebar(c, "Annotation menu test", nil)
				editor.View(c.Key("sample"), d.state).Fill().AutoFocus()
			})
			if scheduled || d.state.AnnotationMenu == nil {
				return
			}
			scheduled = true
			rt := c.Runtime()
			time.AfterFunc(80*time.Millisecond, func() {
				desktop.RunOnMain(func() {
					defer w.Destroy()
					var items []native.MenuItem
					rt.Surface.SetContextMenuPresenter(func(menu []native.MenuItem, x, y float64) bool { items = menu; return true })
					d.state.Select(0, 6)
					if err := rt.Pointer(native.PointerEvent{Kind: "down", Button: 1, X: 35, Y: 72}); err != nil {
						done <- err
						return
					}
					if len(items) != 11 || items[0].Label != "Close Annotations" || items[1].Label != "Show Diff" || len(items[2].Children) != 3 || !items[6].Disabled {
						done <- fmt.Errorf("incorrect native menu: %v", items)
						return
					}
					items[0].Action()
					w.Invalidate()
					if d.blame != nil || !strings.HasSuffix(rt.Surface.Focused(), "/code/input") || d.state.SelectedText() != "sample" {
						done <- fmt.Errorf("close lost selection or focus: %s", rt.Surface.Focused())
						return
					}
					done <- nil
				})
			})
		}})
	})
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("native menu timeout")
	}
}
