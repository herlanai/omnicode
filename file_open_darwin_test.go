package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"omnicode/internal/desktop"
	"omnicode/internal/ui"
)

func TestLargeNativeWindow(t *testing.T) {
	if os.Getenv("OMNICODE_LARGE_NATIVE_TEST") != "1" {
		t.Skip("requires macOS window server")
	}
	root := t.TempDir()
	path := filepath.Join(root, "compact.json")
	source := "[" + strings.Repeat("123,", 25000) + "0]"
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	desktop.RunOnMain(func() {
		a := newApp(root)
		a.newFile()
		started, checked := false, false
		a.win = desktop.NewWindow(desktop.WindowOptions{Title: "Large editor test", Width: 1100, Height: 650, TitleBarStyle: desktop.TitleBarHiddenInset, TrafficLightPosition: &desktop.Point{X: 12, Y: 11}, TitleBarHeight: 40, Content: func(c *ui.Context) {
			a.view(c)
			rt := c.Runtime()
			if !started {
				started = true
				time.AfterFunc(80*time.Millisecond, func() {
					desktop.RunOnMain(func() {
						previous := a.current()
						a.requestOpen(path)
						if err := rt.TextInput("x"); err != nil || a.current() != previous || previous.state.Buffer.String() != "x" {
							done <- fmt.Errorf("input during load failed: %v", err)
							return
						}
						a.win.Invalidate()
					})
				})
			} else if !checked && a.current().name == filepath.Base(path) {
				checked = true
				time.AfterFunc(60*time.Millisecond, func() {
					desktop.RunOnMain(func() {
						defer a.win.Destroy()
						defer a.closeGit()
						defer a.closeIntelligence()
						if err := rt.TextInput("9"); err != nil {
							done <- err
							return
						}
						if a.current().state.Buffer.String() != "9"+source {
							done <- fmt.Errorf("input lost after loading, focus %s", rt.Surface.Focused())
							return
						}
						done <- nil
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
		t.Fatal("native editor stalled")
	}
}
