package ui

import (
	"testing"
	"time"
)

func TestNativeActionsInputAndMenu(t *testing.T) {
	value := "before"
	clicked := 0
	chosen := 0
	v := NewTester(func(c *Context) {
		Column(c).Fill().Children(func() {
			Button(c, "Save").OnClick(func() { clicked++ })
			Input(c, &value).Label("Name")
			Button(c, "More").Menu(func(m *Menu) {
				if m.Item("Rename").Chosen() {
					chosen++
				}
			})
		})
	}, 600, 400)
	defer v.Close()
	if err := v.Click("Save"); err != nil {
		t.Fatal(err)
	}
	if clicked != 1 {
		t.Logf("accessibility: %+v", v.surface.Accessibility())
		t.Fatal("native click did not dispatch")
	}
	if err := v.Click("Name"); err != nil {
		t.Fatal(err)
	}
	v.Key(Cmd, KeyA)
	v.Type("after")
	if value != "after" {
		t.Fatalf("input %q", value)
	}
	if err := v.Click("More"); err != nil {
		t.Fatal(err)
	}
	if err := v.ChooseMenuItem("Rename"); err != nil {
		t.Fatal(err)
	}
	if chosen != 1 {
		t.Fatal("menu action not replayed")
	}
}
func TestScopedChildrenAndPadding(t *testing.T) {
	v := NewTester(func(c *Context) {
		Row(c).Fill().Children(func() {
			for _, key := range []string{"one", "two"} {
				Column(c.Key(key)).Width(100).Padding(3, 5, 7, 11).Children(func() { Button(c.Key("same"), key) })
			}
		})
	}, 400, 200)
	defer v.Close()
	one, ok := v.Find("one")
	if !ok {
		t.Fatal("first missing")
	}
	two, ok := v.Find("two")
	if !ok || two.X <= one.X {
		t.Fatalf("second missing or overlapping: %+v %+v", one, two)
	}
}
func TestContextMenuReplay(t *testing.T) {
	chosen := false
	v := NewTester(func(c *Context) {
		Row(c).Width(200).Height(40).Label("row").OnClick(func() {}).ContextMenu(func(m *Menu) {
			if m.Item("Rename").Chosen() {
				chosen = true
			}
		})
	}, 400, 300)
	defer v.Close()
	if err := v.RightClick("row"); err != nil {
		t.Fatal(err)
	}
	if err := v.ChooseMenuItem("Rename"); err != nil {
		t.Fatal(err)
	}
	if !chosen {
		t.Fatal("context action not replayed")
	}
}

func TestExternalInputUpdateAndConditionalSibling(t *testing.T) {
	value := "one"
	extra := false
	clicks := 0
	v := NewTester(func(c *Context) {
		Column(c).Children(func() {
			if extra {
				Text(c, "extra")
			}
			Input(c.Key("input"), &value).Label("value")
			Button(c.Key("button"), "go").OnClick(func() { clicks++ })
		})
	}, 400, 300)
	defer v.Close()
	value = "external"
	extra = true
	v.Frame()
	if value != "external" {
		t.Fatal("native buffer overwrote external update")
	}
	if err := v.Click("go"); err != nil {
		t.Fatal(err)
	}
	if clicks != 1 {
		t.Fatal("conditional subtree broke action identity")
	}
}
func TestEarliestWakeAndShortcutFollowup(t *testing.T) {
	r := NewRuntime(func(c *Context) { c.After(10 * time.Millisecond); c.After(time.Second) })
	var delays []time.Duration
	r.Wake = func(d time.Duration) { delays = append(delays, d) }
	r.View()
	if len(delays) != 1 || delays[0] != 10*time.Millisecond {
		t.Fatalf("wake requests %v", delays)
	}
	r.view = func(c *Context) { c.Shortcut(Cmd, KeyS); c.After(time.Second) }
	r.shortcuts = []InputEvent{{Key: KeyS, Mods: Cmd}}
	delays = nil
	r.View()
	if delays[len(delays)-1] != 0 || !r.needsFrame {
		t.Fatal("shortcut follow-up delayed")
	}
	r.View()
	if r.needsFrame {
		t.Fatal("follow-up did not settle")
	}
}

func TestMenuIconPaddingAndLazyBuilder(t *testing.T) {
	source := MustParseSVG([]byte(`<svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor"><path d="M12 5v14M5 12h14"/></svg>`))
	builds := 0
	iconID := ""
	v := NewTester(func(c *Context) {
		Button(c, " ").Size(32, 32).Padding(7).Label("tools").Background(Transparent).Menu(func(m *Menu) { builds++; m.Item("open") }).Children(func() { iconID = Icon(c, source).Size(18, 18).ID() })
	}, 200, 120)
	defer v.Close()
	if builds != 0 {
		t.Fatal("closed menu ran application callbacks")
	}
	button, _ := v.Find("tools")
	icon, _ := v.surface.VisibleBounds(iconID)
	if icon.W != 18 || icon.H != 18 || float32(icon.X)-button.X != 7 {
		t.Fatalf("double menu padding: button=%+v icon=%+v", button, icon)
	}
	if err := v.Click("tools"); err != nil {
		t.Fatal(err)
	}
	if builds == 0 {
		t.Fatal("open menu not built")
	}
}

func TestIntrinsicTabWidthAndBottomBorder(t *testing.T) {
	v := NewTester(func(c *Context) {
		Row(c).Height(40).Children(func() {
			Row(c).Height(30).Radius(8).BorderWidth(0, 0, 2, 0).BorderColor(RGB(0, 0, 0)).Label("tab").Children(func() { Button(c, "a-long-document-name.go").MinWidth(68).Height(28) })
		})
	}, 500, 100)
	defer v.Close()
	title, _ := v.Find("a-long-document-name.go")
	if title.W <= 68 {
		t.Fatalf("minimum width became fixed: %+v", title)
	}
}

func TestMarginPreservesCenteredWidthAndDecoratedControls(t *testing.T) {
	var cardID, buttonID string
	v := NewTester(func(c *Context) {
		Column(c).Fill().Center().Children(func() {
			card := Column(c).Width(320).MaxWidth(320).Margin(16, 0, 0, 0)
			cardID = card.ID()
			card.Children(func() {
				button := Button(c, "history").Size(100, 30).Margin(2, 3, 4, 5).Tooltip("history help").ContextMenu(func(m *Menu) { m.Item("Remove") })
				buttonID = button.ID()
			})
		})
	}, 800, 400)
	defer v.Close()
	card, _ := v.surface.Bounds(cardID)
	if card.X != 240 || card.W != 320 {
		t.Fatalf("margin wrapper lost fixed width: %+v", card)
	}
	button, _ := v.surface.Bounds(buttonID)
	if button.X != 245 || button.W != 100 || button.H != 30 {
		t.Fatalf("decorations changed control geometry: %+v", button)
	}
	if err := v.RightClick("history"); err != nil {
		t.Fatal(err)
	}
	if err := v.ChooseMenuItem("Remove"); err != nil {
		t.Fatal(err)
	}
}

func TestComposedControlHoverUsesNativeHit(t *testing.T) {
	hovered := false
	v := NewTester(func(c *Context) {
		b := Button(c, " ").Size(120, 32).Label("composed")
		hovered = b.Hovered()
		b.Children(func() { Text(c, "visible label") })
	}, 250, 100)
	defer v.Close()
	bounds, _ := v.Find("visible label")
	v.Move(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
	if !hovered {
		t.Fatal("decorative text intercepted composed control hover")
	}
	v.Move(220, 80)
	if hovered {
		t.Fatal("control stayed hovered outside native target")
	}
}

func TestSplitExternalSizingAndPointerResize(t *testing.T) {
	size := float32(120)
	v := NewTester(func(c *Context) { Split(c, &size, func() { Text(c, "left") }, func() { Text(c, "right") }).Fill() }, 600, 240)
	defer v.Close()
	size = 210
	v.Frame()
	right, _ := v.Find("right")
	if right.X != 211 {
		t.Fatalf("external pane width overwritten: size=%v right=%+v", size, right)
	}
	v.Press(210, 120)
	v.Move(255, 120)
	v.Release(255, 120)
	if size != 255 {
		t.Fatalf("native drag lost after external update: %v", size)
	}
}

func TestAbsoluteTooltipPositionAppliedOnce(t *testing.T) {
	clicked := 0
	v := NewTester(func(c *Context) {
		Box(c).Size(120, 60).Children(func() {
			Button(c, " ").Absolute().Top(4).Right(6).Size(18, 18).Label("close overlay").Tooltip("close help").OnClick(func() { clicked++ })
		})
	}, 240, 120)
	defer v.Close()
	b, _ := v.Find("close overlay")
	if b.X != 96 || b.Y != 4 || b.W != 18 || b.H != 18 {
		t.Fatalf("tooltip repeated absolute offsets: %+v", b)
	}
	if err := v.Click("close overlay"); err != nil {
		t.Fatal(err)
	}
	if clicked != 1 {
		t.Fatal("positioned icon action failed")
	}
}

func TestBaseButtonDoesNotPaintUnselectedHistoryRows(t *testing.T) {
	v := NewTester(func(c *Context) {
		Column(c).Fill().Background(RGB(248, 248, 247)).Children(func() { ButtonBase(c).Size(180, 28).Children(func() { Text(c, "history") }) })
	}, 240, 100)
	defer v.Close()
	pixel := v.Image().RGBAAt(160, 14)
	if pixel.R != 248 || pixel.G != 248 || pixel.B != 247 {
		t.Fatalf("base button added an unsolicited surface fill: %v", pixel)
	}
}
