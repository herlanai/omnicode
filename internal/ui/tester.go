package ui

import (
	"fmt"
	native "github.com/herlanai/omnigo/omniui/baseui"
	"image"
	"strings"
	"time"
)

// Tester drives the same native OmniGo Surface used by the application host.
// Interaction helpers never invoke application callbacks behind the renderer.
type Tester struct {
	Runtime    *Runtime
	surface    *native.Surface
	image      *image.RGBA
	err        error
	clock      time.Duration
	menuAnchor string
}

func NewTester(view View, width, height int) *Tester {
	s, e := native.NewSurface(width, height, native.NewTheme(false))
	if e != nil {
		panic(e)
	}
	r := NewRuntime(view)
	r.Surface = s
	r.SetSize(float32(width), float32(height))
	t := &Tester{Runtime: r, surface: s}
	t.Frame()
	return t
}
func (t *Tester) Frame() {
	if t.err != nil {
		panic(t.err)
	}
	t.Runtime.BeforeRender(t.surface)
	root := t.Runtime.View()
	if e := t.surface.Mount(root); e != nil {
		panic(e)
	}
	t.Runtime.AfterMount()
	img, e := t.surface.Render()
	if e != nil {
		panic(e)
	}
	t.image = img
	if t.Runtime.needsFrame {
		t.Runtime.needsFrame = false
		t.Frame()
	}
}
func (t *Tester) Image() *image.RGBA { t.Frame(); return t.image }
func (t *Tester) Texts() []string {
	var out []string
	for _, a := range t.surface.Accessibility() {
		if a.Label != "" {
			out = append(out, a.Label)
		}
		if a.Value != "" {
			out = append(out, a.Value)
		}
	}
	return out
}
func (t *Tester) HasText(s string) bool {
	for _, v := range t.Texts() {
		if strings.Contains(v, s) {
			return true
		}
	}
	return false
}
func (t *Tester) Find(label string) (Rect, bool) {
	for _, a := range t.surface.Accessibility() {
		if a.Label == label || a.Value == label || a.ID == label {
			r, _ := t.surface.VisibleBounds(a.ID)

			return rect(r), true
		}
	}
	return Rect{}, false
}
func (t *Tester) Click(label string) error {
	r, ok := t.Find(label)
	if !ok {
		return fmt.Errorf("ui: control %q not found", label)
	}
	if r.W <= 0 || r.H <= 0 {
		return fmt.Errorf("ui: control %q is outside the visible viewport", label)
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	if target := t.surface.HitTest(float64(x), float64(y)); target == "" {
		return fmt.Errorf("ui: control %q has no native pointer target", label)
	}
	t.ClickAt(x, y)
	return t.err
}
func (t *Tester) ClickAt(x, y float32) { t.Press(x, y); t.Release(x, y) }
func (t *Tester) Press(x, y float32) {
	t.err = t.Runtime.Pointer(native.PointerEvent{Kind: "down", X: float64(x), Y: float64(y)})
	t.Frame()
}
func (t *Tester) Release(x, y float32) {
	t.err = t.Runtime.Pointer(native.PointerEvent{Kind: "up", X: float64(x), Y: float64(y)})
	t.Frame()
}
func (t *Tester) Move(x, y float32) {
	t.err = t.Runtime.Pointer(native.PointerEvent{Kind: "move", X: float64(x), Y: float64(y)})
	t.Frame()
}
func (t *Tester) RightClick(label string) error {
	r, ok := t.Find(label)
	if !ok {
		return fmt.Errorf("ui: control %q not found", label)
	}
	if r.W <= 0 || r.H <= 0 {
		return fmt.Errorf("ui: control %q is outside the visible viewport", label)
	}
	t.RightClickAt(r.X+r.W/2, r.Y+r.H/2)
	return t.err
}
func (t *Tester) RightClickAt(x, y float32) {
	for _, kind := range []string{"down", "up"} {
		t.err = t.Runtime.Pointer(native.PointerEvent{Kind: kind, Button: 1, X: float64(x), Y: float64(y)})
		t.Frame()
	}
}
func (t *Tester) Key(m Modifiers, k Key) { t.err = t.Runtime.Key(keyEvent(m, k)); t.Frame() }
func (t *Tester) Type(value string)      { t.err = t.Runtime.TextInput(value); t.Frame() }
func (t *Tester) Scroll(x, y, dx, dy float32) {
	t.err = t.surface.Wheel(native.WheelEvent{X: float64(x), Y: float64(y), DeltaX: float64(dx), DeltaY: float64(dy)})
	t.Frame()
}
func (t *Tester) SetSize(w, h int) {
	t.err = t.surface.Resize(w, h)
	t.Runtime.SetSize(float32(w), float32(h))
	t.Frame()
}
func (t *Tester) Advance(d time.Duration) {
	t.clock += d
	t.Runtime.SetNow(t.Runtime.clock.Add(d))
	t.err = t.surface.Advance(t.clock)
	t.Frame()
}
func (t *Tester) Menu() []string {
	var labels []string
	for _, a := range t.surface.Accessibility() {
		if strings.Contains(a.Role, "menuitem") {
			labels = append(labels, a.Label)
		}
	}
	return labels
}
func (t *Tester) ChooseMenuItem(label string) error {
	for _, a := range t.surface.Accessibility() {
		if strings.HasPrefix(a.Role, "menuitem") && a.Label == label {
			t.surface.Focus(a.ID)
			t.Frame()
			return t.Click(label)
		}
	}
	return fmt.Errorf("ui: menu item %q not found", label)
}
func (t *Tester) CloseMenu()         { t.Key(0, KeyEscape) }
func (t *Tester) Cursor() CursorType { return CursorType(t.surface.Cursor()) }

func (t *Tester) Send(event InputEvent) {
	switch event.Kind {
	case InputKeyDown:
		t.Key(event.Mods, event.Key)
	case InputText:
		t.Type(event.Text)
	case InputPointerDown:
		t.ClickAt(event.X, event.Y)
	}
}
func (t *Tester) Close() error { return t.surface.Close() }
