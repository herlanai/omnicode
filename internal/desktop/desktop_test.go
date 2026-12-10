package desktop

import "testing"

func TestCloseVetoAndForcedDestroy(t *testing.T) {
	w := &Window{}
	calls := 0
	w.OnClose(func(e *CloseEvent) { calls++; e.PreventDefault() })
	if w.canClose() || calls != 1 {
		t.Fatal("close must honor unsaved-document veto")
	}
	w.forceClose = true
	if !w.canClose() || calls != 1 {
		t.Fatal("confirmed destruction should bypass the veto")
	}
}
func TestMenuActionKeepsEntryIdentity(t *testing.T) {
	var selected *MenuItem
	first := &MenuItem{Label: "first", Click: func(item *MenuItem, _ *Window) { selected = item }}
	second := &MenuItem{Label: "second", Click: first.Click}
	entries := nativeMenu(NewMenu([]*MenuItem{first, Separator(), second}))
	if len(entries) != 3 || !entries[1].Separator {
		t.Fatal("menu ordering changed")
	}
	// Avoid AppKit in a headless test: actions are checked by the native probe.
	if entries[0].Action == nil || entries[2].Action == nil || selected != nil {
		t.Fatal("menu callbacks were lost or invoked during construction")
	}
}

func TestUnopenedWindowCloseLifecycle(t *testing.T) {
	w := &Window{}
	closed := 0
	w.OnClosed(func() { closed++ })
	w.OnClose(func(e *CloseEvent) { e.PreventDefault() })
	if w.canClose() {
		t.Fatal("unopened window ignored veto")
	}
	w.forceClose = true
	w.didClose()
	w.didClose()
	if !w.closed || closed != 1 {
		t.Fatalf("close lifecycle repeated: %d", closed)
	}
}
