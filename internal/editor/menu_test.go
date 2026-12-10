package editor

import (
	"omnicode/internal/ui"
	"reflect"
	"testing"
)

func menuTester(st *State) *ui.Tester {
	return ui.NewTester(func(c *ui.Context) { View(c, st).Fill() }, 800, 600)
}
func TestEditorContextMenuOrderAndClipboard(t *testing.T) {
	st := &State{Buffer: NewBuffer("hello 中文\nsecond"), OnDefinition: func(int) {}}
	v := menuTester(st)
	v.RightClickAt(100, 15)
	want := []string{"Go to Definition", "Cut", "Copy", "Paste", "Select All", "Toggle Comment", "Selection", "Transform", "Folding"}
	if got := v.Menu(); !reflect.DeepEqual(got, want) {
		t.Fatalf("menu %v", got)
	}
	v.CloseMenu()
	st.Select(6, 12)
	v.Frame()
	v.RightClickAt(125, 15)
	if err := v.ChooseMenuItem("Copy"); err != nil {
		t.Fatal(err)
	}
	if editorClipboard.text != "中文" {
		t.Fatalf("copied %q", editorClipboard.text)
	}
	st.Select(st.Buffer.Len(), st.Buffer.Len())
	v.Frame()
	v.RightClickAt(120, 35)
	if err := v.ChooseMenuItem("Paste"); err != nil {
		t.Fatal(err)
	}
	if st.Buffer.String() != "hello 中文\nsecond中文" {
		t.Fatal(st.Buffer.String())
	}
	st.Run(Undo)
	if st.Buffer.String() != "hello 中文\nsecond" {
		t.Fatal("paste undo")
	}
}
func TestEditorWholeLineAndMultiselectionClipboard(t *testing.T) {
	st := &State{Buffer: NewBuffer("one\ntwo\nthree")}
	var c *ui.Context
	v := ui.NewTester(func(ctx *ui.Context) { c = ctx; View(ctx, st).Fill() }, 800, 600)
	st.Select(5, 5)
	st.copyMenu(c, false)
	st.Select(1, 1)
	st.pasteMenu(c.ReadClipboard())
	if st.Buffer.String() != "two\none\ntwo\nthree" {
		t.Fatal(st.Buffer.String())
	}
	st.Run(Undo)
	st.SetSelections(Selection{0, 3}, Selection{4, 7})
	st.copyMenu(c, true)
	if st.Buffer.String() != "\n\nthree" {
		t.Fatal(st.Buffer.String())
	}
	st.Run(Undo)
	st.SetSelections(Selection{0, 3}, Selection{4, 7})
	st.pasteMenu(c.ReadClipboard())
	if st.Buffer.String() != "one\ntwo\nthree" {
		t.Fatal(st.Buffer.String())
	}
	v.Frame()
}
func TestEditorReadOnlyMenuAndTransforms(t *testing.T) {
	st := &State{Buffer: NewBuffer("b\na\nb\n"), ReadOnly: true}
	v := menuTester(st)
	v.RightClickAt(90, 15)
	for _, a := range v.Runtime.Surface.Accessibility() {
		if (a.Label == "Cut" || a.Label == "Paste") && !a.Disabled {
			t.Fatal("enabled readonly action", a.Label)
		}
	}
	for _, label := range v.Menu() {
		if label == "Transform" || label == "Toggle Comment" {
			t.Fatal("readonly menu", label)
		}
	}
	v.CloseMenu()
	st.ReadOnly = false
	st.Select(0, st.Buffer.Len())
	v.Frame()
	v.RightClickAt(90, 15)
	if err := v.ChooseMenuItem("Transform"); err != nil {
		t.Fatal(err)
	}
	if err := v.ChooseMenuItem("Unique Lines"); err != nil {
		t.Fatal(err)
	}
	if st.Buffer.String() != "b\na\n" {
		t.Fatal(st.Buffer.String())
	}
	st.Run(Undo)
	if st.Buffer.String() != "b\na\nb\n" {
		t.Fatal("transform undo")
	}
}
func TestEditorMenuCaseCommentAndSelectionActions(t *testing.T) {
	for _, tc := range []struct{ kind, want string }{{"Snake Case", "http_server_name"}, {"Kebab Case", "http-server-name"}, {"Camel Case", "httpServerName"}, {"Pascal Case", "HttpServerName"}} {
		st := &State{Buffer: NewBuffer("HTTPServerName")}
		st.Select(0, st.Buffer.Len())
		st.transformMenu(tc.kind)
		if st.Buffer.String() != tc.want {
			t.Fatalf("%s: %q", tc.kind, st.Buffer.String())
		}
		st.Run(Undo)
		if st.Buffer.String() != "HTTPServerName" {
			t.Fatal("undo")
		}
	}
	st := &State{Buffer: NewBuffer("\tfirst\n\tsecond")}
	st.Buffer.SetLanguage(LanguageFor("a.go"))
	st.Select(0, st.Buffer.Len())
	st.toggleComment()
	if st.Buffer.String() != "\t// first\n\t// second" {
		t.Fatal(st.Buffer.String())
	}
	st.Select(0, st.Buffer.Len())
	st.toggleComment()
	if st.Buffer.String() != "\tfirst\n\tsecond" {
		t.Fatal(st.Buffer.String())
	}
	st.Select(0, st.Buffer.Len())
	st.splitSelectionLines()
	if len(st.Selections()) != 2 {
		t.Fatal("split selections")
	}
}

func TestEditorSelectionAndFoldingSubmenus(t *testing.T) {
	st := &State{Buffer: NewBuffer("func f() {\n\tvalue(value)\n}\n")}
	st.Buffer.SetLanguage(LanguageFor("a.go"))
	v := menuTester(st)
	st.Select(12, 17)
	v.Frame()
	v.RightClickAt(115, 36)
	if err := v.ChooseMenuItem("Selection"); err != nil {
		t.Fatal(err)
	}
	if err := v.ChooseMenuItem("Select All Occurrences"); err != nil {
		t.Fatal(err)
	}
	if len(st.Selections()) != 2 {
		t.Fatal("occurrences", st.Selections())
	}
	st.Select(10, 10)
	v.Frame()
	v.RightClickAt(100, 15)
	if err := v.ChooseMenuItem("Folding"); err != nil {
		t.Fatal(err)
	}
	if err := v.ChooseMenuItem("Fold All"); err != nil {
		t.Fatal(err)
	}
	if !st.native.Folded[0] {
		t.Fatal("fold all did not hide block")
	}
	st.native.SetAllFolds(false)
	if len(st.native.Folded) != 0 {
		t.Fatal("unfold all")
	}
	st.Select(18, 23)
	st.expandSelection()
	if st.SelectedText() != "(value)" {
		t.Fatal("bracket expand", st.SelectedText())
	}
}
func TestEditorJoinAndTrimMenuSemantics(t *testing.T) {
	st := &State{Buffer: NewBuffer("  call(\n    value\n)\nlast  ")}
	st.Select(3, 3)
	st.transformMenu("Join Lines")
	if st.Buffer.String() != "  call(value\n)\nlast  " {
		t.Fatal(st.Buffer.String())
	}
	st.Select(0, 2)
	st.transformMenu("Trim Trailing Whitespace")
	if st.Buffer.String() != "  call(value\n)\nlast" {
		t.Fatal("trim must cover entire document", st.Buffer.String())
	}
	st.Run(Undo)
	if st.Buffer.String() != "  call(value\n)\nlast  " {
		t.Fatal("trim undo")
	}
}

func TestEveryEditorTransformAndUndo(t *testing.T) {
	cases := []struct{ kind, source, want string }{
		{"Upper Case", "Ä hello 中文", "Ä HELLO 中文"},
		{"Lower Case", "Ä HELLO 中文", "ä hello 中文"},
		{"Title Case", "ä hELLO 中文", "Ä Hello 中文"},
		{"Snake Case", "HTTPServer 中文", "http_server_中文"},
		{"Kebab Case", "HTTPServer 中文", "http-server-中文"},
		{"Camel Case", "http_server 中文", "httpServer中文"},
		{"Pascal Case", "http_server 中文", "HttpServer中文"},
		{"Sort Lines", "z\n\n中\na", "\na\nz\n中"},
		{"Reverse Lines", "z\n\n中\na", "a\n中\n\nz"},
		{"Unique Lines", "中\n\n中\n\na", "中\n\na"},
		{"Join Lines", "call(\n 中\n)", "call(中)"},
		{"Trim Trailing Whitespace", "中 \n\t\nlast\t", "中\n\nlast"},
	}
	for _, tc := range cases {
		t.Run(tc.kind, func(t *testing.T) {
			st := &State{Buffer: NewBuffer(tc.source)}
			st.Select(0, st.Buffer.Len())
			st.transformMenu(tc.kind)
			if st.Buffer.String() != tc.want {
				t.Fatalf("got %q want %q", st.Buffer.String(), tc.want)
			}
			st.Run(Undo)
			if st.Buffer.String() != tc.source {
				t.Fatal("not atomic undo")
			}
		})
	}
	st := &State{Buffer: NewBuffer("a\n\nb\n")}
	st.Select(0, 3)
	st.splitSelectionLines()
	if got := st.Selections(); len(got) != 2 || got[1] != (Selection{2, 2}) {
		t.Fatal("split boundary/empty line", got)
	}
}
func TestEditorMenuReturnsFocusAndPreservesCaret(t *testing.T) {
	st := &State{Buffer: NewBuffer("hello")}
	v := menuTester(st)
	st.Select(0, 5)
	v.Frame()
	v.RightClickAt(100, 15)
	if err := v.ChooseMenuItem("Copy"); err != nil {
		t.Fatal(err)
	}
	v.Type("中文")
	if st.Buffer.String() != "中文" {
		t.Fatal("typing lost focus after copy", st.Buffer.String())
	}
	st.Run(Undo)
	st.Buffer.SetLanguage(LanguageFor("a.go"))
	st.Select(2, 2)
	st.toggleComment()
	if st.Cursor() != 5 || st.Selection().Start() != st.Selection().End() {
		t.Fatal("comment must retain caret", st.Selection())
	}
	st.transformMenu("Sort Lines")
	if st.Selection().Start() != st.Selection().End() {
		t.Fatal("line transform expanded caret")
	}
}
