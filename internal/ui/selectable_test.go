package ui

import "testing"

func TestSelectableDocumentRetainsSelectionAcrossFrames(t *testing.T) {
	v := NewTester(func(c *Context) {
		Column(c).Fill().Children(func() { Text(c, "Read this document").FontSize(26).Selectable().FillWidth() })
	}, 500, 200)
	defer v.Close()
	r, ok := v.Find("Read this document")
	if !ok || r.H >= 60 {
		t.Fatalf("document is an input field: %+v", r)
	}
	v.ClickAt(r.X+2, r.Y+2)
	v.Key(Cmd, "a")
	before, ok := v.Runtime.Surface.CopySelection()
	if !ok || before != "Read this document" {
		t.Fatalf("copy=%q", before)
	}
	v.Frame()
	v.Type("must not edit")
	after, ok := v.Runtime.Surface.CopySelection()
	if !ok || after != before {
		t.Fatalf("read-only selection lost: %q", after)
	}
}
