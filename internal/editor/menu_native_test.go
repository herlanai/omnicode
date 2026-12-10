package editor

import (
	native "github.com/herlanai/omnigo/omniui/baseui"
	"strings"
	"testing"
)

func nativeMenuItem(items []native.MenuItem, label string) *native.MenuItem {
	for i := range items {
		if items[i].Label == label {
			return &items[i]
		}
		if got := nativeMenuItem(items[i].Children, label); got != nil {
			return got
		}
	}
	return nil
}
func TestNativeEditorMenuSelectionCancelAndEditing(t *testing.T) {
	st := &State{Buffer: NewBuffer("hello 中文\nsecond")}
	v := menuTester(st)
	var items []native.MenuItem
	v.Runtime.Surface.SetContextMenuPresenter(func(got []native.MenuItem, x, y float64) bool { items = got; return true })
	st.Select(6, 12)
	v.Frame()
	v.RightClickAt(125, 15)
	if st.SelectedText() != "中文" {
		t.Fatal("right click changed selected Unicode text")
	}
	if !strings.HasSuffix(v.Runtime.Surface.Focused(), "/code/input") {
		t.Fatal("native menu stole text focus")
	}
	before := st.Buffer.Version()
	v.Frame()
	if st.Buffer.Version() != before || st.SelectedText() != "中文" {
		t.Fatal("native cancel changed document or selection")
	}
	copy := nativeMenuItem(items, "Copy")
	if copy == nil {
		t.Fatal("missing Copy")
	}
	copy.Action()
	v.Frame()
	if editorClipboard.text != "中文" {
		t.Fatal("copied wrong selection", editorClipboard.text)
	}
	v.Type("替换")
	if st.Buffer.String() != "hello 替换\nsecond" {
		t.Fatal("typing after native menu", st.Buffer.String())
	}
	st.Run(Undo)
	st.Select(6, 12)
	v.Frame()
	v.RightClickAt(125, 15)
	cut := nativeMenuItem(items, "Cut")
	cut.Action()
	v.Frame()
	if st.Buffer.String() != "hello \nsecond" {
		t.Fatal("native cut")
	}
	paste := nativeMenuItem(items, "Paste")
	paste.Action()
	v.Frame()
	if st.Buffer.String() != "hello 中文\nsecond" {
		t.Fatal("native paste")
	}
}
func TestNativeEditorSubmenuReadOnlyAndDefinition(t *testing.T) {
	definition := -1
	st := &State{Buffer: NewBuffer("hello"), OnDefinition: func(at int) { definition = at }}
	v := menuTester(st)
	var items []native.MenuItem
	v.Runtime.Surface.SetContextMenuPresenter(func(got []native.MenuItem, x, y float64) bool { items = got; return true })
	st.Select(0, 5)
	v.Frame()
	v.RightClickAt(100, 15)
	nativeMenuItem(items, "Go to Definition").Action()
	if definition != 5 {
		t.Fatal("definition cursor", definition)
	}
	nativeMenuItem(items, "Upper Case").Action()
	v.Frame()
	if st.Buffer.String() != "HELLO" {
		t.Fatal("nested native transform")
	}
	st.Run(Undo)
	if st.Buffer.String() != "hello" {
		t.Fatal("native transform undo")
	}
	st.ReadOnly = true
	v.Frame()
	v.RightClickAt(100, 15)
	if !nativeMenuItem(items, "Cut").Disabled || !nativeMenuItem(items, "Paste").Disabled || nativeMenuItem(items, "Transform") != nil {
		t.Fatal("read-only native menu contract")
	}
	nativeMenuItem(items, "Cut").Action()
	if st.Buffer.String() != "hello" {
		t.Fatal("disabled native action edited document")
	}
}
