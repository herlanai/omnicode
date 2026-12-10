package ui

import (
	"fmt"
	native "github.com/herlanai/omnigo/omniui/baseui"
)

type Menu struct {
	items  []*MenuEntry
	chosen string
	prefix string
}
type MenuEntry struct {
	menu                *Menu
	id, label, shortcut string
	disabled, checked   bool
	hasCheck            bool
	submenu             *Menu
	separator           bool
}

func (m *Menu) Item(label string) *MenuEntry {
	e := &MenuEntry{menu: m, id: fmt.Sprintf("%s/%d", m.prefix, len(m.items)), label: label}
	m.items = append(m.items, e)
	return e
}
func (m *Menu) Separator() {
	m.items = append(m.items, &MenuEntry{id: fmt.Sprintf("%s/%d", m.prefix, len(m.items)), separator: true})
}
func (e *MenuEntry) Disabled(v bool) *MenuEntry   { e.disabled = v; return e }
func (e *MenuEntry) Checked(v bool) *MenuEntry    { e.checked = v; e.hasCheck = true; return e }
func (e *MenuEntry) Chosen() bool                 { return !e.disabled && e.menu.chosen == e.id }
func (e *MenuEntry) Shortcut(s string) *MenuEntry { e.shortcut = s; return e }
func (e *MenuEntry) Submenu(fn func(*Menu)) *MenuEntry {
	e.submenu = &Menu{prefix: e.id, chosen: e.menu.chosen}
	fn(e.submenu)
	return e
}
func (m *Menu) Submenu(label string, fn func(*Menu)) { m.Item(label).Submenu(fn) }
func (m *Menu) native(fn func(*Menu), root string) []native.MenuItem {
	out := make([]native.MenuItem, 0, len(m.items))
	for _, entry := range m.items {
		v := entry
		item := native.MenuItem{ID: v.id, Label: v.label, Shortcut: v.shortcut, Disabled: v.disabled, Separator: v.separator, Action: func() { fn(&Menu{prefix: root, chosen: v.id}) }}
		if v.hasCheck {
			checked := v.checked
			item.Checked = &checked
		}
		if v.submenu != nil {
			item.Children = v.submenu.native(fn, root)
		}
		out = append(out, item)
	}
	return out
}
func (n *node) wrapMenu(anchor *native.Element, fn func(*Menu), context bool) *native.Element {
	m := &Menu{prefix: n.id + "/menu"}
	n.r.menus[n.id] = m
	key := n.id + "/menu-state"
	if context {
		state, _ := n.r.state[key].(*native.ContextMenuState)
		if state == nil {
			state = &native.ContextMenuState{}
			n.r.state[key] = state
		}
		return native.ContextMenuLazy(n.id+"/context", anchor, state, func() []native.MenuItem {
			current := &Menu{prefix: n.id + "/menu"}
			n.r.menus[n.id] = current
			fn(current)
			return current.native(fn, current.prefix)
		})
	}
	state, _ := n.r.state[key].(*native.MenuState)
	if state == nil {
		state = &native.MenuState{}
		n.r.state[key] = state
	}
	if state.Open {
		fn(m)
	}
	return native.DropdownMenuAnchor(n.id+"/dropdown", anchor, state, m.native(fn, m.prefix))
}
