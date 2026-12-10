package editor

import (
	"testing"

	native "github.com/herlanai/omnigo/omniui/baseui"
	"omnicode/internal/ui"
)

func TestUnicodeOffsetsHistoryAndSavedState(t *testing.T) {
	b := NewBuffer("a中文\r\nb")
	if b.String() != "a中文\nb" || b.LineEnding() != "\r\n" || b.Modified() {
		t.Fatal("normalization")
	}
	st := &State{Buffer: b}
	st.Select(1, 7)
	if st.SelectedText() != "中文" {
		t.Fatal(st.SelectedText())
	}
	st.Insert("替换")
	if b.String() != "a替换\nb" || st.Cursor() != 7 || !b.Modified() {
		t.Fatalf("insert %q caret %d", b.String(), st.Cursor())
	}
	v := b.Version()
	st.Run(Undo)
	if b.String() != "a中文\nb" || b.Modified() || b.Version() <= v {
		t.Fatal("undo version/save baseline")
	}
	st.Run(Redo)
	b.MarkSaved()
	if b.Modified() {
		t.Fatal("saved marker")
	}
}
func TestSnapshotAndMultipleSelections(t *testing.T) {
	b := NewBuffer("one\n二\nthree\n")
	s := b.Snapshot()
	if s.LineCount() != 4 || s.LineStart(2) != 8 || s.LineEnd(1) != 7 || b.Pos(8).Line != 2 {
		t.Fatal("line geometry")
	}
	st := &State{Buffer: b}
	st.SetSelections(Selection{0, 3}, Selection{8, 13})
	st.Insert("x")
	if b.String() != "x\n二\nx\n" {
		t.Fatal(b.String())
	}
	if s.String() != "one\n二\nthree\n" {
		t.Fatal("snapshot mutated")
	}
	st.Run(Undo)
	if b.String() != s.String() {
		t.Fatal("multi-selection edit not atomic")
	}
}
func TestReadOnlyAndStaleCompletions(t *testing.T) {
	st := &State{Buffer: NewBuffer("中文Pr")}
	st.Select(8, 8)
	st.ShowCompletions(6, []Completion{{Label: "Println"}})
	if !st.applyCompletion(0) || st.Buffer.String() != "中文Println" {
		t.Fatal(st.Buffer.String())
	}
	st.ShowCompletions(6, []Completion{{Label: "Bad"}})
	st.Buffer.Set("other")
	if st.applyCompletion(0) || st.Buffer.String() != "other" {
		t.Fatal("stale completion applied")
	}
	st.ReadOnly = true
	st.Select(0, 5)
	st.Insert("oops")
	st.Run(Delete)
	st.Run(Undo)
	if st.Buffer.String() != "other" {
		t.Fatal("read-only mutation")
	}
}
func TestNativeEditorCompletionInput(t *testing.T) {
	st := &State{Buffer: NewBuffer("fmt.Pr"), Label: "editor"}
	surface, err := native.NewSurface(640, 400, native.NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	defer surface.Close()
	runtime := ui.NewRuntime(func(c *ui.Context) { View(c, st).Fill().AutoFocus() })
	runtime.BeforeRender(surface)
	if err := surface.Mount(runtime.View()); err != nil {
		t.Fatal(err)
	}
	runtime.AfterMount()
	for _, entry := range surface.Accessibility() {
		if entry.Role == "textbox" {
			surface.Focus(entry.ID)
			break
		}
	}
	st.Select(6, 6)
	st.ShowCompletions(4, []Completion{{Label: "Println"}})
	runtime.BeforeRender(surface)
	if err := surface.Mount(runtime.View()); err != nil {
		t.Fatal(err)
	}
	if err := runtime.Key(native.KeyEvent{Key: "Tab"}); err != nil {
		t.Fatal(err)
	}
	if st.Buffer.String() != "fmt.Println" {
		t.Fatalf("completion not inserted; focused=%s text=%q", surface.Focused(), st.Buffer.String())
	}
}

func TestNativeFindInputDoesNotEditDocument(t *testing.T) {
	st := &State{Buffer: NewBuffer("one two one"), Label: "document"}
	tester := ui.NewTester(func(c *ui.Context) { View(c, st).Fill().AutoFocus() }, 640, 400)
	tester.Key(ui.Cmd, "F")
	tester.Type("one")
	if st.Buffer.String() != "one two one" {
		t.Fatalf("find typed into document: %q", st.Buffer.String())
	}
	if st.native.Find.Query == nil || st.native.Find.Query.String() != "one" {
		t.Fatalf("find input did not receive focus: %s open=%v query=%v", tester.Runtime.Surface.Focused(), st.native.Find.Open, st.native.Find.Query)
	}
	count, _ := st.FindMatches()
	if count != 2 {
		t.Fatal("find matches", count)
	}
}

func TestMulticursorKeyboardAndReplaceUndo(t *testing.T) {
	st := &State{Buffer: NewBuffer("one 二 one")}
	st.Select(0, 3)
	st.input(ui.InputEvent{Kind: ui.InputKeyDown, Key: "D", Mods: ui.Cmd})
	if len(st.Selections()) != 2 {
		t.Fatal(st.Selections())
	}
	st.input(ui.InputEvent{Kind: ui.InputText, Text: "新"})
	if st.Buffer.String() != "新 二 新" {
		t.Fatal(st.Buffer.String())
	}
	st.input(ui.InputEvent{Kind: ui.InputKeyDown, Key: "Backspace"})
	if st.Buffer.String() != " 二 " {
		t.Fatal(st.Buffer.String())
	}
	st.Run(Undo)
	if st.Buffer.String() != "新 二 新" {
		t.Fatal("multicursor undo", st.Buffer.String())
	}
	if st.ReplaceAll("新", "change") != 2 || st.Buffer.String() != "change 二 change" {
		t.Fatal("replace all", st.Buffer.String())
	}
	st.Run(Undo)
	if st.Buffer.String() != "新 二 新" {
		t.Fatal("replace undo")
	}
}

func TestNativeIMECommitEditsAllCursorsOnce(t *testing.T) {
	st := &State{Buffer: NewBuffer("A😀B C😀D"), Label: "document"}
	calls := 0
	st.OnCompletion = func(CompletionRequest) { calls++ }
	tester := ui.NewTester(func(c *ui.Context) { View(c, st).Fill().AutoFocus() }, 640, 400)
	st.SetSelections(Selection{1, 5}, Selection{8, 12})
	tester.Frame()
	surface := tester.Runtime.Surface
	marked := native.TextRange{Location: 1, Length: 0}
	if err := surface.EditNativeText("中", native.TextRange{Location: -1}, &marked); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if st.Buffer.String() != "A😀B C😀D" || calls != 0 {
		t.Fatal("composition changed document")
	}
	tester.Key(0, ui.KeyDown)
	if st.Buffer.String() != "A😀B C😀D" {
		t.Fatal("candidate key changed buffer")
	}
	if err := surface.EditNativeText("中文", native.TextRange{Location: -1}, nil); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if st.Buffer.String() != "A中文B C中文D" || calls != 1 {
		t.Fatal(st.Buffer.String(), calls)
	}
	st.Run(Undo)
	if st.Buffer.String() != "A😀B C😀D" {
		t.Fatal("IME commit not one undo step")
	}
}
func TestStaleCompletionDoesNotStealArrowKeys(t *testing.T) {
	st := &State{Buffer: NewBuffer("first\nsecond"), Label: "document"}
	tester := ui.NewTester(func(c *ui.Context) { View(c, st).Fill().AutoFocus() }, 640, 400)
	st.ShowCompletions(0, []Completion{{Label: "stale"}})
	st.Buffer.Set("new\nsecond")
	st.Select(0, 0)
	tester.Frame()
	tester.Key(0, ui.KeyDown)
	if st.CursorPos().Line != 1 {
		t.Fatal("stale completion swallowed movement", st.Cursor())
	}
}

func TestCompletionPopupVisibleAndClickableWithoutResizingEditor(t *testing.T) {
	st := &State{Buffer: NewBuffer("fmt.Pr"), Label: "document"}
	tester := ui.NewTester(func(c *ui.Context) { View(c, st).Fill().AutoFocus() }, 500, 240)
	st.Select(6, 6)
	tester.Frame()
	before, _ := tester.Runtime.Surface.Bounds(st.viewID + "/code/scroll")
	st.ShowCompletions(4, []Completion{{Label: "Println", Detail: "function"}})
	tester.Frame()
	after, _ := tester.Runtime.Surface.Bounds(st.viewID + "/code/scroll")
	if after != before {
		t.Fatal("completion resized editor", before, after)
	}
	var label string
	for _, entry := range tester.Runtime.Surface.Accessibility() {
		if entry.Role == "option" {
			label = entry.Label
			if entry.Bounds.Y+entry.Bounds.H > 240 {
				t.Fatal("completion outside viewport", entry.Bounds)
			}
		}
	}
	if label == "" {
		t.Fatal("missing completion")
	}
	if err := tester.Click(label); err != nil {
		t.Fatal(err)
	}
	if st.Buffer.String() != "fmt.Println" {
		t.Fatal("completion mouse action clipped", st.Buffer.String())
	}
}
func TestHoverPopupStaysWithinViewport(t *testing.T) {
	st := &State{Buffer: NewBuffer("value"), Label: "document"}
	tester := ui.NewTester(func(c *ui.Context) { View(c, st).Fill().AutoFocus() }, 500, 240)
	st.ShowHover(0, 5, "explanation", nil)
	tester.Frame()
	r, ok := tester.Find("explanation")
	if !HoverTipsEnabled {
		if ok {
			t.Fatal("temporarily disabled hover popup is visible")
		}
		requests := 0
		st.OnHover = func(HoverRequest) { requests++ }
		point, found := tester.Runtime.Surface.TextInsertionRect(st.viewID+"/code/input", 2)
		if !found {
			t.Fatal("missing source geometry")
		}
		tester.Move(float32(point.X+1), float32(point.Y+5))
		if requests != 0 {
			t.Fatal("disabled hover still requests language service")
		}
		return
	}
	if !ok || r.Y+r.H > 240 {
		t.Fatal("hover clipped beneath editor", r, ok)
	}
}

func TestEditorInputHookRunsOncePerPhysicalKey(t *testing.T) {
	st := &State{Buffer: NewBuffer("abc"), Label: "document"}
	calls := 0
	st.OnInput = func(ui.InputEvent) bool { calls++; return false }
	tester := ui.NewTester(func(c *ui.Context) { View(c, st).Fill().AutoFocus() }, 500, 240)
	tester.Key(0, ui.KeyRight)
	if calls != 1 || st.Cursor() != 1 {
		t.Fatal("input hook dispatched more than once", calls, st.Cursor())
	}
}
func TestDiagnosticsStayInlineAndHoverInOverlay(t *testing.T) {
	st := &State{Buffer: NewBuffer("unknown value"), Label: "document"}
	tester := ui.NewTester(func(c *ui.Context) { View(c, st).Fill().AutoFocus() }, 500, 240)
	tester.Frame()
	before, _ := tester.Runtime.Surface.Bounds(st.viewID + "/code/scroll")
	st.SetDiagnostics(st.Buffer.Version(), []Diagnostic{{Start: 0, End: 7, Severity: 1, Message: "unknown identifier"}})
	tester.Frame()
	after, _ := tester.Runtime.Surface.Bounds(st.viewID + "/code/scroll")
	if before != after {
		t.Fatal("diagnostic changed document viewport")
	}
	point, ok := tester.Runtime.Surface.TextInsertionRect(st.viewID+"/code/input", 2)
	if !ok {
		t.Fatal("missing source geometry")
	}
	tester.Move(float32(point.X+1), float32(point.Y+5))
	if !HoverTipsEnabled {
		if tester.HasText("unknown identifier") {
			t.Fatal("temporarily disabled diagnostic popup is visible")
		}
		return
	}
	if !tester.HasText("unknown identifier") {
		t.Fatal("inline diagnostic hover unavailable")
	}
	r, ok := tester.Find("unknown identifier")
	if !ok || r.Y+r.H > 240 {
		t.Fatal("diagnostic tooltip clipped", r)
	}
}
