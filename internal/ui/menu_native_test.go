package ui

import (
	native "github.com/herlanai/omnigo/omniui/baseui"
	"testing"
)

func TestNativeContextMenuProviderAndAction(t *testing.T) {
	enabled, checked := false, true
	chosen := 0
	v := NewTester(func(c *Context) {
		Button(c, "anchor").ContextMenu(func(m *Menu) {
			if m.Item("Change").Disabled(!enabled).Shortcut("⌘K").Chosen() {
				chosen++
			}
			m.Separator()
			m.Submenu("More", func(m *Menu) {
				if m.Item("Checked").Checked(checked).Chosen() {
					checked = !checked
				}
			})
		})
	}, 400, 240)
	var items []native.MenuItem
	called := 0
	v.surface.SetContextMenuPresenter(func(got []native.MenuItem, x, y float64) bool {
		items = got
		called++
		if x < 0 || y < 0 {
			t.Fatal("invalid menu point")
		}
		return true
	})
	enabled = true // Must be read when opened, not from the previous view build.
	if err := v.RightClick("anchor"); err != nil {
		t.Fatal(err)
	}
	if called != 1 || len(items) != 3 || items[0].Disabled || items[0].Label != "Change" || items[0].Shortcut != "⌘K" || !items[1].Separator || len(items[2].Children) != 1 {
		t.Fatalf("presented items %+v", items)
	}
	child := items[2].Children[0]
	if child.Checked == nil || !*child.Checked {
		t.Fatal("lost checked state")
	}
	if len(v.Menu()) != 0 {
		t.Fatal("native presentation also opened in-window menu")
	}
	if chosen != 0 || !checked {
		t.Fatal("opening menu executed action")
	}
	child.Action()
	v.Frame()
	if checked {
		t.Fatal("submenu action lost chosen path")
	}
	items[0].Action()
	v.Frame()
	if chosen != 1 {
		t.Fatal("native callback did not execute")
	}
	enabled = false
	items[0].Action()
	if chosen != 1 {
		t.Fatal("stale native callback bypassed disabled guard")
	}
}

func TestNativeContextMenuCancellationAndFallback(t *testing.T) {
	count := 0
	v := NewTester(func(c *Context) {
		Button(c, "anchor").ContextMenu(func(m *Menu) {
			if m.Item("Run").Chosen() {
				count++
			}
		})
	}, 400, 240)
	v.surface.SetContextMenuPresenter(func([]native.MenuItem, float64, float64) bool { return true })
	if err := v.RightClick("anchor"); err != nil {
		t.Fatal(err)
	}
	v.Frame()
	if count != 0 || len(v.Menu()) != 0 {
		t.Fatal("cancel changed state or leaked menu")
	}
	v.surface.SetContextMenuPresenter(func([]native.MenuItem, float64, float64) bool { return false })
	if err := v.RightClick("anchor"); err != nil {
		t.Fatal(err)
	}
	if err := v.ChooseMenuItem("Run"); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatal("fallback action")
	}
}
