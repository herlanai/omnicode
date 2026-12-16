package main

import (
	"time"

	"omnicode/internal/ui"
)

type fileOpen struct {
	path, root      string
	previous        *document
	after           func(*document)
	restore, active bool
	done            chan struct{}

	// Written by the worker, read only after done is closed.
	existingPath string
	doc          *document
	err          error
}

func (a *app) requestOpen(path string) { a.openThen(path, nil) }

// Navigation callbacks run on the UI thread only once the correct tab is active.
func (a *app) openThen(path string, after func(*document)) {
	if path == "" {
		return
	}
	a.quick = false
	if len(a.opening) == 0 && a.activateDocument(path) {
		if d := a.current(); d != nil && d.path == path && after != nil {
			after(d)
		}
		return
	}
	for _, item := range a.opening {
		if item.path == path && !item.restore {
			item.after = after
			return
		}
	}
	a.enqueueOpen(&fileOpen{path: path, after: after})
}

func (a *app) enqueueOpen(item *fileOpen) {
	a.opening = append(a.opening, item)
	if len(a.opening) == 1 {
		a.beginOpen()
	}
}

// Serialize multi-file picks to preserve tab order and limit peak memory.
// Resolve symlinks on the worker too, since a path may be on a network volume.
func (a *app) beginOpen() {
	item := a.opening[0]
	item.root, item.previous = a.root, a.current()
	item.done = make(chan struct{})
	font := ui.Font{Family: a.prefs.EditorFont, Size: float32(a.prefs.EditorSize)}
	existing := make(map[string]bool, len(a.docs))
	for _, d := range a.docs {
		existing[d.path] = true
	}
	store := a.store
	go func() {
		defer close(item.done)
		path, err := documentPath(item.path)
		if err != nil {
			item.err = err
			return
		}
		if existing[path] {
			item.existingPath = path
			return
		}
		item.doc, item.err = store.loadResolvedDocument(path)
		if item.err == nil && item.doc.editable() {
			item.doc.state.Font = font
			item.doc.state.Prepare()
		}
	}()
}

func (a *app) finishOpen(item *fileOpen) {
	if item.err != nil {
		if !item.restore {
			a.report(item.err)
		}
		return
	}
	d := item.doc
	if item.existingPath != "" {
		for i, tab := range a.docs {
			if tab.path == item.existingPath {
				if item.restore {
					if item.active {
						a.active = i
					}
					return
				}
				d = tab
				break
			}
		}
		if d == nil {
			return
		} // Closed or renamed while resolving the path.
	}
	if item.restore {
		a.docs = append(a.docs, d)
		if a.active < 0 || item.active {
			a.active = len(a.docs) - 1
			a.focusEditor = true
		}
		return
	}
	a.showDocument(d)
	if current := a.current(); current != nil && current.path == d.path && item.after != nil {
		item.after(current)
	}
}

func (a *app) tickOpen(c *ui.Context) {
	if len(a.opening) == 0 {
		return
	}
	item := a.opening[0]
	if item.root != a.root || item.previous != a.current() {
		a.opening = nil
		return
	}
	select {
	case <-item.done:
		a.opening[0] = nil
		a.opening = a.opening[1:]
		a.finishOpen(item)
		if len(a.opening) == 0 {
			return
		}
		a.beginOpen()
	default:
	}
	c.After(16 * time.Millisecond)
}
