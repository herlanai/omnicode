package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	native "github.com/herlanai/omnigo/omniui/baseui"
	"omnicode/internal/desktop"
	"omnicode/internal/ui"
)

func TestNativeFileIconActions(t *testing.T) {
	if os.Getenv("OMNICODE_ICONS_NATIVE_TEST") != "1" {
		t.Skip("requires macOS window server")
	}
	root := t.TempDir()
	put(t, filepath.Join(root, "README.md"), "example")
	done := make(chan error, 1)
	desktop.RunOnMain(func() {
		a := newApp(root)
		started, checked := false, false
		finish := func(err error) { a.closeGit(); a.closeIntelligence(); a.win.Destroy(); done <- err }
		a.win = desktop.NewWindow(desktop.WindowOptions{Title: "Explorer icons", Width: 1100, Height: 650, TitleBarStyle: desktop.TitleBarHiddenInset, TrafficLightPosition: &desktop.Point{X: 12, Y: 11}, TitleBarHeight: 40, Content: func(c *ui.Context) {
			a.view(c)
			rt := c.Runtime()
			if !started {
				started = true
				time.AfterFunc(100*time.Millisecond, func() {
					desktop.RunOnMain(func() {
						var rect native.Rect
						for _, node := range rt.Surface.Accessibility() {
							if node.Role == "text" && node.Label == "README.md" {
								rect, _ = rt.Surface.VisibleBounds(node.ID)
								break
							}
						}
						if rect.W == 0 {
							finish(fmt.Errorf("file not visible"))
							return
						}
						click := func(kind string, button int) error {
							return rt.Pointer(native.PointerEvent{Kind: kind, Button: button, X: rect.X - 14, Y: rect.Y + rect.H/2})
						}
						var menu bool
						rt.Surface.SetContextMenuPresenter(func(items []native.MenuItem, x, y float64) bool {
							for _, item := range items {
								if item.Label == "重命名…" {
									menu = true
								}
							}
							return true
						})
						for _, button := range []int{1, 0} {
							for _, kind := range []string{"down", "up"} {
								if err := click(kind, button); err != nil {
									finish(err)
									return
								}
							}
						}
						if !menu {
							finish(fmt.Errorf("icon missed file context menu"))
							return
						}
						a.win.Invalidate()
					})
				})
			} else if !checked && a.current() != nil {
				checked = true
				time.AfterFunc(50*time.Millisecond, func() {
					desktop.RunOnMain(func() {
						if a.current().name != "README.md" || rt.TextInput("x") != nil || a.current().state.Buffer.String() != "xexample" {
							finish(fmt.Errorf("editor lost focus after icon click"))
							return
						}
						finish(nil)
					})
				})
			}
		}})
		a.win.Show()
	})
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(8 * time.Second):
		t.Fatal("file icon click timed out")
	}
}
