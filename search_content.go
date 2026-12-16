package main

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"omnicode/internal/ui"
)

type contentHit struct {
	Path, Snippet, Match string
	Line, Start, End     int
}
type contentResult struct {
	Hits    []contentHit
	Limited bool
}
type contentSearch struct {
	query, root   string
	hits          []contentHit
	busy, limited bool
	cancel        context.CancelFunc
	results       chan contentResult
}

func (fs fileIO) searchContents(ctx context.Context, root, query string, open map[string]string) contentResult {
	result := contentResult{}
	if query == "" {
		return result
	}
	pattern := regexp.MustCompile("(?i)" + regexp.QuoteMeta(query))
	var total int
	for _, path := range fileIndex(root) {
		select {
		case <-ctx.Done():
			result.Limited = true
			return result
		default:
		}
		text, ok := open[filepath.Join(root, path)]
		if !ok {
			data, err := fs.readText(filepath.Join(root, path))
			if err != nil {
				continue
			}
			text = data
		}
		total += len(text)
		if total > 128<<20 {
			result.Limited = true
			return result
		}
		offset := 0
		line := 0
		for part := range strings.SplitSeq(text, "\n") {
			line++
			select {
			case <-ctx.Done():
				result.Limited = true
				return result
			default:
			}
			for _, match := range pattern.FindAllStringIndex(part, 101-len(result.Hits)) {
				if len(result.Hits) == 100 {
					result.Limited = true
					return result
				}
				snippet := searchSnippet(part, match[0])
				result.Hits = append(result.Hits, contentHit{Path: path, Snippet: strings.TrimSpace(snippet), Match: strings.Clone(part[match[0]:match[1]]), Line: line, Start: offset + match[0], End: offset + match[1]})
			}
			offset += len(part) + 1
		}
	}
	return result
}

// Decode only the displayed context. A hit can be on a multi-MiB line.
func searchSnippet(line string, at int) string {
	start, end := at, at
	for i := 0; i < 45 && start > 0; i++ {
		_, n := utf8.DecodeLastRuneInString(line[:start])
		start -= n
	}
	for i := 0; i < 130 && end < len(line); i++ {
		_, n := utf8.DecodeRuneInString(line[end:])
		end += n
	}
	var b strings.Builder
	if start > 0 {
		b.WriteString("…")
	}
	b.WriteString(line[start:end])
	if end < len(line) {
		b.WriteString("…")
	}
	return b.String()
}

func (a *app) updateContentSearch(c *ui.Context) {
	s := &a.contentSearch
	if s.query != a.query || s.root != a.root {
		if s.cancel != nil {
			s.cancel()
		}
		*s = contentSearch{query: a.query, root: a.root}
		if a.query != "" && a.root != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			s.cancel = cancel
			s.busy = true
			s.results = make(chan contentResult, 1)
			query, root, results := s.query, s.root, s.results
			open := map[string]string{}
			for _, d := range a.docs {
				if d.editable() && d.path != "" {
					open[d.path] = d.state.Buffer.String()
				}
			}
			files := a.store.files
			go func() {
				defer cancel()
				timer := time.NewTimer(180 * time.Millisecond)
				defer timer.Stop()
				select {
				case <-timer.C:
				case <-ctx.Done():
					return
				}
				results <- files.searchContents(ctx, root, query, open)
			}()
		}
	}
	if s.busy {
		select {
		case result := <-s.results:
			s.hits = result.Hits
			s.limited = result.Limited
			s.busy = false
		default:
			c.After(50 * time.Millisecond)
		}
	}
}
func (a *app) openContentHit(hit contentHit) {
	a.openThen(filepath.Join(a.root, hit.Path), func(d *document) {
		if !d.editable() {
			return
		}
		text := d.state.Buffer.String()
		start, end := hit.Start, hit.End
		if start < 0 || end > len(text) || text[start:end] != hit.Match {
			start = strings.Index(text, hit.Match)
			if start < 0 {
				a.notice = "文件内容已更新，请重新搜索"
				return
			}
			end = start + len(hit.Match)
		}
		d.state.Select(start, end)
		d.state.ScrollTo(d.state.Buffer.Snapshot().LineOf(start))
		a.focusEditor = true
	})
}
func contentHitLabel(hit contentHit) string { return fmt.Sprintf("%s:%d", hit.Path, hit.Line) }

// Reserve a full heading and two snippet lines. A content button otherwise
// defaults to 24 DIP, clipping both the icon and the text inside its padding.
func (a *app) searchResultRow(c *ui.Context, hit contentHit) {
	label := contentHitLabel(hit)
	row := ui.ButtonBase(c).Label(label).FillWidth().Height(66).Shrink(0).Padding(6, 12, 6, 10).Gap(8).Radius(6).AlignItems(ui.Center).Justify(ui.Start).Cursor(ui.CursorPointer).OnClick(func() { a.openContentHit(hit) })
	if row.Hovered() {
		row.Background(c.Theme().SurfaceHover)
	}
	row.Children(func() {
		fileIcon(c, hit.Path)
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, fmt.Sprintf("%s:%d", filepath.Base(hit.Path), hit.Line)).FontSize(12).FontWeight(500).MaxLines(1).Tooltip(label)
				if dir := filepath.Dir(hit.Path); dir != "." {
					muted(c, dir).MinWidth(0).Grow(1).MaxLines(1)
				}
			})
			muted(c, hit.Snippet).FillWidth().MaxLines(2).Wrap()
		})
	})
}
