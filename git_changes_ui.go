package main

import (
	"fmt"
	"omnicode/internal/forma"
	"omnicode/internal/ui"
	"path/filepath"
	"strings"
)

type gitChangeGroup struct {
	collapsed bool
	marked    map[string]bool
}

func (p *gitPanel) group(staged bool) *gitChangeGroup {
	if staged {
		return &p.groups[1]
	}
	return &p.groups[0]
}
func (p *gitPanel) matchingChanges(staged bool) []repositoryFile {
	query := strings.ToLower(strings.TrimSpace(p.advanced.fileQuery))
	var files []repositoryFile
	for _, f := range p.state.Files {
		if staged && (f.Index == " " || f.Index == "?") || !staged && f.Worktree == " " {
			continue
		}
		if query == "" || strings.Contains(strings.ToLower(f.Path), query) {
			files = append(files, f)
		}
	}
	return files
}
func (p *gitPanel) pruneGitMarks() {
	for _, staged := range []bool{false, true} {
		g := p.group(staged)
		if len(g.marked) == 0 {
			continue
		}
		kept := map[string]bool{}
		for _, f := range p.matchingChanges(staged) {
			if g.marked[f.Path] {
				kept[f.Path] = true
			}
		}
		g.marked = kept
	}
}
func (a *app) resumeGitPreview(path string, staged bool) {
	if path == "" || a.git.tab == "历史" || a.git.tab == "搜索" {
		return
	}
	for _, side := range []bool{staged, !staged} {
		if !side && a.git.tab == "暂存" {
			continue
		}
		for _, f := range a.git.matchingChanges(side) {
			if f.Path == path {
				a.git.group(side).collapsed = false
				a.gitSelect(f, side)
				return
			}
		}
	}
}
func (a *app) stageGitFiles(files []repositoryFile, staged bool) {
	if len(files) == 0 {
		return
	}
	paths := make(map[string]bool, len(files))
	for _, f := range files {
		paths[f.Path] = true
	}
	op := "stage"
	if staged {
		op = "unstage"
	}
	a.gitServiceTask(true, op, func(g *gitService, root string) gitPanelEvent {
		actual, err := repositoryRoot(g.ctx, root)
		if err == nil {
			err = repositoryStagePaths(g.ctx, actual, paths, !staged)
		}
		return gitPanelEvent{err: err}
	})
}
func gitPatchCounts(raw string) (int, int) {
	add, del := 0, 0
	inHunk := false
	for line := range strings.SplitSeq(raw, "\n") {
		switch {
		case strings.HasPrefix(line, "diff --git "):
			inHunk = false
		case strings.HasPrefix(line, "@@ "):
			inHunk = true
		case inHunk && strings.HasPrefix(line, "+"):
			add++
		case inHunk && strings.HasPrefix(line, "-"):
			del++
		}
	}
	return add, del
}
func (a *app) gitPreviewTools(c *ui.Context) {
	p := &a.git
	if p.added+p.removed > 0 {
		ui.Text(c, fmt.Sprintf("+%d", p.added)).FontSize(11).TextColor(gitStatusColor(c, "A")).Padding(0, 4)
		ui.Text(c, fmt.Sprintf("−%d", p.removed)).FontSize(11).TextColor(c.Theme().Danger).Padding(0, 4)
	}
	files := p.matchingChanges(p.staged)
	for i, f := range files {
		if f.Path != p.filePath {
			continue
		}
		if len(files) > 1 {
			for _, nav := range []struct {
				delta         int
				symbol, title string
			}{{-1, "arrow-up", "上一个文件"}, {1, "arrow-down", "下一个文件"}} {
				next := i + nav.delta
				iconButton(c, "diff-"+nav.symbol, nav.symbol, nav.title, func() { a.gitSelect(files[next], p.staged) }).Size(24, 24).Padding(5).Disabled(p.busy || next < 0 || next >= len(files))
			}
		}
		symbol, label := "plus", "暂存当前文件"
		if p.staged {
			symbol, label = "minus", "取消暂存当前文件"
		}
		iconButton(c, "diff-stage", symbol, label, func() { a.stageGitFiles([]repositoryFile{f}, p.staged) }).Size(24, 24).Padding(5).Disabled(p.busy)
		break
	}
}
func gitStatusColor(c *ui.Context, status string) ui.Color {
	switch status {
	case "A", "?":
		if c.Theme().Dark {
			return ui.Hex("#65c58b")
		}
		return ui.Hex("#207849")
	case "D", "!":
		return c.Theme().Danger
	case "M", "R", "C":
		if c.Theme().Dark {
			return ui.Hex("#86b9ff")
		}
		return ui.Hex("#306eb5")
	}
	return c.Theme().TextMuted
}
func (a *app) gitFileGroup(c *ui.Context, staged bool) {
	p := &a.git
	g := p.group(staged)
	files := p.matchingChanges(staged)
	title, operation, symbol, verb := "更改", "stage", "plus", "暂存"
	if staged {
		title, operation, symbol, verb = "已暂存", "unstage", "minus", "取消暂存"
	}
	var marked []repositoryFile
	for _, f := range files {
		if g.marked[f.Path] {
			marked = append(marked, f)
		}
	}
	label := "全部" + verb
	targets := files
	if len(marked) > 0 {
		targets = marked
		label = fmt.Sprintf("%s选中的 %d 项", verb, len(marked))
	} else if strings.TrimSpace(p.advanced.fileQuery) != "" {
		label = verb + "筛选结果"
	}
	ui.Column(c.Key(title)).FillWidth().Gap(3).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(3).Children(func() {
			arrow := "chevron-down"
			if g.collapsed {
				arrow = "chevron-right"
			}
			ui.ButtonBase(c.Key("toggle")).Grow(1).MinWidth(0).Height(26).Padding(3).Label("展开或折叠" + title).OnClick(func() { g.collapsed = !g.collapsed }).Children(func() {
				ui.Row(c).Fill().AlignItems(ui.Center).Gap(5).Children(func() {
					icon(c, arrow, 12)
					muted(c, fmt.Sprintf("%s  %d", title, len(files))).FontSize(11)
				})
			})
			if len(marked) > 0 {
				action(c, "clear", fmt.Sprintf("已选 %d ×", len(marked)), func() { g.marked = nil }).FontSize(11).Padding(0, 4).Tooltip("清除选择")
			}
			iconButton(c, "all-"+operation, symbol, label, func() { a.stageGitFiles(targets, staged) }).Size(24, 24).Padding(5).Disabled(p.busy || len(targets) == 0)
		})
		if g.collapsed {
			return
		}
		if len(files) == 0 {
			text := "没有未暂存的修改"
			if staged {
				text = "选择文件旁的 + 暂存"
			}
			if strings.TrimSpace(p.advanced.fileQuery) != "" {
				text = "没有匹配的文件"
			}
			muted(c, text).FontSize(11).Wrap().Padding(8, 6)
		}
		for _, f := range files {
			status := f.Worktree
			if staged {
				status = f.Index
			}
			if f.Conflict {
				status = "!"
			}
			bg := ui.Transparent
			selected := p.filePath == f.Path && p.staged == staged
			if selected {
				bg = a.theme.Selection
			} else if g.marked[f.Path] {
				bg = a.theme.Sidebar
			}
			row := ui.Row(c.Key(f.Path)).FillWidth().Radius(6).Background(bg).Padding(0, 3).Gap(3).AlignItems(ui.Center).Children(func() {
				forma.CheckboxAction(c.Key("mark"), g.marked[f.Path], "", func(v bool) {
					if g.marked == nil {
						g.marked = map[string]bool{}
					}
					if v {
						g.marked[f.Path] = true
					} else {
						delete(g.marked, f.Path)
					}
				}).Size(18, 24).Label("选择" + title + "文件 " + f.Path).Tooltip("选择文件进行批量操作").Disabled(p.busy)
				single := func() { a.stageGitFiles([]repositoryFile{f}, staged) }
				ui.ButtonBase(c.Key("select")).Label("查看"+title+" "+f.Path).Grow(1).MinWidth(0).Height(30).Padding(3).Border(0, ui.Transparent).Disabled(p.busy).Tooltip(f.Path).OnClick(func() { a.gitSelect(f, staged) }).ContextMenu(func(m *ui.Menu) {
					if m.Item(verb + "此文件").Chosen() {
						single()
					}
					if len(marked) > 0 && g.marked[f.Path] && m.Item(label).Chosen() {
						a.stageGitFiles(marked, staged)
					}
					m.Separator()
					if m.Item("打开文件").Chosen() {
						a.requestOpen(filepath.Join(a.root, f.Path))
					}
					a.gitFileExtras(m, f)
					if !staged && !f.Conflict && f.Index != "?" && m.Item("丢弃未暂存修改…").Chosen() {
						a.gitAsk("discard", "丢弃修改", f.Path, "", "仅恢复此文件至暂存区版本，此操作不可撤销。")
					}
				}).Children(func() {
					ui.Row(c).Fill().AlignItems(ui.Center).Gap(5).Children(func() {
						ui.Text(c, status).FontSize(11).Bold().Width(14).TextColor(gitStatusColor(c, status))
						ui.Text(c, filepath.Base(f.Path)).MinWidth(0).MaxLines(1).FontSize(12)
						if dir := filepath.Dir(f.Path); dir != "." {
							muted(c, dir).MinWidth(0).Grow(1).MaxLines(1).FontSize(10)
						}
					})
				})
				iconButton(c, "change-"+operation, symbol, verb, single).Size(22, 24).Padding(4).Disabled(p.busy)
			})
			if selected && p.revealFile {
				row.ScrollIntoView()
				p.revealFile = false
			}
		}
	})
}
