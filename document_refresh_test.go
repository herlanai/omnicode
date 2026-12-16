package main

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"testing"
)

func refreshFixture(t *testing.T) (*app, *document, documentRead) {
	store := newDocumentStore(newFileIO())
	t.Helper()
	path := filepath.Join(t.TempDir(), "note.md")
	if err := os.WriteFile(path, []byte("original\ntext\n"), 0644); err != nil {
		t.Fatal(err)
	}
	d, err := store.loadDocument(path)
	if err != nil {
		t.Fatal(err)
	}
	return &app{docs: []*document{d}}, d, documentRead{doc: d, path: d.path, hash: d.diskHash, version: d.state.Buffer.Version()}
}

func TestDocumentRefreshExternalWrites(t *testing.T) {
	files := newFileIO()
	for _, atomic := range []bool{false, true} {
		name := "in-place"
		if atomic {
			name = "atomic"
		}
		t.Run(name, func(t *testing.T) {
			a, d, r := refreshFixture(t)
			info, err := os.Stat(d.path)
			if err != nil {
				t.Fatal(err)
			}
			d.preview = true
			d.state.Select(2, 5)
			state := d.state
			path := d.path
			if atomic {
				path += ".tmp"
			}
			data := []byte("external\ntext\n") // Same length and timestamp as the original.
			if err := os.WriteFile(path, data, 0644); err != nil {
				t.Fatal(err)
			}
			if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
				t.Fatal(err)
			}
			if atomic {
				if err := os.Rename(path, d.path); err != nil {
					t.Fatal(err)
				}
			}
			a.applyDocumentUpdates(files.readDocumentUpdates([]documentRead{r}))
			if d.state.Buffer.String() != string(data) || d.diskHash != sha256.Sum256(data) || d.state.Buffer.Modified() {
				t.Fatal("external contents not reloaded cleanly")
			}
			if d.state != state || !d.preview || d.state.Selection().Anchor != 2 || d.state.Selection().Head != 5 {
				t.Fatal("view state lost")
			}
			r.hash, r.version = d.diskHash, d.state.Buffer.Version()
			if len(files.readDocumentUpdates([]documentRead{r})) != 0 {
				t.Fatal("unchanged file reloaded")
			}
		})
	}
}

func TestDocumentRefreshProtectsLocalChanges(t *testing.T) {
	files := newFileIO()
	for _, scenario := range []string{"dirty", "saved", "closed", "renamed", "edited-undone"} {
		t.Run(scenario, func(t *testing.T) {
			a, d, r := refreshFixture(t)
			if err := os.WriteFile(d.path, []byte("external"), 0644); err != nil {
				t.Fatal(err)
			}
			updates := files.readDocumentUpdates([]documentRead{r})
			switch scenario {
			case "dirty":
				d.state.Buffer.Set("local")
			case "saved":
				d.diskHash = sha256.Sum256([]byte("new baseline"))
			case "closed":
				a.docs = nil
			case "renamed":
				d.path += ".renamed"
			case "edited-undone":
				d.state.Buffer.Set("local")
				d.state.Buffer.Set("original\ntext\n")
				d.state.Buffer.MarkSaved()
			}
			expected := d.state.Buffer.String()
			a.applyDocumentUpdates(updates)
			if d.state.Buffer.String() != expected {
				t.Fatal("stale result overwrote editor")
			}
			if scenario == "dirty" && d.saveError == "" {
				t.Fatal("missing conflict notice")
			}
		})
	}
}

func TestDocumentRefreshRetriesMissingAndInvalidFiles(t *testing.T) {
	files := newFileIO()
	store := newDocumentStore(newFileIO())
	a, d, r := refreshFixture(t)
	if err := os.Remove(d.path); err != nil {
		t.Fatal(err)
	}
	if len(files.readDocumentUpdates([]documentRead{r})) != 0 {
		t.Fatal("missing file generated update")
	}
	if err := os.WriteFile(d.path, []byte{0xff, 0}, 0644); err != nil {
		t.Fatal(err)
	}
	if len(files.readDocumentUpdates([]documentRead{r})) != 0 {
		t.Fatal("invalid text generated update")
	}
	data := []byte("new\r\n")
	if err := os.WriteFile(d.path, data, 0644); err != nil {
		t.Fatal(err)
	}
	d.state.Select(13, 13)
	a.applyDocumentUpdates(files.readDocumentUpdates([]documentRead{r}))
	if d.state.Buffer.String() != "new\n" || d.state.Buffer.LineEnding() != "\r\n" || d.state.Cursor() > d.state.Buffer.Len() {
		t.Fatal("recreated file or CRLF/selection not handled")
	}
	if err := store.save(d, d.path); err != nil {
		t.Fatal(err)
	}
	actual, err := os.ReadFile(d.path)
	if err != nil || string(actual) != string(data) {
		t.Fatal("save after reload corrupted line endings")
	}
}
