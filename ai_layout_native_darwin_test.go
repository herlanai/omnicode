//go:build darwin

package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"structs"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"
	native "github.com/herlanai/omnigo/omniui/baseui"
	"omnicode/internal/desktop"
	"omnicode/internal/ui"
)

func TestAILayoutNativeSidebarAndDivider(t *testing.T) {
	if os.Getenv("OMNICODE_AI_NATIVE_TEST") != "1" {
		t.Skip("requires macOS native window")
	}
	type point struct {
		_    structs.HostLayout
		X, Y float64
	}
	uiDo := func(fn func() error) {
		t.Helper()
		done := make(chan error, 1)
		desktop.RunOnMain(func() { done <- fn() })
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("UI dispatch timed out")
		}
	}
	var a *app
	var surface *native.Surface
	root := t.TempDir()
	path := filepath.Join(root, "layout.txt")
	if err := os.WriteFile(path, []byte("native layout fixture\n"), 0600); err != nil {
		t.Fatal(err)
	}
	uiDo(func() error {
		a = newApp(root)
		a.open(path)
		a.current().state.Label = "Native layout editor"
		a.showAI()
		a.win = desktop.NewWindow(desktop.WindowOptions{Title: "omnicode layout acceptance", Width: 1500, Height: 850, TitleBarStyle: desktop.TitleBarHiddenInset, TrafficLightPosition: &desktop.Point{X: 12, Y: 11}, TitleBarHeight: 40, Content: func(c *ui.Context) { surface = c.Surface(); a.view(c) }})
		a.win.Show()
		return nil
	})
	defer uiDo(func() error { a.win.Destroy(); return nil })
	bounds := func(label string) (native.Rect, error) {
		if surface != nil {
			for _, node := range surface.Accessibility() {
				if node.Label == label {
					if r, ok := surface.VisibleBounds(node.ID); ok && r.W > 0 && r.H > 0 {
						return r, nil
					}
				}
			}
		}
		return native.Rect{}, fmt.Errorf("missing visible %s", label)
	}
	for deadline := time.Now().Add(10 * time.Second); ; {
		ready := false
		uiDo(func() error {
			_, err := bounds("Native layout editor")
			ready = err == nil && a.win.NativeHandle() != 0
			return nil
		})
		if ready {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("layout not ready")
		}
		time.Sleep(10 * time.Millisecond)
	}
	mouse := func(kind uint64, x, y float64) {
		window := objc.ID(a.win.NativeHandle())
		view := window.Send(objc.RegisterName("contentView"))
		r, _ := surface.Bounds("app-root")
		event := objc.ID(objc.GetClass("NSEvent")).Send(objc.RegisterName("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"), kind, point{X: x, Y: r.H - y}, uint64(0), float64(0), int64(window.Send(objc.RegisterName("windowNumber"))), objc.ID(0), int64(0), int64(1), float32(1))
		method := "mouseDown:"
		if kind == 2 {
			method = "mouseUp:"
		}
		if kind == 6 {
			method = "mouseDragged:"
		}
		view.Send(objc.RegisterName(method), event)
	}
	toggle := func() {
		uiDo(func() error {
			r, err := bounds("切换侧栏")
			if err != nil {
				return err
			}
			mouse(1, r.X+r.W/2, r.Y+r.H/2)
			mouse(2, r.X+r.W/2, r.Y+r.H/2)
			return nil
		})
	}
	read := func() (native.Rect, native.Rect) {
		var p, e native.Rect
		uiDo(func() error {
			var err error
			p, err = bounds("Prompt text")
			if err != nil {
				return err
			}
			e, err = bounds("Native layout editor")
			return err
		})
		return p, e
	}
	near := func(got, want float64, reason string) {
		t.Helper()
		if math.Abs(got-want) > 2 {
			t.Fatalf("%s: got %.2f want %.2f", reason, got, want)
		}
	}
	initialPrompt, initialEditor := read()
	toggle()
	collapsedPrompt, collapsedEditor := read()
	near(collapsedPrompt.W, initialPrompt.W, "collapsed AI width")
	near(collapsedPrompt.X, initialPrompt.X, "collapsed AI position")
	if collapsedEditor.W < initialEditor.W+150 {
		t.Fatalf("central editor did not absorb sidebar: before %+v after %+v", initialEditor, collapsedEditor)
	}
	toggle()
	restoredPrompt, restoredEditor := read()
	near(restoredPrompt.W, initialPrompt.W, "expanded AI width")
	near(restoredEditor.W, initialEditor.W, "expanded editor width")
	uiDo(func() error {
		for _, node := range surface.Accessibility() {
			if strings.Contains(node.ID, "ai-workspace") && strings.HasSuffix(node.ID, "/divider") {
				r, ok := surface.VisibleBounds(node.ID)
				if !ok || r.H <= 0 {
					continue
				}
				x, y := r.X+r.W/2, r.Y+r.H/2
				mouse(1, x, y)
				mouse(6, x-65, y)
				mouse(2, x-65, y)
				return nil
			}
		}
		return fmt.Errorf("AI divider not accessible")
	})
	draggedPrompt, _ := read()
	near(draggedPrompt.W, initialPrompt.W+65, "native drag changes AI width")
	toggle()
	p, _ := read()
	near(p.W, draggedPrompt.W, "dragged AI width survives collapse")
	near(p.X, draggedPrompt.X, "dragged AI position survives collapse")
	toggle()
	p, _ = read()
	near(p.W, draggedPrompt.W, "dragged AI width survives expand")
}
