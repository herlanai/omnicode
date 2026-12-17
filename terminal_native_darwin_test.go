//go:build darwin

package main

import (
	"fmt"
	"github.com/ebitengine/purego"
	"image/png"
	"os"
	"regexp"
	"strconv"
	"strings"
	"structs"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"
	native "github.com/herlanai/omnigo/omniui/baseui"
	"omnicode/internal/desktop"
	"omnicode/internal/ui"
)

// Native events are test-only: production AppKit ownership stays in omnigo.
func TestTerminalNativeWorkspaceInput(t *testing.T) {
	if os.Getenv("OMNICODE_TERMINAL_NATIVE_TEST") != "1" {
		t.Skip("requires a macOS native window session")
	}
	type point struct {
		_    structs.HostLayout
		X, Y float64
	}
	type textRange struct {
		_                structs.HostLayout
		Location, Length uint64
	}
	type size struct {
		_    structs.HostLayout
		W, H float64
	}
	var nativeKeyEvent func(objc.ID, objc.SEL, uint64, point, uint64, float64, int64, objc.ID, objc.ID, objc.ID, bool, uint16) objc.ID
	address, err := purego.Dlsym(purego.RTLD_DEFAULT, "objc_msgSend")
	if err != nil {
		t.Fatal(err)
	}
	purego.RegisterFunc(&nativeKeyEvent, address)
	sel := objc.RegisterName
	str := func(v string) objc.ID {
		return objc.ID(objc.GetClass("NSString")).Send(sel("stringWithUTF8String:"), v)
	}
	var a *app
	var pane *shellPane
	var surface *native.Surface
	frames := 0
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
	root := t.TempDir()
	uiDo(func() error {
		a = newApp(root)
		session, err := a.launchShell(root)
		if err != nil {
			return err
		}
		pane = &shellPane{id: "native", session: session, directory: root}
		tab := &shellTab{panes: []*shellPane{pane}, selected: pane}
		a.terminal = terminalPanel{tabs: []*shellTab{tab}, active: tab, focus: pane, visible: true}
		a.win = desktop.NewWindow(desktop.WindowOptions{Title: "omnicode terminal native acceptance", TitleBarStyle: desktop.TitleBarHiddenInset, TrafficLightPosition: &desktop.Point{X: 12, Y: 11}, TitleBarHeight: 40, Width: 1200, Height: 780, Content: func(c *ui.Context) { surface = c.Surface(); frames++; a.view(c) }})
		a.win.Show()
		return nil
	})
	defer func() { uiDo(func() error { a.win.Destroy(); return nil }); pane.session.Close() }()
	wait := func(check func() bool, what string) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for {
			ok := false
			uiDo(func() error { ok = check(); return nil })
			if ok {
				return
			}
			if time.Now().After(deadline) {
				var focus string
				uiDo(func() error { focus = surface.Focused(); return nil })
				t.Fatalf("%s; focus=%q terminal output=%q", what, focus, pane.session.Text())
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	wait(func() bool { return surface != nil && a.win.NativeHandle() != 0 }, "window did not open")
	key := func(chars string, code uint16, mods uint64) {
		window := objc.ID(a.win.NativeHandle())
		view := window.Send(sel("contentView"))
		event := nativeKeyEvent(objc.ID(objc.GetClass("NSEvent")), sel("keyEventWithType:location:modifierFlags:timestamp:windowNumber:context:characters:charactersIgnoringModifiers:isARepeat:keyCode:"), uint64(10), point{}, mods, float64(0), int64(window.Send(sel("windowNumber"))), objc.ID(0), str(chars), str(chars), false, code)
		if uint16(event.Send(sel("keyCode"))) != code {
			panic("native key constructor lost keyCode")
		}
		view.Send(sel("keyDown:"), event)
	}
	typeText := func(text string) {
		for _, r := range text {
			code := uint16(0)
			if r == ' ' {
				code = 49
			}
			key(string(r), code, 0)
		}
	}
	command := func(tag string) {
		t.Helper()
		uiDo(func() error { typeText("printf 'NATIVE%s:%s\\n' '_' '" + tag + "'"); key("\r", 36, 0); return nil })
		wait(func() bool { return strings.Contains(pane.session.Text(), "NATIVE_:"+tag) }, "command did not execute: "+tag)
	}
	click := func(label string) {
		t.Helper()
		uiDo(func() error {
			var r native.Rect
			found := false
			for _, node := range surface.Accessibility() {
				if node.Label == label {
					r = node.Bounds
					if viewport, ok := surface.Bounds(node.ID + "/scroll"); ok {
						r = viewport
					}
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("missing %s", label)
			}
			window := objc.ID(a.win.NativeHandle())
			view := window.Send(sel("contentView"))
			bounds, _ := surface.Bounds("app-root")
			height := bounds.H
			for _, kind := range []uint64{1, 2} {
				event := objc.ID(objc.GetClass("NSEvent")).Send(sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"), kind, point{X: r.X + r.W/2, Y: float64(height) - r.Y - r.H/2}, uint64(0), float64(0), int64(window.Send(sel("windowNumber"))), objc.ID(0), int64(0), int64(1), float32(1))
				selector := "mouseDown:"
				if kind == 2 {
					selector = "mouseUp:"
				}
				view.Send(sel(selector), event)
			}
			if label == "Terminal screen" {
				focused := surface.Focused()
				if strings.HasSuffix(focused, "/scroll") {
					return fmt.Errorf("terminal viewport click focused scroll wrapper %q bounds=%+v", focused, r)
				}
			}
			return nil
		})
	}
	gridSize := func(tag string) (int, int) {
		t.Helper()
		uiDo(func() error { typeText("printf 'GRID%s:" + tag + ":' '_'; stty size"); key("\r", 36, 0); return nil })
		pattern := regexp.MustCompile("GRID_:" + tag + ":([0-9]+) +([0-9]+)")
		var found []string
		wait(func() bool { found = pattern.FindStringSubmatch(pane.session.Text()); return found != nil }, "missing PTY grid size "+tag)
		rows, _ := strconv.Atoi(found[1])
		cols, _ := strconv.Atoi(found[2])
		return rows, cols
	}
	// No click: freshly created terminal must already own input focus.
	command("autofocus")
	if path := os.Getenv("OMNICODE_TERMINAL_NATIVE_IMAGE"); path != "" {
		uiDo(func() error {
			img, err := surface.Render()
			if err != nil {
				return err
			}
			file, err := os.Create(path)
			if err != nil {
				return err
			}
			defer file.Close()
			return png.Encode(file, img)
		})
	}
	initialRows, initialCols := gridSize("before")
	if initialRows < 2 || initialCols < 40 {
		t.Fatalf("initial grid too small: %dx%d", initialCols, initialRows)
	}
	// Many genuine full app frames used to shrink the terminal grid to one column.
	uiDo(func() error {
		before := frames
		for range 100 {
			a.win.Invalidate()
		}
		if frames-before < 100 {
			return fmt.Errorf("only %d real frames executed", frames-before)
		}
		return nil
	})
	command("stable-grid")
	stableRows, stableCols := gridSize("stable")
	if stableRows != initialRows || stableCols != initialCols {
		t.Fatalf("PTY grid drift: %dx%d -> %dx%d", initialCols, initialRows, stableCols, stableRows)
	}
	uiDo(func() error {
		objc.ID(a.win.NativeHandle()).Send(sel("setContentSize:"), size{W: 960, H: 640})
		a.win.Invalidate()
		return nil
	})
	resizedRows, resizedCols := gridSize("resized")
	if resizedRows < 2 || resizedCols >= initialCols || resizedCols < 30 {
		t.Fatalf("native resize grid invalid %dx%d -> %dx%d", initialCols, initialRows, resizedCols, resizedRows)
	}
	command("resized")
	uiDo(func() error {
		objc.ID(a.win.NativeHandle()).Send(sel("setContentSize:"), size{W: 1200, H: 780})
		a.win.Invalidate()
		return nil
	})
	click("隐藏终端")
	click("切换终端  Ctrl+`")
	command("reopened")
	uiDo(func() error { a.terminal.right = true; a.terminal.focus = pane; a.win.Invalidate(); return nil })
	click("Terminal screen")
	command("right")
	uiDo(func() error { a.terminal.right = false; a.terminal.focus = pane; a.win.Invalidate(); return nil })
	click("Terminal screen")
	command("bottom")
	uiDo(func() error { typeText("printf 'ACTIVE%s\\n' '_'; sleep 30"); key("\r", 36, 0); return nil })
	wait(func() bool { return strings.Contains(pane.session.Text(), "ACTIVE_") }, "long command did not start")
	uiDo(func() error { key("c", 8, 1<<18); return nil })
	command("interrupted")
	uiDo(func() error {
		typeText("printf 'NATIVE%s:%s\\n' '_' '")
		view := objc.ID(a.win.NativeHandle()).Send(sel("contentView"))
		view.Send(sel("setMarkedText:selectedRange:replacementRange:"), str("中文"), textRange{Location: 2}, textRange{Location: 1<<63 - 1})
		view.Send(sel("insertText:replacementRange:"), str("中文"), textRange{Location: 1<<63 - 1})
		typeText("'")
		key("\r", 36, 0)
		return nil
	})
	wait(func() bool { return strings.Contains(pane.session.Text(), "NATIVE_:中文") }, "native Chinese commit did not execute")

	// A native context menu cancellation must leave the terminal ready to type.
	menusCanceled, menusStarted := 0, 0
	uiDo(func() error {
		cls, err := objc.RegisterClass("OmnicodeTerminalMenuProbe", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
			{Cmd: sel("menuStarted:"), Fn: func(id objc.ID, _ objc.SEL, n objc.ID) {
				menusStarted++
				modes := objc.ID(objc.GetClass("NSArray")).Send(sel("arrayWithObject:"), str("NSEventTrackingRunLoopMode"))
				id.Send(sel("performSelector:withObject:afterDelay:inModes:"), sel("cancelMenu:"), n.Send(sel("object")), float64(.01), modes)
			}},
			{Cmd: sel("cancelMenu:"), Fn: func(_ objc.ID, _ objc.SEL, menu objc.ID) { menusCanceled++; menu.Send(sel("cancelTracking")) }},
		})
		if err != nil {
			return err
		}
		observer := objc.ID(cls).Send(sel("new"))
		defer observer.Send(sel("release"))
		center := objc.ID(objc.GetClass("NSNotificationCenter")).Send(sel("defaultCenter"))
		center.Send(sel("addObserver:selector:name:object:"), observer, sel("menuStarted:"), str("NSMenuDidBeginTrackingNotification"), objc.ID(0))
		defer center.Send(sel("removeObserver:"), observer)
		var r native.Rect
		for _, node := range surface.Accessibility() {
			if node.Label == "Terminal screen" {
				r = node.Bounds
				if viewport, ok := surface.Bounds(node.ID + "/scroll"); ok {
					r = viewport
				}
				break
			}
		}
		if r.W <= 0 {
			return fmt.Errorf("terminal viewport missing")
		}
		bounds, _ := surface.Bounds("app-root")
		window := objc.ID(a.win.NativeHandle())
		view := window.Send(sel("contentView"))
		for _, kind := range []uint64{3, 4} {
			event := objc.ID(objc.GetClass("NSEvent")).Send(sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"), kind, point{X: r.X + r.W/2, Y: bounds.H - r.Y - r.H/2}, uint64(0), float64(0), int64(window.Send(sel("windowNumber"))), objc.ID(0), int64(kind), int64(1), float32(1))
			selector := "rightMouseDown:"
			if kind == 4 {
				selector = "rightMouseUp:"
			}
			view.Send(sel(selector), event)
		}
		if menusCanceled != 1 {
			return fmt.Errorf("native terminal context menu incomplete: started=%d canceled=%d bounds=%+v", menusStarted, menusCanceled, r)
		}
		return nil
	})
	command("after-menu")
	// The PTY reader can finish before the batched output reaches the window.
	// Compare active and inactive cursors only after the output is painted.
	wait(func() bool {
		for _, n := range surface.Accessibility() {
			if n.Label == "Terminal screen" && strings.Contains(n.Description, "NATIVE_:after-menu") {
				return true
			}
		}
		return false
	}, "terminal output did not reach native surface")
	uiDo(func() error {
		focused := surface.Focused()
		window := objc.ID(a.win.NativeHandle())
		// A test process launched in the background may never become key.
		// Drive both sides of the native key-window transition explicitly.
		if window.Send(sel("isKeyWindow")) == 0 {
			window.Send(sel("becomeKeyWindow"))
		}
		active, err := surface.Render()
		if err != nil {
			return err
		}
		window.Send(sel("resignKeyWindow"))
		inactive, err := surface.Render()
		if err != nil {
			return err
		}
		if surface.Focused() != focused {
			return fmt.Errorf("native resign lost terminal focus")
		}
		changed := 0
		for _, node := range surface.Accessibility() {
			if node.Label == "Terminal screen" {
				r := node.Bounds
				if viewport, ok := surface.Bounds(node.ID + "/scroll"); ok {
					r = viewport
				}
				for y := int(r.Y); y < int(r.Y+r.H); y++ {
					for x := int(r.X); x < int(r.X+r.W); x++ {
						if active.RGBAAt(x, y) != inactive.RGBAAt(x, y) {
							changed++
						}
					}
				}
				break
			}
		}
		window.Send(sel("makeKeyWindow"))
		if changed == 0 {
			return fmt.Errorf("native inactive terminal cursor did not change appearance: focus=%q", focused)
		}
		return nil
	})
	command("reactivated")

	// Scroll an actual native wheel event through a long PTY history, then type
	// again. The viewport must move without resizing the live PTY grid.
	uiDo(func() error {
		typeText(`i=0; while [ "$i" -lt 160 ]; do printf 'HISTORY%s:%03d\n' '_' "$i"; i=$((i+1)); done`)
		key("\r", 36, 0)
		return nil
	})
	wait(func() bool { return strings.Contains(pane.session.Text(), "HISTORY_:159") }, "long history command did not finish")
	uiDo(func() error {
		a.win.Invalidate()
		var viewport native.Rect
		for _, node := range surface.Accessibility() {
			if node.Label == "Terminal screen" {
				viewport = node.Bounds
				if r, ok := surface.Bounds(node.ID + "/scroll"); ok {
					viewport = r
				}
				break
			}
		}
		if viewport.W <= 0 || viewport.H <= 0 {
			return fmt.Errorf("history viewport missing")
		}
		before, err := surface.Render()
		if err != nil {
			return err
		}
		var createWheel func(uintptr, uint32, uint32, int32, int32, int32) uintptr
		var locate func(uintptr, point)
		var release func(uintptr)
		for _, binding := range []struct {
			name   string
			target any
		}{{"CGEventCreateScrollWheelEvent2", &createWheel}, {"CGEventSetLocation", &locate}, {"CFRelease", &release}} {
			address, err := purego.Dlsym(purego.RTLD_DEFAULT, binding.name)
			if err != nil {
				return err
			}
			purego.RegisterFunc(binding.target, address)
		}
		event := createWheel(0, 0, 1, 360, 0, 0)
		if event == 0 {
			return fmt.Errorf("native wheel allocation failed")
		}
		defer release(event)
		locate(event, point{})
		eventClass := objc.ID(objc.GetClass("NSEvent"))
		initial := eventClass.Send(sel("eventWithCGEvent:"), event)
		origin := objc.Send[point](initial, sel("locationInWindow"))
		rootBounds, _ := surface.Bounds("app-root")
		want := point{X: viewport.X + viewport.W/2, Y: rootBounds.H - viewport.Y - viewport.H/2}
		locate(event, point{X: want.X - origin.X, Y: origin.Y - want.Y})
		wheel := eventClass.Send(sel("eventWithCGEvent:"), event)
		actual := objc.Send[point](wheel, sel("locationInWindow"))
		if actual.X != want.X || actual.Y != want.Y {
			return fmt.Errorf("wheel coordinate conversion %v != %v", actual, want)
		}
		objc.ID(a.win.NativeHandle()).Send(sel("contentView")).Send(sel("scrollWheel:"), wheel)
		after, err := surface.Render()
		if err != nil {
			return err
		}
		changed := 0
		for y := int(viewport.Y); y < int(viewport.Y+viewport.H/3); y++ {
			for x := int(viewport.X); x < int(viewport.X+viewport.W); x++ {
				if before.RGBAAt(x, y) != after.RGBAAt(x, y) {
					changed++
				}
			}
		}
		if changed < 20 {
			return fmt.Errorf("native history wheel did not change viewport: %d pixels", changed)
		}
		return nil
	})
	command("after-history-scroll")
	finalRows, finalCols := gridSize("history")
	if finalRows != initialRows || finalCols != initialCols {
		t.Fatalf("history changed live PTY grid: %dx%d -> %dx%d", initialCols, initialRows, finalCols, finalRows)
	}
}
