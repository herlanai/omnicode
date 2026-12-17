package main

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"omnicode/internal/desktop"
	"omnicode/internal/ui"
)

func TestIdleWorkspaceNative(t *testing.T) {
	if os.Getenv("OMNICODE_TERMINAL_NATIVE_TEST") != "1" {
		t.Skip("requires macOS window server")
	}
	root := t.TempDir()
	path := filepath.Join(root, "idle.js")
	put(t, path, "const x = 1;")
	var frames atomic.Int64
	ready := make(chan *app, 1)
	updated := make(chan struct{}, 1)
	desktop.RunOnMain(func() {
		a := newApp(root)
		a.open(path)
		a.openTerminal(root, "")
		a.win = desktop.NewWindow(desktop.WindowOptions{Title: "Idle workspace", TitleBarStyle: desktop.TitleBarHiddenInset, TrafficLightPosition: &desktop.Point{X: 12, Y: 11}, TitleBarHeight: 40, Width: 1100, Height: 740, Content: func(c *ui.Context) {
			a.view(c)
			frames.Add(1)
			if d := a.current(); d != nil && d.state.Buffer.String() == "const x = 2;" {
				select {
				case updated <- struct{}{}:
				default:
				}
			}
		}})
		a.win.Show()
		ready <- a
	})
	var a *app
	select {
	case a = <-ready:
	case <-time.After(5 * time.Second):
		t.Fatal("window timeout")
	}
	defer func() {
		closed := make(chan struct{})
		desktop.RunOnMain(func() {
			a.closeIntelligence()
			a.closeGit()
			for _, tab := range a.terminal.tabs {
				for _, pane := range tab.panes {
					pane.session.Close()
				}
			}
			a.win.Destroy()
			close(closed)
		})
		<-closed
	}()
	time.Sleep(2200 * time.Millisecond)
	before := frames.Load()
	if before == 0 {
		t.Fatal("window never drew")
	}
	time.Sleep(1500 * time.Millisecond)
	delta := frames.Load() - before
	t.Logf("idle frames in 1.5s with JS and terminal: %d", delta)
	if delta > 4 {
		t.Errorf("unexpected idle redraws: %d", delta)
	}
	put(t, path, "const x = 2;")
	select {
	case <-updated:
	case <-time.After(3 * time.Second):
		t.Fatal("external edit did not repaint idle workspace")
	}
}
