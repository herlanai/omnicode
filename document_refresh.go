package main

import (
	"crypto/sha256"
	"os"
	"time"

	"github.com/HyperparameterSI/golet/backend/ui"
	"github.com/HyperparameterSI/golet/backend/ui/editor"
)

const documentRefreshInterval = 500 * time.Millisecond

type documentRead struct {
	doc     *document
	path    string
	hash    [32]byte
	version uint64
	data    []byte
}

type documentRefresh struct {
	next    time.Time
	pending <-chan []documentRead
}

// Only immutable snapshots cross the worker boundary; editor state stays on
// the UI thread. Hash the contents so atomic replacements and same-size writes
// with preserved timestamps are detected too.
func readDocumentUpdates(reads []documentRead) []documentRead {
	var updates []documentRead
	for _, r := range reads {
		before, err := os.Stat(r.path)
		if err != nil {
			continue
		}
		data, err := readText(r.path)
		if err != nil {
			continue
		}
		after, err := os.Stat(r.path)
		if err != nil || !os.SameFile(before, after) || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
			continue // Retry a file that was being written on the next poll.
		}
		if sha256.Sum256(data) != r.hash {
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
			fresh := editor.NewBuffer(string(r.data))
			d.state.Buffer.Set(fresh.String())
			d.state.Buffer.SetLineEnding(fresh.LineEnding())
			d.state.Buffer.MarkSaved()
			d.state.SetSelections(selections...)
			d.state.SetScrollY(scroll)
			d.diskHash = sha256.Sum256(r.data)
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
	if a.git.mutating || c.Now().Before(p.next) {
		return
	}
	result := make(chan []documentRead, 1)
	p.pending = result
	p.next = c.Now().Add(documentRefreshInterval)
	go func() { result <- readDocumentUpdates(reads) }()
}
