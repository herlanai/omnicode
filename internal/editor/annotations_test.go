package editor

import (
	native "github.com/herlanai/omnigo/omniui/baseui"
	"omnicode/internal/ui"
	"strings"
	"testing"
)

func TestAnnotationGutter(t *testing.T) {
	st := &State{Buffer: NewBuffer(strings.Repeat("func foo() {\n  return\n}\n", 300)), Theme: DefaultTheme(ui.NewTheme(false))}
	st.ToggleAnnotations = func() {
		if st.Annotations != nil {
			st.Annotations = nil
			return
		}
		st.Annotations = make([]string, 900)
		for i := range st.Annotations {
			st.Annotations[i] = "2026/1/1  Alice"
		}
	}
	v := menuTester(st)
	defer v.Close()
	var items []native.MenuItem
	v.Runtime.Surface.SetContextMenuPresenter(func(m []native.MenuItem, x, y float64) bool { items = m; return true })
	st.Select(1, 4)
	v.RightClickAt(22, 55)
	if st.SelectedText() != "unc" {
		t.Fatal("gutter moved selection")
	}
	toggle := nativeMenuItem(items, "Annotate with Git Blame")
	if toggle == nil {
		t.Fatal("missing gutter menu", items)
	}
	toggle.Action()
	v.Frame()
	for _, w := range []int{500, 1000} {
		v.SetSize(w, 400)
		r, _ := v.Runtime.Surface.Bounds(st.viewID + "/code/input")
		if r.X < 100 || r.W < float64(w)-220 {
			t.Fatal(r)
		}
		v.Scroll(float32(r.X+110), 100, 0, 200)
		v.RightClickAt(float32(r.X+110), 12)
		if nativeMenuItem(items, "Copy") == nil {
			t.Fatal("lost editor menu")
		}
	}
	v.ClickAt(20, 20)
	toggle = nativeMenuItem(items, "Close Annotations")
	if toggle == nil {
		t.Fatal("missing close command", items)
	}
	toggle.Action()
	v.Frame()
	if !strings.HasSuffix(v.Runtime.Surface.Focused(), "/code/input") {
		t.Fatal("lost focus")
	}
	if st.Annotations != nil {
		t.Fatal("annotations still visible")
	}
}

func TestAnnotationVisualRows(t *testing.T) {
	st := &State{Buffer: NewBuffer("func foo() {\n  return\n}\n" + strings.Repeat("long ", 90) + "\nlast"), Theme: DefaultTheme(ui.NewTheme(false)), Annotations: []string{"A", "B", "C", "D", "E"}, SoftWrap: true, Font: ui.Font{Size: 13}, LineHeight: 1.5}
	st.Buffer.SetLanguage(LanguageFor("foo.go"))
	v := menuTester(st)
	defer v.Close()
	st.native.SetFold(0, true)
	v.Frame()
	id := st.viewID + "/code/input"
	r, _ := v.Runtime.Surface.Bounds(id)
	row := st.annotationLine(v.Runtime.Surface, id, r, st.lineHeight())
	if row(3) != 1 || row(4) <= 2 {
		t.Fatalf("fold/wrap rows: %d %d", row(3), row(4))
	}
	st.native.SetFold(0, false)
	v.Frame()
	row = st.annotationLine(v.Runtime.Surface, id, r, st.lineHeight())
	if row(3) != 3 {
		t.Fatal("stale row after unfold", row(3))
	}
}
