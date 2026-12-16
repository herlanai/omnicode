package main

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// GC noise can make the retained delta slightly negative. Compare repeated runs.
func BenchmarkClosedDocumentHeap(b *testing.B) {
	var opened, retained int64
	for range b.N {
		a := newApp("")
		var m runtime.MemStats
		measure := func() int64 { runtime.GC(); runtime.ReadMemStats(&m); return int64(m.HeapAlloc) }
		base := measure()
		for i := 0; i < 4; i++ {
			d := newDocument(fmt.Sprintf("%d.txt", i), strings.Repeat("line 01\n", 1<<18))
			a.docs = append(a.docs, d)
		}
		open := measure()
		for len(a.docs) > 0 {
			a.removeDocument(len(a.docs) - 1)
		}
		closed := measure()
		runtime.KeepAlive(a)
		opened += open - base
		retained += closed - base
	}
	b.ReportMetric(float64(opened)/float64(b.N), "open-B")
	b.ReportMetric(float64(retained)/float64(b.N), "retained-B")
}

func TestInjectedFileBuffers(t *testing.T) {
	a, b := newApp(""), newApp("")
	fs := a.store.files
	if fs.idle == nil || fs.idle != a.documentRefresh.files.idle || fs.idle == b.store.files.idle || len(fs.idle) != 0 {
		t.Fatal("file scratch must be lazy, shared within one app, and isolated between apps")
	}
	for i := range 8 {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			source := strings.Repeat(fmt.Sprintf("test%d中文\n", i), 10000)
			got, err := fs.readString(strings.NewReader(source), int64(len(source)))
			if err != nil || got != source || fs.hashText(got) != sha256.Sum256([]byte(source)) {
				t.Fatal("concurrent reads shared active memory")
			}
		})
	}
}
func TestClosedTabsReleaseBackingReferences(t *testing.T) {
	a := newApp("")
	a.newFile()
	a.newFile()
	docs := a.docs
	a.removeDocument(0)
	if docs[1] != nil {
		t.Fatal("removed document retained")
	}
	a.newAITab()
	tabs := a.ai.tabs
	a.ai.shownTab = tabs[1]
	a.removeAITab(tabs[1])
	if tabs[1] != nil || a.ai.shownTab != nil {
		t.Fatal("removed AI tab retained")
	}
	q := aiTaskQueue{Items: []aiQueuedRequest{{ID: "task", Task: "long prompt"}}}
	items := q.Items
	q.remove("task")
	if items[0].Task != "" {
		t.Fatal("removed prompt retained")
	}
}

func TestUnchangedTabsKeepEditorState(t *testing.T) {
	a := newApp(t.TempDir())
	path := filepath.Join(a.root, "demo.go")
	put(t, path, "package test\n")
	a.open(path)
	d := a.current()
	a.reloadGitDocuments()
	a.reloadAITextFor(a.root)
	if a.current() != d {
		t.Fatal("unchanged document rebuilt")
	}
}
