package main

import (
	"fmt"
	"image/png"
	"os"
	"testing"

	"omnicode/internal/ui"
)

func TestAppPopupMenuAppearance(t *testing.T) {
	for _, dark := range []bool{false, true} {
		for _, contextMenu := range []bool{false, true} {
			a := newApp("")
			a.prefs.Theme = "浅色"
			if dark {
				a.prefs.Theme = "深色"
			}
			a.applyAppearance()
			chosen := 0
			items := func(m *ui.Menu) {
				if m.Item("Open workspace").Shortcut("⌘O").Chosen() {
					chosen++
				}
				m.Item("Pinned").Checked(true)
				m.Item("Unavailable").Disabled(true)
			}
			v := ui.NewTester(func(c *ui.Context) {
				c.SetTheme(a.theme)
				ui.Column(c).Fill().Padding(20).Children(func() {
					button := ui.Button(c, "Open menu").Width(160).Height(32)
					if contextMenu {
						button.ContextMenu(items)
					} else {
						button.Menu(items)
					}
				})
			}, 420, 240)
			if contextMenu {
				if err := v.RightClick("Open menu"); err != nil {
					t.Fatal(err)
				}
			} else if err := v.Click("Open menu"); err != nil {
				t.Fatal(err)
			}
			r, ok := v.Find("Open workspace")
			if !ok || r.H != 36 {
				t.Fatalf("menu row bounds: %+v", r)
			}
			v.Move(r.X+20, r.Y+18)
			if os.Getenv("OMNICODE_MENU_SCREENSHOT") != "" {
				if err := os.MkdirAll("artifacts", 0755); err != nil {
					t.Fatal(err)
				}
				f, err := os.Create(fmt.Sprintf("artifacts/menu-dark-%t-context-%t.png", dark, contextMenu))
				if err != nil {
					t.Fatal(err)
				}
				err = png.Encode(f, v.Image())
				f.Close()
				if err != nil {
					t.Fatal(err)
				}
			}
			if err := v.ChooseMenuItem("Open workspace"); err != nil {
				t.Fatal(err)
			}
			if chosen != 1 || len(v.Menu()) != 0 {
				t.Fatal("menu action or dismissal failed")
			}
			v.Close()
		}
	}
}
