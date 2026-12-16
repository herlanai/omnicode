package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	native "github.com/herlanai/omnigo/omniui/baseui"
	"omnicode/internal/desktop"
	"omnicode/internal/editor"
	"omnicode/internal/ui"
	"strings"
)

func TestNativeSearchResult(t *testing.T) {
	if os.Getenv("OMNICODE_SEARCH_NATIVE_TEST") != "1" {
		t.Skip("requires macOS window server")
	}
	const query = "user_member_upgrade"
	const snippet = "await user_member_upgrade(member_id)"
	root := t.TempDir()
	put(t, filepath.Join(root, "member.txt"), "header\n"+snippet+"\n")
	done := make(chan error, 1)
	desktop.RunOnMain(func() {
		a := newApp(root)
		a.openGlobalSearch()
		step := 0
		finish := func(err error) { a.closeGit(); a.closeIntelligence(); a.win.Destroy(); done <- err }
		a.win = desktop.NewWindow(desktop.WindowOptions{Title: "Search results", Width: 960, Height: 640, TitleBarStyle: desktop.TitleBarHiddenInset, TrafficLightPosition: &desktop.Point{X: 12, Y: 11}, TitleBarHeight: 40, Content: func(c *ui.Context) {
			a.view(c)
			rt := c.Runtime()
			afterFrame := func(f func()) { time.AfterFunc(60*time.Millisecond, func() { desktop.RunOnMain(f) }) }
			switch {
			case step == 0:
				step++
				afterFrame(func() {
					if err := rt.TextInput(query); err != nil {
						finish(err)
						return
					}
					a.win.Invalidate()
				})
			case step == 1 && len(a.contentSearch.hits) > 0:
				step++
				afterFrame(func() {
					for _, node := range rt.Surface.Accessibility() {
						if node.Label != snippet {
							continue
						}
						r, ok := rt.Surface.VisibleBounds(node.ID)
						if !ok || r.H < 12 {
							finish(fmt.Errorf("clipped snippet: %v", r))
							return
						}
						for _, kind := range []string{"down", "up"} {
							if err := rt.Pointer(native.PointerEvent{Kind: kind, X: r.X + 10, Y: r.Y + r.H/2}); err != nil {
								finish(err)
								return
							}
						}
						a.win.Invalidate()
						return
					}
					finish(fmt.Errorf("missing snippet"))
				})
			case step == 2 && a.current() != nil:
				step++
				afterFrame(func() {
					if a.quick || a.current().state.SelectedText() != query || a.current().state.CursorPos().Line != 1 {
						finish(fmt.Errorf("wrong search target"))
						return
					}
					finish(nil)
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
	case <-time.After(10 * time.Second):
		t.Fatal("search timeout")
	}
}

func TestNativeFindBar(t *testing.T) {
	if os.Getenv("OMNICODE_SEARCH_NATIVE_TEST") != "1" {
		t.Skip("requires macOS window server")
	}
	st := &editor.State{Buffer: editor.NewBuffer("one two one")}
	var w *desktop.Window
	var rt *ui.Runtime
	dispatch := func(f func() error) {
		t.Helper()
		done := make(chan error, 1)
		desktop.RunOnMain(func() { done <- f() })
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("UI dispatch timeout")
		}
	}
	dispatch(func() error {
		w = desktop.NewWindow(desktop.WindowOptions{Title: "Find", Width: 480, Height: 340, TitleBarStyle: desktop.TitleBarHiddenInset, TrafficLightPosition: &desktop.Point{X: 12, Y: 11}, TitleBarHeight: 40, Content: func(c *ui.Context) {
			rt = c.Runtime()
			ui.Column(c).Fill().Children(func() { childTitlebar(c, "Find", nil); editor.View(c.Key("sample"), st).Fill().AutoFocus() })
		}})
		w.Show()
		return nil
	})
	defer dispatch(func() error { w.Destroy(); return nil })
	step := func(f func() error) {
		t.Helper()
		time.Sleep(120 * time.Millisecond)
		dispatch(func() error {
			if rt == nil {
				return fmt.Errorf("missing frame")
			}
			defer w.Invalidate()
			return f()
		})
	}
	click := func(label string) error {
		for _, n := range rt.Surface.Accessibility() {
			if n.Label != label {
				continue
			}
			r, ok := rt.Surface.VisibleBounds(n.ID)
			if !ok || r.H < 20 {
				return fmt.Errorf("clipped %s %v", label, r)
			}
			for _, kind := range []string{"down", "up"} {
				if err := rt.Pointer(native.PointerEvent{Kind: kind, X: r.X + r.W/2, Y: r.Y + r.H/2}); err != nil {
					return err
				}
			}
			return nil
		}
		return fmt.Errorf("missing %s, focus %s", label, rt.Surface.Focused())
	}
	step(func() error { return rt.Key(native.KeyEvent{Command: true, Key: "f"}) })
	step(func() error { return rt.TextInput("one") })
	step(func() error { return click("下一个匹配项") })
	step(func() error {
		if st.Selection().Start() != 8 {
			return fmt.Errorf("wrong selection %v", st.Selection())
		}
		return click("关闭查找")
	})
	step(func() error {
		if !strings.HasSuffix(rt.Surface.Focused(), "/code/input") {
			return fmt.Errorf("focus %s", rt.Surface.Focused())
		}
		return nil
	})
}
