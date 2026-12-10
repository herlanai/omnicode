package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"omnicode/internal/ui"
)

func (a *app) addAIContextFile(p *aiSession, d *document) {
	if p == nil || (p.root != "" && p.root != a.root) {
		return
	}
	item, err := captureAIContext(a.root, d, false)
	if err == nil {
		err = p.context.Add(item)
	}
	if err != nil {
		p.err = err.Error()
		return
	}
	p.err, p.dirty, p.focusPrompt = "", true, false
	// Request focus once after the attachment action. Repeating this request
	// during the next pointer press cancels that press and swallows a quick
	// second attachment/menu click.
	p.promptRef.Focus()
	a.saveAISession(p, true)
}

func (a *app) aiContextTools(c *ui.Context, p *aiSession) {
	iconButton(c, "ai-attach", "plus", "添加上下文文件", nil).Size(28, 28).Padding(5).Menu(func(m *ui.Menu) {
		count := 0
		for _, d := range a.docs {
			if d == nil || !d.editable() || d.path == "" || !inside(a.root, d.path) {
				continue
			}
			label, _ := filepath.Rel(a.root, d.path)
			if d.state.Buffer.Modified() {
				label += " · 未保存"
			}
			if m.Item(label).Chosen() {
				a.addAIContextFile(p, d)
			}
			count++
		}
		if count == 0 {
			m.Item("请先打开需要附加的项目文件").Disabled(true)
		}
	})
	if len(p.context.Attachments) > 0 || p.selection != nil {
		iconButton(c, "ai-context-preview", "file", "查看发送上下文", func() { p.contextOpen = !p.contextOpen }).Size(28, 28).Padding(5)
	}
}

func (a *app) aiContextPreview(c *ui.Context, p *aiSession) {
	if len(p.context.Attachments) == 0 && p.selection == nil {
		p.contextOpen = false
	}
	if !p.contextOpen {
		return
	}
	var b strings.Builder
	write := func(label, text string) {
		fmt.Fprintf(&b, "%s\n", label)
		if len(text) > 6000 {
			n := 6000
			for n > 0 && !utf8.ValidString(text[:n]) {
				n--
			}
			b.WriteString(text[:n])
			b.WriteString("\n…（仅预览截短，发送保留完整附件）")
		} else {
			b.WriteString(text)
		}
		b.WriteString("\n\n")
	}
	if p.selection != nil {
		write(p.selection.label(), p.selection.Code)
	}
	for _, item := range p.context.Attachments {
		write(item.Label()+" · "+item.Description(), item.Code)
	}
	ui.Scroll(c.Key("ai-context-preview-content")).FillWidth().Height(150).Children(func() {
		ui.Text(c, b.String()).Wrap().FontSize(12)
	})
}
