package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"omnicode/internal/ui"
)

func TestBackgroundOpen(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "generated.go")
	source := strings.Repeat("var sample = 123 // 中文\n", 12000)
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	a := newApp("")
	a.newFile()
	old := a.current()
	a.requestOpen(path)
	a.requestOpen(path)
	if a.current() != old || len(a.opening) != 1 {
		t.Fatal("open should queue once and keep current document")
	}
	select {
	case <-a.opening[0].done:
	case <-time.After(5 * time.Second):
		t.Fatal("open timeout")
	}
	v := ui.NewTester(a.view, 900, 600)
	defer v.Close()
	defer a.closeGit()
	d := a.current()
	if d == old || d.state.Buffer.String() != source {
		t.Fatalf("failed to open: %s", a.notice)
	}
	v.SetSize(1370, 740)
	v.Type("测试")
	if !strings.Contains(d.state.Buffer.String(), "测试") {
		t.Fatal("lost editor focus")
	}
	if err := os.WriteFile(path, []byte{0}, 0600); err != nil {
		t.Fatal(err)
	}
	a.active = 0
	a.requestOpen(d.path)
	if a.current() != d || len(a.opening) != 0 {
		t.Fatal("existing tab reloaded")
	}
}

func TestBackgroundOpenStaleResult(t *testing.T) {
	a := newApp("")
	a.newFile()
	a.opening = []*fileOpen{{previous: a.current(), done: make(chan struct{})}}
	a.newFile()
	a.tickOpen(nil)
	if len(a.opening) != 0 || len(a.docs) != 2 {
		t.Fatal("stale open took focus")
	}
}

func waitForOpens(t *testing.T, a *app) {
	t.Helper()
	v := ui.NewTester(func(c *ui.Context) { a.tickOpen(c); ui.Text(c, "loading") }, 300, 100)
	defer v.Close()
	for len(a.opening) > 0 {
		select {
		case <-a.opening[0].done:
			v.Frame()
		case <-time.After(5 * time.Second):
			t.Fatal("pending file open timed out")
		}
	}
}

func TestOpenSmallFilesInOrder(t *testing.T) {
	root := t.TempDir()
	a := newApp("")
	a.newFile()
	first := a.current()
	for _, name := range []string{"one.txt", "two.txt"} {
		path := filepath.Join(root, name)
		if err := os.WriteFile(path, []byte("hello"), 0600); err != nil {
			t.Fatal(err)
		}
		a.requestOpen(path)
	}
	if len(a.opening) != 2 || a.current() != first {
		t.Fatal("small file loaded synchronously")
	}
	waitForOpens(t, a)
	if len(a.docs) != 3 || a.docs[1].name != "one.txt" || a.current().name != "two.txt" {
		t.Fatal("wrong order")
	}
}

func TestOpenNavigationAsync(t *testing.T) {
	root := t.TempDir()
	a := newApp(root)
	path := filepath.Join(root, "demo.go")
	if err := os.WriteFile(path, []byte("first\n😀hello"), 0600); err != nil {
		t.Fatal(err)
	}
	a.openLanguageLocation(path, lspRange{Start: lspPosition{Line: 1, Character: 2}, End: lspPosition{Line: 1, Character: 7}}, nil)
	waitForOpens(t, a)
	if a.current().state.SelectedText() != "hello" {
		t.Fatal("wrong UTF-16 selection")
	}
	if err := os.WriteFile(filepath.Join(root, "other.md"), []byte("# Test"), 0600); err != nil {
		t.Fatal(err)
	}
	a.openMarkdownLink(nil, a.current(), "other.md#test")
	waitForOpens(t, a)
	if a.current().md.options.Anchor != "test" {
		t.Fatal("lost markdown anchor")
	}
}
