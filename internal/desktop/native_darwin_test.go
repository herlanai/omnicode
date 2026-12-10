//go:build darwin

package desktop

import (
	"fmt"
	"omnicode/internal/ui"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

var initialRefreshes atomic.Int32

func TestMain(m *testing.M) {
	if os.Getenv("OMNICODE_DESKTOP_NATIVE_TEST") != "1" {
		os.Exit(m.Run())
	}
	NewWindow(WindowOptions{Title: "omnicode desktop integration", Width: 360, Height: 240, TitleBarStyle: TitleBarHiddenInset, Content: func(c *ui.Context) {
		ui.Text(c, "Native desktop integration")
		c.After(time.Millisecond)
		if initialRefreshes.Add(1) == 1 {
			// Make the first wake due before the host announces readiness.
			time.Sleep(30 * time.Millisecond)
		}
	}})
	done := make(chan int, 1)
	App.OnStarted(func() { go func() { done <- m.Run(); App.Quit() }() })
	if e := App.Run(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
	os.Exit(<-done)
}

func TestNativeInitialRefreshSurvivesStartup(t *testing.T) {
	if os.Getenv("OMNICODE_DESKTOP_NATIVE_TEST") != "1" {
		t.Skip("native window session required")
	}
	start := initialRefreshes.Load()
	deadline := time.After(2 * time.Second)
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-tick.C:
			if initialRefreshes.Load() >= start+3 {
				return
			}
		case <-deadline:
			t.Fatal("startup wake was lost: background results require user input to render")
		}
	}
}
func TestNativeCloseVeto(t *testing.T) {
	if os.Getenv("OMNICODE_DESKTOP_NATIVE_TEST") != "1" {
		t.Skip("native window session required")
	}
	done := make(chan error, 1)
	RunOnMain(func() {
		w := NewWindow(WindowOptions{Title: "close safety", Width: 240, Height: 160, Hidden: true, Content: func(c *ui.Context) { ui.Text(c, "Unsaved document") }})
		w.OnClose(func(e *CloseEvent) { e.PreventDefault() })
		w.WhenReady(func() {
			time.AfterFunc(20*time.Millisecond, func() {
				RunOnMain(func() {
					w.Close()
					if w.closed {
						done <- fmt.Errorf("native close ignored veto")
						return
					}
					w.Destroy()
					if !w.closed {
						done <- fmt.Errorf("forced close did not release window")
						return
					}
					done <- nil
				})
			})
		})
		w.Show()
	})
	select {
	case e := <-done:
		if e != nil {
			t.Fatal(e)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("native close test timed out")
	}
}

func TestNativeWakeRetainsEarlierDeadline(t *testing.T) {
	if os.Getenv("OMNICODE_DESKTOP_NATIVE_TEST") != "1" {
		t.Skip("native window session required")
	}
	done := make(chan time.Duration, 1)
	RunOnMain(func() {
		w := NewWindow(WindowOptions{Title: "refresh deadline", Width: 240, Height: 160, Hidden: true, Content: func(c *ui.Context) { ui.Text(c, "External file refresh") }})
		w.WhenReady(func() {
			start := time.Now()
			w.services.Invalidate = func() { done <- time.Since(start); w.Destroy() }
			w.scheduleWake(40 * time.Millisecond)
			for i := 1; i <= 5; i++ {
				time.AfterFunc(time.Duration(i)*5*time.Millisecond, func() { RunOnMain(func() { w.scheduleWake(500 * time.Millisecond) }) })
			}
		})
		w.Show()
	})
	select {
	case elapsed := <-done:
		if elapsed > 300*time.Millisecond {
			t.Fatalf("later periodic frames postponed refresh: %s", elapsed)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("refresh deadline starved")
	}
}
