package desktop

import (
	"fmt"
	"github.com/herlanai/omnigo/omniwindow"
	"github.com/herlanai/omnigo/omniwindow/host"
)

type TrayOptions struct {
	ID             string
	Icon           []byte
	IconIsTemplate bool
	ToolTip        string
	Menu           *Menu
}
type Tray struct {
	options TrayOptions
	native  *host.Tray
	closed  bool
}

var pendingTrays []*Tray

func NewTray(o TrayOptions) (*Tray, error) {
	t := &Tray{options: o}
	if App.running.Load() {
		t.create()
	} else {
		pendingTrays = append(pendingTrays, t)
	}
	return t, nil
}
func (t *Tray) create() {
	if t.closed {
		return
	}
	actions := map[string]func(){}
	var convert func([]*MenuItem) []omniwindow.MenuItem
	serial := 0
	convert = func(items []*MenuItem) []omniwindow.MenuItem {
		var out []omniwindow.MenuItem
		for _, item := range items {
			e := item
			serial++
			id := fmt.Sprint(serial)
			actions[id] = func() {
				if e.Click != nil {
					e.Click(e, App.windows[0])
				}
			}
			out = append(out, omniwindow.MenuItem{ID: id, Label: e.Label, Checked: e.Checked, Separator: e.separator, Items: convert(e.Submenu)})
		}
		return out
	}
	var items []*MenuItem
	if t.options.Menu != nil {
		items = t.options.Menu.Items
	}
	o := omnigoTrayOptions(t.options, convert(items), func(e omniwindow.TrayEvent) {
		RunOnMain(func() {
			if fn := actions[e.ItemID]; fn != nil {
				fn()
			}
		})
	})
	go func() {
		v, err := App.native.NewTray(App.ctx, o)
		RunOnMain(func() {
			report(err)
			if err == nil {
				t.native = v
				if t.closed {
					t.Destroy()
				}
			}
		})
	}()
}
func omnigoTrayOptions(o TrayOptions, menu []omniwindow.MenuItem, fn func(omniwindow.TrayEvent)) omniwindow.TrayOptions {
	return omniwindow.TrayOptions{ID: o.ID, Icon: o.Icon, Template: o.IconIsTemplate, ToolTip: o.ToolTip, Menu: menu, OnEvent: fn}
}
func (t *Tray) Destroy() {
	t.closed = true
	if t.native != nil {
		v := t.native
		t.native = nil
		go func() { report(v.Close(App.ctx)) }()
	}
}
