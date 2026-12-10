package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"omnicode/internal/ui"
)

// These tests exercise the shipped server through the same worker, editor
// shortcuts, context menu and result navigation used by the native application.
func pythonIntegrationWorker(t *testing.T, a *app) (*languageWorker, func()) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	t.Cleanup(cancel)
	worker := &languageWorker{kind: "python", jobs: make(chan languageJob, 1), sent: map[string]languageSnapshot{}, cancel: cancel}
	a.intelligence.servers = map[string]*languageWorker{"python": worker}
	events := make(chan intelligenceEvent, 128)
	go worker.run(ctx, a.root, events)
	wait := func() {
		t.Helper()
		for worker.navigation != nil {
			select {
			case e := <-events:
				a.applyIntelligence(e)
				if e.err != nil {
					t.Fatalf("Python language server: %v (%s)", e.err, a.notice)
				}
				if worker.failed {
					t.Fatal(a.notice)
				}
			case <-ctx.Done():
				t.Fatal("Python navigation timed out", a.notice)
			}
		}
	}
	return worker, wait
}
func TestPythonCrossFileDefinitionAndUnsavedChanges(t *testing.T) {
	if os.Getenv("OMNICODE_LSP_TEST") != "1" {
		t.Skip("requires bundled pyright; set OMNICODE_LSP_TEST=1")
	}
	a := newApp(t.TempDir())
	helperPath := filepath.Join(a.root, "helpers.py")
	helperSource := "def greet(name: str) -> str:\n    return 'Hello ' + name\n"
	mainPath := filepath.Join(a.root, "main.py")
	mainSource := "from helpers import greet\n\nmessage = greet('世界')\n"
	put(t, helperPath, helperSource)
	put(t, mainPath, mainSource)
	a.open(helperPath)
	helper := a.current()
	a.open(mainPath)
	caller := a.current()
	worker, wait := pythonIntegrationWorker(t, a)
	caller.state.OnDefinition = func(off int) { a.requestIntelligence(worker, caller, definitionMethod, off, off) }
	view := ui.NewTester(func(c *ui.Context) { a.textContent(c, caller) }, 800, 500)
	for _, prefix := range []string{"", "# 中文未保存的注释\n\n"} {
		a.open(mainPath)
		helper.state.Buffer.Set(prefix + helperSource)
		off := strings.LastIndex(mainSource, "greet")
		caller.state.Select(off, off)
		view.Frame()
		view.Key(0, ui.KeyF12)
		if worker.navigation == nil {
			t.Fatal("Python F12 did not request definition", a.notice)
		}
		wait()
		got := a.current()
		if got.path != helperPath || got.state.SelectedText() != "greet" {
			t.Fatalf("definition path=%s selection=%q notice=%s", got.path, got.state.SelectedText(), a.notice)
		}
		want := len(prefix) + strings.Index(helperSource, "greet")
		if got.state.Selection().Start() != want {
			t.Fatalf("definition did not use unsaved snapshot: offset=%d want=%d", got.state.Selection().Start(), want)
		}
	}
	disk, err := os.ReadFile(helperPath)
	if err != nil || string(disk) != helperSource {
		t.Fatal("navigation unexpectedly saved modified helper", err)
	}
}
func TestPythonReferencesMenuAndResultNavigation(t *testing.T) {
	if os.Getenv("OMNICODE_LSP_TEST") != "1" {
		t.Skip("requires bundled pyright; set OMNICODE_LSP_TEST=1")
	}
	a := newApp(t.TempDir())
	helperPath := filepath.Join(a.root, "helpers.py")
	mainPath := filepath.Join(a.root, "main.py")
	otherPath := filepath.Join(a.root, "other.py")
	put(t, helperPath, "def calculate(value: int) -> int:\n    return value + 1\n")
	source := "from helpers import calculate\nresult = calculate(1)\n"
	otherSource := "from helpers import calculate\nsecond = calculate(2)\n"
	put(t, mainPath, source)
	put(t, otherPath, otherSource)
	a.open(otherPath)
	a.open(mainPath)
	doc := a.current()
	worker, wait := pythonIntegrationWorker(t, a)
	view := ui.NewTester(func(c *ui.Context) { a.textContent(c, doc) }, 800, 500)
	// Focus the actual editor, then invoke its context menu at the selected symbol.
	view.ClickAt(120, 35)
	off := strings.LastIndex(source, "calculate")
	doc.state.Select(off, off)
	view.Frame()
	view.Key(ui.Shift, ui.Key("F10"))
	if err := view.ChooseMenuItem("Find References"); err != nil {
		t.Fatal(err, view.Menu())
	}
	if worker.navigation == nil {
		t.Fatal("Python references menu did not request language server", a.notice)
	}
	wait()
	refs := a.intelligence.references
	if refs == nil || refs.name != "calculate" {
		t.Fatalf("missing Python references: %+v (%s)", refs, a.notice)
	}
	var target *referenceLocation
	for i := range refs.locations {
		loc := &refs.locations[i]
		if lspPath(loc.URI) == otherPath && loc.Range.Start.Line == 1 {
			target = loc
			break
		}
	}
	if target == nil {
		t.Fatalf("missing cross-file call reference: %+v", refs.locations)
	}
	results := ui.NewTester(func(c *ui.Context) { a.referencePanel(c, refs) }, 800, 300)
	label := fmt.Sprintf("other.py:%d:%d", target.Range.Start.Line+1, target.Range.Start.Character+1)
	if err := results.Click(label); err != nil {
		t.Fatal(err)
	}
	if a.current().path != otherPath || a.current().state.SelectedText() != "calculate" {
		t.Fatalf("reference jump path=%s selection=%q", a.current().path, a.current().state.SelectedText())
	}
}

func TestPythonLanguageMapping(t *testing.T) {
	for _, path := range []string{"main.py", "types.pyi", "nested/module.py", "模块.pyi"} {
		kind, language := lspLanguage(path)
		if kind != "python" || language != "python" {
			t.Fatalf("%s mapped to %q/%q", path, kind, language)
		}
	}
}
