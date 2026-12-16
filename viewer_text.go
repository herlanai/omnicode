package main

import (
	"omnicode/internal/editor"
	"omnicode/internal/ui"
)

func (a *app) textContent(c *ui.Context, d *document) {
	d.state.ReadOnly = a.git.mutating
	d.state.Theme = a.codeTheme
	d.state.SoftWrap = a.wrap
	d.state.Font = ui.Font{Family: a.prefs.EditorFont, Size: float32(a.prefs.EditorSize)}
	d.vim.configure(d.state, a.prefs.VimMode, &a.vimRegister)
	if !isHTTPDocument(d.name) {
		a.bindReferenceMenu(d)
	}
	a.bindBlame(c, d)
	e := editor.View(c.Key(d.description()+"-editor"), d.state).Fill().AutoFocus()
	if e.Focused() && c.Shortcut(ui.Cmd, ui.KeyI) {
		a.attachAISelection(d)
	}
	if a.focusEditor {
		e.Focus()
		a.focusEditor = false
	}
}
