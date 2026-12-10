//go:build darwin

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"structs"
	"testing"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	native "github.com/herlanai/omnigo/omniui/baseui"
	"omnicode/internal/desktop"
	"omnicode/internal/ui"
)

func TestAIStartupNativePreparationQueueAndStop(t *testing.T) {
	if os.Getenv("OMNICODE_AI_NATIVE_TEST") != "1" {
		t.Skip("requires macOS native window")
	}
	type point struct {
		_    structs.HostLayout
		X, Y float64
	}
	var keyEvent func(objc.ID, objc.SEL, uint64, point, uint64, float64, int64, objc.ID, objc.ID, objc.ID, bool, uint16) objc.ID
	addr, err := purego.Dlsym(purego.RTLD_DEFAULT, "objc_msgSend")
	if err != nil {
		t.Fatal(err)
	}
	purego.RegisterFunc(&keyEvent, addr)
	sel := objc.RegisterName
	uiDo := func(fn func() error) {
		t.Helper()
		done := make(chan error, 1)
		desktop.RunOnMain(func() { done <- fn() })
		select {
		case e := <-done:
			if e != nil {
				t.Fatal(e)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("UI dispatch timeout")
		}
	}
	var a *app
	var surface *native.Surface
	entered, exited := make(chan struct{}), make(chan struct{})
	root := t.TempDir()
	cli := startupFakeCLI(t, root, "native-fake-cli")
	uiDo(func() error {
		a = newApp(root)
		a.showAI()
		a.prefs.Engine = "CodeBuddy CLI"
		a.prefs.BuddyPath = cli
		a.prefs.AIAccess = "完全控制"
		a.ai.draft = "prepare native task"
		a.ai.prepareReview = func(ctx context.Context, root, dir string, approval bool) (*aiReview, error) {
			close(entered)
			defer close(exited)
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(5 * time.Second):
				return nil, errors.New("native prepare watchdog expired")
			}
		}
		a.win = desktop.NewWindow(desktop.WindowOptions{Title: "omnicode AI native acceptance", Width: 1200, Height: 780, TitleBarStyle: desktop.TitleBarHiddenInset, TrafficLightPosition: &desktop.Point{X: 12, Y: 11}, TitleBarHeight: 40, Content: func(c *ui.Context) { surface = c.Surface(); a.view(c) }})
		a.win.Show()
		return nil
	})
	defer uiDo(func() error {
		if a.ai.cancel != nil {
			a.ai.cancel()
		}
		a.ai.running = false
		a.win.Destroy()
		return nil
	})
	for deadline := time.Now().Add(10 * time.Second); ; {
		ready := false
		uiDo(func() error { ready = surface != nil && a.win.NativeHandle() != 0; return nil })
		if ready {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("window did not open")
		}
		time.Sleep(10 * time.Millisecond)
	}
	uiDo(func() error {
		window := objc.ID(a.win.NativeHandle())
		view := window.Send(sel("contentView"))
		var bounds native.Rect
		for _, node := range surface.Accessibility() {
			if node.Label == "Send message" {
				bounds, _ = surface.VisibleBounds(node.ID)
				break
			}
		}
		if bounds.H <= 0 {
			return fmt.Errorf("native send button not visible")
		}
		rootBounds, _ := surface.Bounds("app-root")
		for _, kind := range []uint64{1, 2} {
			event := objc.ID(objc.GetClass("NSEvent")).Send(sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"), kind, point{X: bounds.X + bounds.W/2, Y: rootBounds.H - bounds.Y - bounds.H/2}, uint64(0), float64(0), int64(window.Send(sel("windowNumber"))), objc.ID(0), int64(0), int64(1), float32(1))
			selector := "mouseDown:"
			if kind == 2 {
				selector = "mouseUp:"
			}
			view.Send(sel(selector), event)
		}
		if !a.ai.running {
			return fmt.Errorf("send did not synchronously set running")
		}
		return nil
	})
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("native preparation worker did not enter")
	}
	select {
	case <-exited:
		t.Fatal("native main thread blocked until preparation finished")
	default:
	}
	uiDo(func() error {
		window := objc.ID(a.win.NativeHandle())
		view := window.Send(sel("contentView"))
		click := func(label string) error {
			var r native.Rect
			found := false
			for _, node := range surface.Accessibility() {
				if node.Label == label {
					r, found = surface.VisibleBounds(node.ID)
					break
				}
			}
			if !found || r.H <= 0 {
				return fmt.Errorf("missing visible %s", label)
			}
			bounds, _ := surface.Bounds("app-root")
			for _, kind := range []uint64{1, 2} {
				event := objc.ID(objc.GetClass("NSEvent")).Send(sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"), kind, point{X: r.X + r.W/2, Y: bounds.H - r.Y - r.H/2}, uint64(0), float64(0), int64(window.Send(sel("windowNumber"))), objc.ID(0), int64(0), int64(1), float32(1))
				selector := "mouseDown:"
				if kind == 2 {
					selector = "mouseUp:"
				}
				view.Send(sel(selector), event)
			}
			return nil
		}
		key := func(text string, code uint16) {
			str := objc.ID(objc.GetClass("NSString")).Send(sel("stringWithUTF8String:"), text)
			event := keyEvent(objc.ID(objc.GetClass("NSEvent")), sel("keyEventWithType:location:modifierFlags:timestamp:windowNumber:context:characters:charactersIgnoringModifiers:isARepeat:keyCode:"), 10, point{}, 0, 0, int64(window.Send(sel("windowNumber"))), 0, str, str, false, code)
			view.Send(sel("keyDown:"), event)
		}
		if e := click("Prompt text"); e != nil {
			return e
		}
		for _, r := range "native queued task" {
			code := uint16(0)
			if r == ' ' {
				code = 49
			}
			key(string(r), code)
		}
		key("\r", 36)
		if len(a.ai.queue.Items) != 1 || a.ai.queue.Items[0].Task != "native queued task" || !a.ai.running {
			return fmt.Errorf("queue=%+v running=%v draft=%q", a.ai.queue.Items, a.ai.running, a.ai.draft)
		}
		if e := click("Stop response"); e != nil {
			return e
		}
		if !a.ai.queue.Paused || len(a.ai.queue.Items) != 1 {
			return fmt.Errorf("stop lost queue: queue=%+v", a.ai.queue)
		}
		return nil
	})
	select {
	case <-exited:
	case <-time.After(time.Second):
		t.Fatal("native stop did not unblock prepare")
	}
	for deadline := time.Now().Add(5 * time.Second); ; {
		running := true
		uiDo(func() error { a.drainAI(); running = a.ai.running; return nil })
		if !running {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("native canceled preparation did not drain")
		}
		time.Sleep(time.Millisecond)
	}
	if _, err := os.Stat(filepath.Join(root, "startup-marker")); !os.IsNotExist(err) {
		t.Fatal("native canceled preparation launched CLI", err)
	}

}
