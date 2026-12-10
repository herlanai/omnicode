package main

import (
	"math"
	"path/filepath"
	"testing"

	"omnicode/internal/ui"
)

func aiLayoutBounds(t *testing.T, v *ui.Tester, label string) ui.Rect {
	t.Helper()
	r, ok := v.Find(label)
	if !ok || r.W <= 0 || r.H <= 0 {
		t.Fatalf("%s not visible: %+v", label, r)
	}
	return r
}
func aiLayoutNear(t *testing.T, got, want float32, reason string) {
	t.Helper()
	if math.Abs(float64(got-want)) > 2 {
		t.Fatalf("%s: got %.2f want %.2f", reason, got, want)
	}
}
func aiLayoutDrag(t *testing.T, v *ui.Tester, near, delta float32) {
	t.Helper()
	for x := near - 12; x <= near+12; x++ {
		v.Move(x, 350)
		if v.Cursor() == ui.CursorResizeEW {
			v.Press(x, 350)
			v.Move(x+delta, 350)
			v.Release(x+delta, 350)
			v.Frame()
			return
		}
	}
	t.Fatalf("no divider near %.2f", near)
}
func TestAILayoutFixedWidthAcrossSidebarAndDividerChanges(t *testing.T) {
	a := newApp(t.TempDir())
	path := filepath.Join(a.root, "layout.go")
	put(t, path, "package main\n")
	a.open(path)
	a.current().state.Label = "Layout editor"
	a.showAI()
	v := ui.NewTester(a.view, 1500, 850)
	prompt := aiLayoutBounds(t, v, "Prompt text")
	editor := aiLayoutBounds(t, v, "Layout editor")
	if err := v.Click("切换侧栏"); err != nil {
		t.Fatal(err)
	}
	hiddenPrompt := aiLayoutBounds(t, v, "Prompt text")
	hiddenEditor := aiLayoutBounds(t, v, "Layout editor")
	aiLayoutNear(t, hiddenPrompt.W, prompt.W, "AI width after sidebar collapse")
	aiLayoutNear(t, hiddenPrompt.X, prompt.X, "AI position after sidebar collapse")
	if hiddenEditor.W <= editor.W+150 {
		t.Fatalf("middle editor did not absorb sidebar: before %+v after %+v", editor, hiddenEditor)
	}
	if err := v.Click("切换侧栏"); err != nil {
		t.Fatal(err)
	}
	aiLayoutNear(t, aiLayoutBounds(t, v, "Layout editor").W, editor.W, "editor width restored")
	aiLayoutDrag(t, v, editor.X, 45)
	moved := aiLayoutBounds(t, v, "Layout editor")
	aiLayoutNear(t, aiLayoutBounds(t, v, "Prompt text").W, prompt.W, "left divider preserves AI width")
	aiLayoutNear(t, moved.X, editor.X+45, "left divider moves editor edge")
	aiLayoutDrag(t, v, moved.X+moved.W, -65)
	draggedPrompt := aiLayoutBounds(t, v, "Prompt text")
	aiLayoutNear(t, draggedPrompt.W, prompt.W+65, "AI divider grows panel")
	if err := v.Click("切换侧栏"); err != nil {
		t.Fatal(err)
	}
	aiLayoutNear(t, aiLayoutBounds(t, v, "Prompt text").W, draggedPrompt.W, "custom AI width survives collapse")
	if err := v.Click("切换侧栏"); err != nil {
		t.Fatal(err)
	}
	aiLayoutNear(t, aiLayoutBounds(t, v, "Prompt text").W, draggedPrompt.W, "custom AI width survives expand")
	// Resize the same native surface, retaining the application's preferred width.
	if err := v.Runtime.Surface.Resize(400, 850); err != nil {
		t.Fatal(err)
	}
	v.Runtime.SetSize(400, 850)
	v.Frame()
	small := aiLayoutBounds(t, v, "Prompt text")
	if small.W >= draggedPrompt.W-2 {
		t.Fatalf("small window did not constrain AI width: %+v", small)
	}
	if small.X < 0 || small.X+small.W > 401 {
		t.Fatalf("narrow-window AI outside viewport: %+v", small)
	}
	if err := v.Runtime.Surface.Resize(1500, 850); err != nil {
		t.Fatal(err)
	}
	v.Runtime.SetSize(1500, 850)
	v.Frame()
	aiLayoutNear(t, aiLayoutBounds(t, v, "Prompt text").W, draggedPrompt.W, "restored window retains preferred AI width")
}
