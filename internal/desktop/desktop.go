// Package desktop composes omnicode's desktop lifecycle using OmniGo's native
// host. Native menus, windows, sheets and input remain owned by the framework.
package desktop

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync/atomic"
	"time"

	"github.com/herlanai/omnigo"
	native "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniwindow"
	"github.com/herlanai/omnigo/omniwindow/clipboard"
	"github.com/herlanai/omnigo/omniwindow/host"
	"github.com/herlanai/omnigo/omniwindow/system"
	"omnicode/internal/ui"
)

type Point = omnigo.Point

const TitleBarHiddenInset = omnigo.TitleBarHiddenInset
const MessageWarning = "warning"

type CloseEvent struct{ prevented bool }

func (e *CloseEvent) PreventDefault() { e.prevented = true }

type WindowOptions struct {
	Title                                              string
	TitleBarStyle                                      omniwindow.TitleBarStyle
	TrafficLightPosition                               *Point
	TitleBarHeight, Width, Height, MinWidth, MinHeight int
	BackgroundColor                                    string
	Hidden                                             bool
	Content                                            func(*ui.Context)
}
type Window struct {
	id                                       string
	options                                  WindowOptions
	dark                                     bool
	services                                 host.WindowServices
	runtime                                  *ui.Runtime
	closed, opening, forceClose, initialized bool
	onClose                                  func(*CloseEvent)
	onClosed                                 []func()
	ready                                    []func()
	web                                      *WebView
	timer                                    *time.Timer
	wakeAt                                   time.Time
	wakeToken                                uint64
}
type application struct {
	native   *omnigo.Application
	ctx      context.Context
	cancel   context.CancelFunc
	windows  []*Window
	ready    []func()
	started  []func()
	quit     []func()
	openFile func(string)
	menu     *Menu
	icon     []byte
	running  atomic.Bool
	Dock     dock
}

var App = &application{}

func (a *application) WhenReady(fn func()) {
	if a.running.Load() && a.native != nil {
		RunOnMain(fn)
		return
	}
	a.ready = append(a.ready, fn)
}
func (a *application) OnStarted(fn func())        { a.started = append(a.started, fn) }
func (a *application) OnOpenFile(fn func(string)) { a.openFile = fn }
func (a *application) OnQuit(fn func())           { a.quit = append(a.quit, fn) }
func (a *application) SetMenu(m *Menu) {
	a.menu = m
	if a.native != nil {
		RunOnMain(func() { report(host.SetApplicationMenu(nativeMenu(m))) })
	}
}
func (a *application) Quit() {
	RunOnMain(func() {
		for _, w := range a.windows {
			if !w.closed && !w.canClose() {
				return
			}
		}
		if a.cancel != nil {
			a.cancel()
		}
	})
}
func (a *application) Run() error {
	a.ctx, a.cancel = context.WithCancel(context.Background())
	defer a.cancel()
	for _, fn := range a.ready {
		fn()
	}
	a.ready = nil
	if len(a.windows) == 0 {
		return errors.New("desktop: no initial window")
	}
	initial := a.windows[0]
	application, err := omnigo.New(omnigo.Options{Name: "omnicode", Icon: a.icon, InitialWindow: initial.id, CreateWindow: func(id string, dark bool, s host.WindowServices) (host.ContentWindowOptions, error) {
		for _, w := range a.windows {
			if w.id == id && !w.closed {
				w.dark = dark
				return w.content(s), nil
			}
		}
		return host.ContentWindowOptions{}, fmt.Errorf("unknown window %q", id)
	}, OnReady: func(n *omnigo.Application) {
		a.running.Store(true)
		// Initial rendering runs before OnReady. Arm its deferred refreshes now;
		// dispatching them earlier would drop them in RunOnMain and leave an
		// expired timer permanently blocking every subsequent wake request.
		for _, w := range a.windows {
			if !w.wakeAt.IsZero() {
				w.scheduleWake(time.Until(w.wakeAt))
			}
		}
		report(host.ConfigureDesktop(host.DesktopCallbacks{OpenFile: func(path string) {
			if a.openFile != nil {
				a.openFile(path)
			}
		}, CanQuit: func() bool {
			for _, w := range a.windows {
				if !w.closed && !w.canClose() {
					return false
				}
			}
			return true
		}, Quit: a.cancel}))
		report(host.SetApplicationMenu(nativeMenu(a.menu)))
		if a.Dock.menu != nil {
			report(host.SetDockMenu(nativeMenu(a.Dock.menu)))
		}
		for _, w := range a.windows[1:] {
			if !w.options.Hidden {
				w.Show()
			}
		}
		for _, t := range pendingTrays {
			t.create()
		}
		pendingTrays = nil
		go a.watchAppearance()
		for _, fn := range a.started {
			fn()
		}
		a.started = nil
	}})
	if err != nil {
		return err
	}
	a.native = application
	err = application.Run(a.ctx)
	a.running.Store(false)
	for _, fn := range a.quit {
		fn()
	}
	return err
}
func (a *application) watchAppearance() {
	if state, err := a.native.Appearance(a.ctx); err == nil {
		RunOnMain(func() { Theme.dark = state.Dark; Theme.updated() })
	}
	sub, err := a.native.WatchSystemEvents(a.ctx)
	if err != nil {
		return
	}
	defer sub.Close()
	for {
		select {
		case <-a.ctx.Done():
			return
		case _, ok := <-sub.Events:
			if !ok {
				return
			}
			if state, err := a.native.Appearance(a.ctx); err == nil {
				RunOnMain(func() { Theme.dark = state.Dark; Theme.updated() })
			}
		}
	}
}

// PostUI drops background notifications outside a live window session.
func PostUI(fn func()) {
	if App.running.Load() {
		RunOnMain(fn)
	}
}
func RunOnMain(fn func()) {
	if host.OnUIThread() || App.native == nil {
		fn()
		return
	}
	if !App.running.Load() {
		return
	}
	_, err := App.native.Dispatch(App.ctx, func() error { fn(); return nil })
	report(err)
}
func report(err error) {
	if errors.Is(err, context.Canceled) && App.ctx != nil && App.ctx.Err() != nil {
		return
	}
	if err != nil {
		log.Printf("omnicode desktop: %v", err)
	}
}
func NewWindow(o WindowOptions) *Window {
	w := &Window{id: fmt.Sprintf("window-%d", len(App.windows)+1), options: o}
	App.windows = append(App.windows, w)
	if App.running.Load() && !o.Hidden {
		w.Show()
	}
	return w
}
func (w *Window) canClose() bool {
	if w.forceClose {
		return true
	}
	e := &CloseEvent{}
	if w.onClose != nil {
		w.onClose(e)
	}
	return !e.prevented
}
func (w *Window) content(s host.WindowServices) host.ContentWindowOptions {
	w.services = s
	w.runtime = ui.NewRuntime(w.options.Content)
	w.runtime.SetSize(float32(w.options.Width), float32(w.options.Height))
	w.runtime.Clipboard = s.WriteClipboard
	w.runtime.ReadClipboard = func() string { text, _ := Clipboard.ReadText(); return text }
	w.runtime.OpenLink = Shell.OpenExternal
	w.runtime.Wake = w.scheduleWake
	p := w.options.TrafficLightPosition
	if p == nil {
		p = &Point{X: 12, Y: 11}
	}
	c := host.ContentWindowOptions{Title: w.options.Title, Width: w.options.Width, Height: w.options.Height, MinWidth: w.options.MinWidth, MinHeight: w.options.MinHeight, WindowButtons: &host.WindowButtonLayout{Left: p.X, Top: p.Y}, TitleBarHidden: func() bool { return w.options.TitleBarStyle == TitleBarHiddenInset }, DragRegionID: w.runtime.DragRegion, View: w.runtime.View,
		BeforeRender: func(surface *native.Surface) error {
			if !w.initialized {
				w.initialized = true
				for _, fn := range w.ready {
					fn()
				}
				w.ready = nil
			}
			w.runtime.SetNow(time.Now())
			if bounds, ok := surface.Bounds("app-root"); ok {
				w.runtime.SetSize(float32(bounds.W), float32(bounds.H))
			}
			return w.runtime.BeforeRender(surface)
		},
		AfterMount: func(*native.Surface) { w.runtime.AfterMount() }, CanClose: w.canClose,
		// App popups share OmniGo's menu styling; the macOS menu bar remains native.
		NativeContextMenus: true,
		HandleKey:          w.runtime.BeforeKey, HandleText: w.runtime.BeforeText, HandlePointer: w.runtime.BeforePointer,
		Close: w.didClose,
	}
	w.configureRenderer(&c)
	if w.web != nil {
		c.WebView = &host.WebViewOptions{URL: w.web.url, HTML: "", OnStateReady: func(s *native.WebViewState) { w.web.state = s }, OnReady: func(p host.WebPage) {
			w.web.native = p
		}}
	}
	return c
}

// scheduleWake retains the earliest pending deadline across renders. Each
// callback is generation-checked on the UI thread so replaced timers cannot
// consume a newer invalidation.
func (w *Window) scheduleWake(delay time.Duration) {
	if w.closed {
		return
	}
	at := time.Now().Add(max(time.Millisecond, delay))
	if !App.running.Load() {
		if w.wakeAt.IsZero() || at.Before(w.wakeAt) {
			w.wakeAt = at
		}
		return
	}
	if w.timer != nil && !w.wakeAt.After(at) {
		return
	}
	if w.timer != nil {
		w.timer.Stop()
	}
	w.wakeToken++
	token := w.wakeToken
	w.wakeAt = at
	w.timer = time.AfterFunc(time.Until(at), func() {
		RunOnMain(func() {
			if w.closed || token != w.wakeToken {
				return
			}
			w.timer = nil
			w.wakeAt = time.Time{}
			w.Invalidate()
		})
	})
}

// Poll runs lightweight checks on the UI thread without forcing a paint.
// Arm only once the main loop accepts dispatches, including for the first
// window, which is rendered before OnReady. Never queue overlapping checks.
func (w *Window) Poll(interval time.Duration, changed func() bool) {
	if !App.running.Load() {
		App.OnStarted(func() { w.Poll(interval, changed) })
		return
	}
	if w.closed {
		return
	}
	var timer *time.Timer
	tick := func() {
		RunOnMain(func() {
			if w.closed {
				return
			}
			if changed() {
				w.Invalidate()
			}
			if !w.closed {
				timer.Reset(interval)
			}
		})
	}
	timer = time.AfterFunc(interval, tick)
	w.OnClosed(func() { timer.Stop() })
}

func (w *Window) didClose() {
	if w.closed {
		return
	}
	w.closed = true
	w.wakeToken++
	if w.timer != nil {
		w.timer.Stop()
	}
	for _, fn := range w.onClosed {
		fn()
	}
}
func (w *Window) OnClose(fn func(*CloseEvent)) { w.onClose = fn }
func (w *Window) OnClosed(fn func())           { w.onClosed = append(w.onClosed, fn) }
func (w *Window) WhenReady(fn func()) {
	if w.initialized {
		fn()
	} else {
		w.ready = append(w.ready, fn)
	}
}
func (w *Window) Show() {
	if w.closed {
		return
	}
	if w.services.Show != nil {
		RunOnMain(w.services.Show)
		return
	}
	if !App.running.Load() || w.opening {
		return
	}
	w.opening = true
	go func() {
		err := App.native.OpenContentWindow(App.ctx, w.id, Theme.dark)
		if err != nil {
			RunOnMain(func() { w.opening = false })
			report(err)
		}
	}()
}
func (w *Window) Focus() { w.Show() }
func (w *Window) Invalidate() {
	if w.closed {
		return
	}
	if w.services.Invalidate != nil {
		w.services.Invalidate()
	}
}
func (w *Window) Close() {
	RunOnMain(func() {
		if w.services.Close != nil {
			w.services.Close()
		} else if w.canClose() {
			w.didClose()
		}
	})
}
func (w *Window) Destroy() { w.forceClose = true; w.Close() }
func (w *Window) NativeHandle() uintptr {
	if w.services.NativeHandle != nil {
		return w.services.NativeHandle()
	}
	return 0
}
func (w *Window) SetTitle(title string) {
	w.options.Title = title
	if w.services.SetTitle != nil {
		w.services.SetTitle(title)
	}
}

type MenuItem struct {
	Label, Subtitle, ToolTip, Accelerator, Role string
	Type                                        int
	Checked, Enabled                            bool
	Submenu                                     []*MenuItem
	Click                                       func(*MenuItem, *Window)
	separator                                   bool
}

const (
	MenuItemCheckbox = 1
	RoleAppMenu      = "app"
	RoleEditMenu     = "edit"
	RoleWindowMenu   = "window"
)

type Menu struct{ Items []*MenuItem }

func NewMenu(items []*MenuItem) *Menu { return &Menu{items} }
func Separator() *MenuItem            { return &MenuItem{separator: true} }
func nativeMenu(m *Menu) []host.NativeMenuItem {
	if m == nil {
		return nil
	}
	var out []host.NativeMenuItem
	for _, entry := range m.Items {
		e := entry
		if e.Role == RoleAppMenu {
			out = append(out, host.NativeMenuItem{Label: "omnicode", Children: []host.NativeMenuItem{{Label: "Quit omnicode", Accelerator: "Cmd+Q", Action: App.Quit}}})
			continue
		}
		if e.Role == RoleEditMenu {
			var children []host.NativeMenuItem
			for _, r := range []struct{ label, role, key string }{{"Undo", "undo", "Cmd+Z"}, {"Redo", "redo", "Cmd+Shift+Z"}, {"Cut", "cut", "Cmd+X"}, {"Copy", "copy", "Cmd+C"}, {"Paste", "paste", "Cmd+V"}, {"Select All", "selectAll", "Cmd+A"}} {
				children = append(children, host.NativeMenuItem{Label: r.label, Role: r.role, Accelerator: r.key})
			}
			out = append(out, host.NativeMenuItem{Label: "Edit", Children: children})
			continue
		}
		if e.Role == RoleWindowMenu {
			out = append(out, host.NativeMenuItem{Label: "Window", Children: []host.NativeMenuItem{{Label: "Minimize", Role: "performMiniaturize", Accelerator: "Cmd+M"}}})
			continue
		}
		out = append(out, host.NativeMenuItem{Label: e.Label, Subtitle: e.Subtitle, Tooltip: e.ToolTip, Checked: e.Checked, Separator: e.separator, Accelerator: e.Accelerator, Children: nativeMenu(NewMenu(e.Submenu)), Action: func() {
			if e.Click != nil {
				var w *Window
				active := host.ActiveNativeWindow()
				for _, candidate := range App.windows {
					if !candidate.closed && candidate.NativeHandle() == active {
						w = candidate
						break
					}
				}
				e.Click(e, w)
			}
		}})
	}
	return out
}

type dock struct{ menu *Menu }

func (d *dock) SetIcon(data []byte) error { App.icon = append([]byte(nil), data...); return nil }
func (d *dock) SetMenu(m *Menu) {
	d.menu = m
	if App.running.Load() {
		report(host.SetDockMenu(nativeMenu(m)))
	}
}

type theme struct {
	dark      bool
	callbacks []func()
}

var Theme theme

func (t *theme) IsDark() bool        { return t.dark }
func (t *theme) OnUpdated(fn func()) { t.callbacks = append(t.callbacks, fn) }
func (t *theme) updated() {
	for _, fn := range t.callbacks {
		fn()
	}
}

type OpenDialogOptions struct {
	Parent              *Window
	Title, DefaultPath  string
	Directory, Multiple bool
}
type SaveDialogOptions struct {
	Parent             *Window
	Title, DefaultPath string
	CreateDirectories  bool
}
type MessageOptions struct {
	Parent                       *Window
	Title, Type, Message, Detail string
	Buttons                      []string
	DefaultButton, CancelButton  int
	DestructiveButtons           []int
}
type dialogs struct{}

var Dialog dialogs

func (d dialogs) Open(o OpenDialogOptions) ([]string, error) {
	v := omniwindow.FileDialogOptions{Title: o.Title, DefaultPath: o.DefaultPath, Directory: o.Directory, Multiple: o.Multiple}
	if o.Parent != nil {
		v.Parent = o.Parent.id
		v.ParentDark = o.Parent.dark
	}
	r, e := host.OpenDialogModal(v)
	return r.Paths, e
}
func (d dialogs) Save(o SaveDialogOptions) (string, error) {
	v := omniwindow.FileDialogOptions{Title: o.Title, DefaultPath: o.DefaultPath, CreateDirectories: o.CreateDirectories}
	if o.Parent != nil {
		v.Parent = o.Parent.id
		v.ParentDark = o.Parent.dark
	}
	r, e := host.SaveDialogModal(v)
	if len(r.Paths) == 0 {
		return "", e
	}
	return r.Paths[0], e
}

type MessageResult struct{ Button int }

func (d dialogs) Message(o MessageOptions) (MessageResult, error) {
	v := omniwindow.MessageDialogOptions{Title: o.Title, Kind: o.Type, Message: o.Message, Detail: o.Detail, Buttons: o.Buttons, DefaultButton: o.DefaultButton, CancelButton: o.CancelButton, DestructiveButtons: o.DestructiveButtons}
	if o.Parent != nil {
		v.Parent = o.Parent.id
		v.ParentDark = o.Parent.dark
	}
	r, e := host.MessageDialogModal(v)
	return MessageResult{Button: r.Response}, e
}

type shell struct{}

var Shell shell

func (shell) OpenExternal(path string) error     { return system.OpenURL(context.Background(), path) }
func (shell) OpenPath(path string) error         { return system.OpenPath(context.Background(), path) }
func (shell) ShowItemInFolder(path string) error { return system.Reveal(context.Background(), path) }
func (shell) TrashItem(path string) error        { return system.Trash(context.Background(), path) }

type clipboardService struct{}

var Clipboard clipboardService

func (clipboardService) ReadText() (string, error) {
	b, err := clipboard.Open(clipboard.Options{})
	if err != nil {
		return "", err
	}
	defer b.Close()
	return b.ReadText(context.Background())
}

func (clipboardService) WriteText(text string) error {
	b, e := clipboard.Open(clipboard.Options{})
	if e != nil {
		return e
	}
	defer b.Close()
	return b.WriteText(context.Background(), text)
}
