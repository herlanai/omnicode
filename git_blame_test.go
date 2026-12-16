package main

import (
	"context"
	native "github.com/herlanai/omnigo/omniui/baseui"
	"omnicode/internal/editor"
	"omnicode/internal/ui"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGitBlameWorkingBuffer(t *testing.T) {
	_, project := gitTestRepo(t)
	root := project.Path
	name := "src/名字 [1].go"
	gitWrite(t, root, name, "first\nsecond\nthird\n")
	gitOK(t, root, "add", ".")
	gitOK(t, root, "commit", "-m", "first")
	gitWrite(t, root, name, "first\nchanged\nthird\n")
	gitOK(t, root, "commit", "-am", "second", "--author=Another Author <another@example.invalid>")
	result := readBlame(context.Background(), filepath.Join(root, name), "first\n新行\nchanged\nthird\n", blameRef{}, false)
	lines, err := result.lines, result.err
	if err != nil || len(lines) != 5 || lines[0].author != "Test" || lines[1].hash != "" || lines[2].author != "Another Author" || lines[3].hash != lines[0].hash || lines[4] != nil {
		t.Fatalf("%v %v", lines, err)
	}
}

func TestBlameRevisionActionsAcrossRename(t *testing.T) {
	_, project := gitTestRepo(t)
	root := project.Path
	ctx := context.Background()
	old := "old dir/名字.go"
	gitWrite(t, root, old, "first\nsecond\nthird\n")
	gitOK(t, root, "add", ".")
	gitOK(t, root, "commit", "-m", "initial")
	gitOK(t, root, "mv", old, "new.go")
	gitWrite(t, root, "new.go", "first\nnew\nthird\n")
	gitOK(t, root, "commit", "-am", "rename")
	if err := os.Remove(filepath.Join(root, "old dir")); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	got := readBlame(ctx, filepath.Join(root, "new.go"), "first\nnew\nthird\n", blameRef{}, false)
	if got.err != nil {
		t.Fatal(got.err)
	}
	req := blameRequest{root: root, line: *got.lines[1], historyPath: "new.go"}
	diff := req.load(ctx, "Show Diff")
	if diff.err != nil || diff.old != "first\nsecond\nthird\n" || diff.text != "first\nnew\nthird\n" {
		t.Fatalf("%+v", diff)
	}
	history := req.load(ctx, "Show in File History")
	if history.err != nil || !strings.Contains(history.text, "initial") || !strings.Contains(history.text, req.line.hash) {
		t.Fatalf("%+v", history)
	}
	prior := readBlame(ctx, filepath.Join(root, old), diff.old, blameRef{root, req.line.previous}, false)
	if prior.err != nil || prior.lines[0].path != old || prior.lines[0].hash != got.lines[0].hash {
		t.Fatalf("%+v", prior)
	}
}

func TestBlameMenuLineAndClipboard(t *testing.T) {
	d := newDocument("demo.go", "first\nsecond\nthird")
	d.path = "/test/demo.go"
	d.startBlame(blameRef{}, blameOptions{}, time.Time{})
	d.blame.data = blameResult{root: "/test", web: "https://gitlab.com/a/b", lines: []*blameRange{{hash: "11111111", author: "One"}, {hash: "22222222", author: "Two", date: "2026/1/2", path: "d #/文.go", offset: 4}, {}}}
	d.renderBlame()
	a := &app{}
	a.bindAnnotationMenu(d)
	d.state.ToggleAnnotations = d.stopBlame
	v := ui.NewTester(func(c *ui.Context) { editor.View(c, d.state).Fill() }, 800, 500)
	defer v.Close()
	var items []native.MenuItem
	v.Runtime.Surface.SetContextMenuPresenter(func(m []native.MenuItem, x, y float64) bool { items = m; return true })
	var copied, opened string
	v.Runtime.Clipboard = func(s string) bool { copied = s; return true }
	v.Runtime.OpenLink = func(s string) error { opened = s; return nil }
	item := func(list []native.MenuItem, name string) native.MenuItem {
		t.Helper()
		for _, i := range list {
			if i.Label == name {
				return i
			}
		}
		t.Fatalf("missing %s", name)
		return native.MenuItem{}
	}
	v.RightClickAt(22, 30)
	if len(items) == 0 || items[0].Label != "Close Annotations" {
		t.Fatal("missing close command")
	}
	item(items, "Copy Revision Number").Action()
	if copied != "22222222" {
		t.Fatal(copied)
	}
	item(item(items, "View in Browser").Children, "File at Line").Action()
	if opened != "https://gitlab.com/a/b/-/blob/22222222/d%20%23/%E6%96%87.go#L5" {
		t.Fatal(opened)
	}
	item(item(items, "View").Children, "Date").Action()
	if d.state.Annotations[1] != "Two" {
		t.Fatal(d.state.Annotations)
	}
	v.Frame()
	v.RightClickAt(22, 52)
	if !item(items, "Copy Revision Number").Disabled || !item(items, "Annotate Revision").Disabled {
		t.Fatal("uncommitted line actions enabled")
	}
	item(items, "Close Annotations").Action()
	if d.blame != nil || d.state.Annotations != nil {
		t.Fatal("not closed")
	}
}
