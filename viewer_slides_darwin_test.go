//go:build darwin

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"omnicode/internal/desktop"
	"omnicode/internal/ui"
)

func TestMain(m *testing.M) {
	if os.Getenv("OMNICODE_SEARCH_NATIVE_TEST") == "" && os.Getenv("OMNICODE_ICONS_NATIVE_TEST") == "" && os.Getenv("OMNICODE_LARGE_NATIVE_TEST") == "" && os.Getenv("OMNICODE_BLAME_NATIVE_TEST") == "" && os.Getenv("OMNICODE_AI_BACKUP_NATIVE_TEST") == "" && os.Getenv("OMNICODE_PPTX_NATIVE_TEST") == "" && os.Getenv("OMNICODE_WEB_NATIVE_TEST") == "" && os.Getenv("OMNICODE_TERMINAL_NATIVE_TEST") == "" && os.Getenv("OMNICODE_AI_NATIVE_TEST") == "" {
		os.Exit(m.Run())
	}
	done := make(chan int, 1)
	desktop.NewWindow(desktop.WindowOptions{Title: "omnicode native tests", Width: 200, Height: 100, Content: func(c *ui.Context) { ui.Text(c, "Native integration tests") }})
	desktop.App.OnStarted(func() { go func() { done <- m.Run(); desktop.App.Quit() }() })
	if err := desktop.App.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(<-done)
}

// Opt-in because this opens native macOS windows and uses the window server.
func TestQuickLookNativePreview(t *testing.T) {
	path := os.Getenv("OMNICODE_PPTX_NATIVE_TEST")
	if path == "" {
		t.Skip("requires a macOS window session and a real PPTX fixture")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp("")
	a.open(abs)
	if a.current() == nil {
		t.Fatal(a.notice)
	}
	result := make(chan error, 1)
	desktop.App.WhenReady(func() {
		a.win = desktop.NewWindow(desktop.WindowOptions{Title: "omnicode preview test", TitleBarStyle: desktop.TitleBarHiddenInset, TrafficLightPosition: &desktop.Point{X: 12, Y: 11}, Width: 900, Height: 600, Content: ui.View(a.view)})
		v := a.current().slides
		go func() {
			time.Sleep(2 * time.Second)
			var err error
			desktop.RunOnMain(func() {
				if v.pane == nil || v.window != nil {
					err = fmt.Errorf("inline preview missing or unexpectedly opened a window: %s", v.previewError)
					return
				}

			})
			desktop.RunOnMain(func() { a.newFile(); a.win.Invalidate() })
			time.Sleep(150 * time.Millisecond)
			desktop.RunOnMain(func() {
				if pane, ok := v.pane.(*nativeSlidePane); ok && pane.preview.Visible() {
					err = fmt.Errorf("preview covers another tab")
				}
				a.active = 0
				a.win.Invalidate()
			})
			time.Sleep(150 * time.Millisecond)

			desktop.RunOnMain(func() {
				if pane, ok := v.pane.(*nativeSlidePane); ok {
					if !pane.preview.Visible() {
						err = fmt.Errorf("preview not restored after tab switch")
					}
					if pane.last.X < a.sidebarWidth+42 || pane.last.Y < 140 || pane.last.W <= 0 || pane.last.H <= 0 {
						err = fmt.Errorf("preview outside document region: %+v", pane.last)
					}
				}
				a.closeDoc(0)
				if v.pane != nil {
					err = fmt.Errorf("inline preview not released on tab close")
				}
				if v.window != nil {
					v.window.Destroy()
				}
				if v.window != nil && err == nil {
					err = fmt.Errorf("preview not released")
				}
				a.win.Destroy()
				result <- err
			})
		}()
	})
	if err = <-result; err != nil {
		t.Fatal(err)
	}
}
