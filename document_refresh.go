package main

import (
	"os"
	"strings"
	"time"

	"omnicode/internal/ui"
)

const documentRefreshInterval = 500 * time.Millisecond

type documentRead struct {
	doc      *document
	path     string
	hash     [32]byte
	version  uint64
	data     string
	nextHash [32]byte
}

type documentRefresh struct {
	files   fileIO
	next    time.Time
	pending <-chan []documentRead
}

// Only immutable snapshots cross the worker boundary; editor state stays on
// the UI thread. Hash the contents so atomic replacements and same-size writes
// with preserved timestamps are detected too.
func (fs fileIO) readDocumentUpdates(reads []documentRead) []documentRead {
	var updates []documentRead
	for _, r := range reads {
		before, err := os.Stat(r.path)
		if err != nil || !before.Mode().IsRegular() || before.Size() > maxFileSize {
			continue
		}
		// Stream unchanged files through a bounded scratch buffer. Only materialize
		// a new document after detecting a change, and verify both reads agree.
		sum, err := fs.digest(r.path)
		if err != nil || sum == r.hash {
			continue
		}
		data, err := fs.readText(r.path)
		if err != nil {
			continue
		}
		after, err := os.Stat(r.path)
		if err != nil || !os.SameFile(before, after) || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
			continue // Retry a file that was being written on the next poll.
		}
		if fs.hashText(data) == sum {
			r.nextHash = sum
			r.data = data
			updates = append(updates, r)
		}
	}
	return updates
}

func (a *app) applyDocumentUpdates(updates []documentRead) {
	for _, r := range updates {
		for _, d := range a.docs {
			if d != r.doc || d.path != r.path || d.diskHash != r.hash {
				continue // Closed, replaced, renamed, or saved while reading.
			}
			if d.state.Buffer.Modified() {
				d.saveError = "文件已被其他程序修改，已保留未保存的编辑 · " + d.name
				continue
			}
			if d.state.Buffer.Version() != r.version {
				continue
			}
			selections, scroll := d.state.Selections(), d.state.ScrollY()
			ending := "\n"
			if strings.Contains(r.data, "\r\n") {
				ending = "\r\n"
			}
			d.state.Buffer.Set(r.data)
			d.state.Buffer.SetLineEnding(ending)
			d.state.Buffer.MarkSaved()
			d.state.SetSelections(selections...)
			d.state.SetScrollY(scroll)
			d.diskHash = r.nextHash
			d.autoDue = time.Time{}
			d.autoFailed = false
			d.saveError = ""
		}
	}
}

func (a *app) tickDocuments(c *ui.Context) {
	p := &a.documentRefresh
	if p.pending != nil {
		c.After(documentRefreshInterval)
		select {
		case updates := <-p.pending:
			p.pending = nil
			if !a.git.mutating {
				a.applyDocumentUpdates(updates)
			}
		default:
			return
		}
	}
	if a.git.mutating || c.Now().Before(p.next) {
		if len(a.docs) > 0 {
			c.After(documentRefreshInterval)
		}
		return
	}
	var reads []documentRead
	for _, d := range a.docs {
		if d.editable() && d.path != "" {
			reads = append(reads, documentRead{doc: d, path: d.path, hash: d.diskHash, version: d.state.Buffer.Version()})
		}
	}
	if len(reads) == 0 {
		return
	}
	c.After(documentRefreshInterval)
	result := make(chan []documentRead, 1)
	p.pending = result
	p.next = c.Now().Add(documentRefreshInterval)
	files := p.files
	go func() { result <- files.readDocumentUpdates(reads) }()
}
