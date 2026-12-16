package main

import (
	"context"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"omnicode/internal/desktop"
	"omnicode/internal/editor"
	"omnicode/internal/ui"
)

func (a *app) bindAnnotationMenu(d *document) {
	b := d.blame
	d.state.AnnotationMenu = func(c *ui.Context, m *ui.Menu, index int) {
		if b != d.blame || index < 0 || index >= len(b.data.lines) {
			return
		}
		line := b.data.lines[index]
		if line == nil {
			return
		}
		committed := line.hash != ""
		req := blameRequest{root: b.data.root, line: *line, number: index + line.offset, options: b.options}
		if m.Item("Show Diff").Chosen() {
			if !committed {
				req.working = d.state.Buffer.String()
			}
			a.showBlameWindow(req, "Show Diff")
		}
		m.Submenu("View", func(v *ui.Menu) {
			opts := &b.options
			if v.Item("Author").Checked(!opts.hideAuthor).Disabled(opts.hideDate && !opts.revision).Chosen() {
				opts.hideAuthor = !opts.hideAuthor
				d.renderBlame()
			}
			if v.Item("Date").Checked(!opts.hideDate).Disabled(opts.hideAuthor && !opts.revision).Chosen() {
				opts.hideDate = !opts.hideDate
				d.renderBlame()
			}
			if v.Item("Revision Number").Checked(opts.revision).Disabled(opts.hideDate && opts.hideAuthor).Chosen() {
				opts.revision = !opts.revision
				d.renderBlame()
			}
		})
		if m.Item("Copy Revision Number").Disabled(!committed).Chosen() {
			c.WriteClipboard(line.hash)
		}
		m.Separator()
		if m.Item("Annotate Revision").Disabled(!committed).Chosen() {
			a.showBlameWindow(req, "Annotate Revision")
		}
		if m.Item("Annotate Previous Revision").Disabled(line.previous == "").Chosen() {
			req.line.hash, req.line.path = line.previous, line.previousPath
			a.showBlameWindow(req, "Annotate Revision")
		}
		if m.Item("Show in File History").Chosen() {
			req.historyPath, _ = filepath.Rel(req.root, d.path)
			req.ref = b.ref.hash
			a.showBlameWindow(req, "Show in File History")
		}
		m.Submenu("Options", func(v *ui.Menu) {
			if v.Item("Ignore Whitespace").Checked(b.options.ignoreSpace).Chosen() {
				opts := b.options
				opts.ignoreSpace = !opts.ignoreSpace
				d.startBlame(b.ref, opts, time.Time{})
			}
			if v.Item("Refresh").Chosen() {
				d.startBlame(b.ref, b.options, time.Time{})
			}
		})
		m.Separator()
		m.Item("View in Browser").Disabled(!committed || b.data.web == "").Submenu(func(v *ui.Menu) {
			for _, target := range []string{"File at Line", "Commit"} {
				if v.Item(target).Chosen() {
					a.report(c.OpenURL(req.webURL(b.data.web, target == "Commit")))
				}
			}
		})
	}
}

type blameRequest struct {
	root, working, historyPath, ref string
	line                            blameRange
	number                          int
	options                         blameOptions
}

func (r blameRequest) webURL(base string, commit bool) string {
	u, _ := url.Parse(base)
	prefix, blob, revision := "/", "blob/", "commit/"
	host := strings.ToLower(u.Hostname())
	if strings.Contains(host, "gitlab") {
		prefix = "/-/"
	}
	if strings.Contains(host, "bitbucket") {
		blob, revision = "src/", "commits/"
	}
	if commit {
		u.Path += prefix + revision + r.line.hash
	} else {
		u.Path += prefix + blob + r.line.hash + "/" + r.line.path
		u.Fragment = fmt.Sprintf("L%d", r.number)
		if strings.Contains(host, "bitbucket") {
			u.Fragment = fmt.Sprintf("lines-%d", r.number)
		}
	}
	return u.String()
}

type blamePreview struct {
	old, text string
	err       error
}

func (r blameRequest) load(ctx context.Context, action string) blamePreview {
	var p blamePreview
	if action == "Show in File History" {
		ref := r.ref
		if ref == "" {
			ref = "HEAD"
		}
		p.text, p.err = repositoryGit(ctx, r.root, "log", "--follow", "--format=%H  %as  %an  %s", ref, "--", r.historyPath)
		return p
	}
	if r.line.hash == "" {
		p.text = r.working
	} else {
		p.text, p.err = repositoryGit(ctx, r.root, "show", r.line.hash+":"+r.line.path)
	}
	if p.err == nil && action == "Show Diff" && r.line.previous != "" {
		p.old, p.err = repositoryGit(ctx, r.root, "show", r.line.previous+":"+r.line.previousPath)
	}
	return p
}

func (a *app) showBlameWindow(r blameRequest, action string) {
	ctx, cancel := context.WithCancel(context.Background())
	results := make(chan blamePreview, 1)
	go func() { results <- r.load(ctx, action) }()
	title := action + " · " + filepath.Base(r.line.path)
	if r.line.hash != "" {
		title += " · " + r.line.hash[:min(8, len(r.line.hash))]
	}
	var doc *document
	var diff *editor.DiffState
	var failure error
	w := desktop.NewWindow(desktop.WindowOptions{Title: title, TitleBarStyle: desktop.TitleBarHiddenInset, TrafficLightPosition: &desktop.Point{X: 12, Y: 11}, TitleBarHeight: 40, Width: 1100, Height: 760, MinWidth: 650, MinHeight: 420, Content: func(c *ui.Context) {
		c.SetTheme(a.theme)
		ui.Column(c).Fill().Background(a.theme.Background).Children(func() {
			childTitlebar(c, title, nil)
			if results != nil {
				select {
				case p := <-results:
					results = nil
					failure = p.err
					if failure != nil {
						break
					}
					if action == "Show Diff" {
						diff = &editor.DiffState{Old: editor.NewBuffer(p.old), New: editor.NewBuffer(p.text)}
						break
					}
					name := filepath.Base(r.line.path)
					if action == "Show in File History" {
						name = "history.txt"
					}
					doc = newDocument(name, p.text)
					st := doc.state
					st.ReadOnly = true
					st.Font = ui.Font{Family: a.prefs.EditorFont, Size: float32(a.prefs.EditorSize)}
					if action == "Show in File History" {
						if at := strings.Index(p.text, r.line.hash); at >= 0 && r.line.hash != "" {
							st.Select(at, at+len(r.line.hash))
							st.ScrollTo(max(0, st.Buffer.Pos(at).Line-4))
						}
					} else {
						doc.path = filepath.Join(r.root, r.line.path)
						doc.startBlame(blameRef{r.root, r.line.hash}, r.options, time.Time{})
						snap := st.Buffer.Snapshot()
						line := max(0, min(r.number-1, snap.LineCount()-1))
						at := snap.LineStart(line)
						st.Select(at, at)
						st.ScrollTo(max(0, line-4))
					}
				default:
					muted(c, "正在读取 Git 记录…").Padding(16)
					c.After(35 * time.Millisecond)
					return
				}
			}
			if failure != nil {
				ui.Text(c, failure.Error()).Wrap().Padding(16)
				return
			}
			if diff != nil {
				editor.DiffView(c, diff).Fill()
				return
			}
			if doc.path != "" {
				a.bindBlame(c, doc)
				doc.state.ToggleAnnotations = func() {
					if doc.blame != nil {
						doc.stopBlame()
					} else {
						doc.startBlame(blameRef{r.root, r.line.hash}, r.options, time.Time{})
					}
				}
			}
			doc.state.Theme = a.codeTheme
			editor.View(c.Key("blame-preview"), doc.state).Fill().AutoFocus()
		})
	}})
	w.OnClosed(func() {
		cancel()
		if doc != nil {
			doc.stopBlame()
		}
	})
}
