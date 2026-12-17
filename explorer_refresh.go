package main

import (
	"time"

	"omnicode/internal/ui"
)

type explorerUpdate struct {
	generation  uint64
	directories map[string][]*entry
}

type explorerRefresh struct {
	next       time.Time
	generation uint64
	pending    <-chan explorerUpdate
}

func mergeExplorerEntries(old, fresh []*entry) ([]*entry, bool) {
	changed := len(old) != len(fresh)
	existing := make(map[string]*entry, len(old))
	for _, e := range old {
		existing[e.path] = e
	}
	for i, e := range fresh {
		if i >= len(old) || old[i].path != e.path || old[i].dir != e.dir {
			changed = true
		}
		if prev := existing[e.path]; prev != nil && prev.dir == e.dir {
			fresh[i] = prev
		}
	}
	return fresh, changed
}

// The native host rasterizes and presents the entire window on every frame.
// Keep polling on the UI thread, but only request a frame for changed data.
func (a *app) refreshWorkspace(c *ui.Context) {
	if a.win == nil {
		a.tickExplorer()
		a.tickDocuments(c.Now())
		return
	}
	if a.refreshStarted {
		return
	}
	a.refreshStarted = true
	a.win.Poll(documentRefreshInterval, func() bool {
		treeChanged := a.tickExplorer()
		filesChanged := a.tickDocuments(time.Now())
		// Catch results published before the native event loop started.
		return treeChanged || filesChanged || len(a.intelligence.events) > 0
	})
}

func (a *app) tickExplorer() (dirty bool) {
	if len(a.folders) == 0 {
		return
	}
	p := &a.explorerRefresh

	if p.pending != nil {
		select {
		case result := <-p.pending:
			p.pending = nil
			if result.generation != p.generation {
				p.next = time.Time{}
				return
			}

			var apply func(string, []*entry) []*entry
			apply = func(path string, old []*entry) []*entry {
				if fresh, ok := result.directories[path]; ok {
					var diff bool
					old, diff = mergeExplorerEntries(old, fresh)
					dirty = dirty || diff
				}
				for _, e := range old {
					if e.loaded {
						e.children = apply(e.path, e.children)
					}
				}
				return old
			}
			for _, f := range a.folders {
				f.entries = apply(f.path, f.entries)
			}
			if dirty {
				a.index = nil
				a.fileFilter.resetSearch()
			}
		default:
			return
		}
	}
	if time.Now().Before(p.next) {
		return
	}
	var paths []string
	var collect func([]*entry)
	collect = func(entries []*entry) {
		for _, e := range entries {
			if e.loaded {
				paths = append(paths, e.path)
				collect(e.children)
			}
		}
	}
	for _, f := range a.folders {
		paths = append(paths, f.path)
		collect(f.entries)
	}
	result := make(chan explorerUpdate, 1)
	p.pending = result
	p.next = time.Now().Add(500 * time.Millisecond)
	generation := p.generation
	go func() {
		update := explorerUpdate{generation: generation, directories: map[string][]*entry{}}
		for _, path := range paths {
			if list, err := children(path); err == nil {
				update.directories[path] = list
			}
		}
		result <- update
	}()
	return
}
