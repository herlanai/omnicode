package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"omnicode/internal/ui"
)

func TestExplorerFilenameFilter(t *testing.T) {
	a := newApp(t.TempDir())
	for _, rel := range []string{"api/Repo.go", "ui/repository.ts", "repo/other.go", ".git/repo.txt"} {
		path := filepath.Join(a.root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		put(t, path, "package example")
	}
	a.refresh()
	v := ui.NewTester(a.view, 1100, 720)
	if err := v.Click("按文件名筛选"); err != nil {
		t.Fatal(err)
	}
	v.Type("REPO")
	end := time.Now().Add(3 * time.Second)
	for len(a.fileFilter.matches) == 0 && time.Now().Before(end) {
		v.Frame()
		time.Sleep(time.Millisecond)
	}
	if len(a.fileFilter.matches) != 2 {
		t.Fatalf("query %q matched %v", a.fileFilter.query, a.fileFilter.matches)
	}
	if err := v.Click("api/Repo.go"); err != nil {
		t.Fatal(err)
	}
	waitForOpens(t, a)
	v.Frame()
	if a.current() == nil || a.current().path != filepath.Join(a.root, "api/Repo.go") {
		t.Fatal("did not open filtered file")
	}
	if err := v.Click("按文件名筛选"); err != nil {
		t.Fatal(err)
	}
	if a.fileFilter.open || a.fileFilter.query != "" || len(a.expanded) != 0 {
		t.Fatal("closing filter did not restore original tree")
	}
}

func TestExplorerClickOnlyHighlight(t *testing.T) {
	root := t.TempDir()
	put(t, filepath.Join(root, "first.go"), "package first")
	put(t, filepath.Join(root, "second.go"), "package second")
	a := newApp(root)
	v := ui.NewTester(a.view, 1100, 720)
	defer v.Close()
	r, ok := v.Find("second.go")
	if !ok || r.W < 30 {
		t.Fatal("missing file row", r)
	}
	x, y := r.X+r.W-12, r.Y+r.H/2
	sample := func() [4]uint32 {
		v.Advance(time.Second)
		red, green, blue, alpha := v.Image().At(int(x), int(y)).RGBA()
		return [4]uint32{red, green, blue, alpha}
	}
	idle := sample()
	v.Move(x, y)
	if sample() != idle {
		t.Fatal("hover highlighted file before click")
	}
	v.ClickAt(x, y)
	selected := sample()
	if selected == idle || a.treeSelection != filepath.Join(a.root, "second.go") {
		t.Fatal("click did not highlight file")
	}
	v.Move(0, 0)
	if sample() != selected {
		t.Fatal("selection disappeared after leaving row")
	}
}
