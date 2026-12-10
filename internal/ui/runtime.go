package ui

import (
	"fmt"
	native "github.com/herlanai/omnigo/omniui/baseui"
	"net/url"
	"strings"
	"sync"
	"time"
)

type Runtime struct {
	wakeScheduled bool
	previousNodes map[string]*node
	needsFrame    bool
	manualClock   bool
	appliedTheme  *Theme

	Surface                   *native.Surface
	view                      View
	root                      *node
	stack                     []*node
	state                     map[string]any
	theme                     *Theme
	focus                     string
	clock                     time.Time
	started                   time.Time
	after                     time.Duration
	Wake                      func(time.Duration)
	Clipboard                 func(string) bool
	ReadClipboard             func() string
	OpenLink                  func(string) error
	shortcuts                 []InputEvent
	inputs                    map[string]func(InputEvent) bool
	syncs                     map[string]func()
	nodes                     map[string]*node
	hovered, pressed, clicked string
	menus                     map[string]*Menu
	chosen                    string
	width, height             float32
}

func NewRuntime(view View) *Runtime {
	return &Runtime{view: view, state: map[string]any{}, theme: NewTheme(false), clock: time.Now(), started: time.Now(), inputs: map[string]func(InputEvent) bool{}, syncs: map[string]func(){}, nodes: map[string]*node{}, menus: map[string]*Menu{}, width: 1200, height: 800}
}
func (r *Runtime) BeforeRender(s *native.Surface) error {
	r.Surface = s
	if !r.manualClock {
		r.clock = time.Now()
	}
	for _, fn := range r.syncs {
		fn()
	}
	r.syncs = map[string]func(){}
	return nil
}
func (r *Runtime) AfterMount() {
	if r.Surface != nil && r.focus != "" {

		if !r.Surface.Focus(r.focus) {
			for _, a := range r.Surface.Accessibility() {
				if strings.HasPrefix(a.ID, r.focus+"/") && a.Role == "textbox" && r.Surface.Focus(a.ID) {
					r.focus = ""
					return
				}
			}
			for _, a := range r.Surface.Accessibility() {
				if strings.HasPrefix(a.ID, r.focus+"/") && a.CanFocus && r.Surface.Focus(a.ID) {
					break
				}
			}
		}
		r.focus = ""
	}
}
func (r *Runtime) NextWakeup() time.Duration { return r.after }
func (r *Runtime) SetSize(w, h float32)      { r.width, r.height = w, h }
func (r *Runtime) SetNow(t time.Time)        { r.clock = t; r.manualClock = true }
func (r *Runtime) View() *native.Element     { return r.Build(r.view) }
func (r *Runtime) Build(view View) *native.Element {
	if r.state == nil {
		panic("ui: use NewRuntime")
	}
	r.after = 0
	r.wakeScheduled = false
	r.needsFrame = false
	r.inputs = map[string]func(InputEvent) bool{}
	r.previousNodes = r.nodes
	r.nodes = map[string]*node{}
	r.menus = map[string]*Menu{}
	r.root = &node{id: "app-root", kind: "column", r: r, grow: 1}
	r.stack = []*node{r.root}
	c := &Context{r: r, prefix: "app-root"}
	view(c)
	out := r.root.compile()
	r.shortcuts = nil
	r.clicked = ""
	r.chosen = ""
	if r.Surface != nil && (r.appliedTheme == nil || *r.appliedTheme != *r.theme) {
		_ = r.Surface.SetTheme(r.theme.Native())
		snapshot := *r.theme
		r.appliedTheme = &snapshot
	}
	if r.Wake != nil {
		if r.needsFrame {
			r.Wake(0)
		} else if r.wakeScheduled {
			r.Wake(r.after)
		}
	}
	return out
}

var runtimes sync.Map

func Build(view View, s *native.Surface) *native.Element {
	v, _ := runtimes.LoadOrStore(s, NewRuntime(view))
	r := v.(*Runtime)
	r.BeforeRender(s)
	return r.Build(view)
}
func (r *Runtime) focusedInput(ev InputEvent) bool {
	if r.Surface == nil {
		return false
	}
	id := r.Surface.Focused()
	best := ""
	var fn func(InputEvent) bool
	for prefix, f := range r.inputs {
		if strings.HasPrefix(id, prefix) && len(prefix) > len(best) {
			best, fn = prefix, f
		}
	}
	return fn != nil && fn(ev)
}
func (r *Runtime) BeforeKey(e native.KeyEvent) bool {
	if e.Up {
		return false
	}
	ev := InputEvent{Kind: InputKeyDown, Key: e.Key, Mods: nativeMods(e)}
	if r.focusedInput(ev) {
		return true
	}
	r.shortcuts = append(r.shortcuts, ev)
	return false
}
func (r *Runtime) BeforeText(s string) bool {
	return r.focusedInput(InputEvent{Kind: InputText, Text: s})
}
func (r *Runtime) BeforePointer(e native.PointerEvent) bool {
	if r.Surface == nil {
		return false
	}
	r.hovered = r.Surface.HitTest(e.X, e.Y)
	if e.Kind == "leave" || e.Kind == "cancel" {
		r.hovered = ""
	}
	kind := InputPointerMove
	if e.Kind == "down" {
		r.pressed = r.hovered
		kind = InputPointerDown
	}
	if e.Kind == "up" {
		r.pressed = ""
	}
	best := ""
	var fn func(InputEvent) bool
	for prefix, f := range r.inputs {
		if strings.HasPrefix(r.hovered, prefix) && len(prefix) > len(best) {
			best, fn = prefix, f
		}
	}
	if fn != nil {
		return fn(InputEvent{Kind: kind, X: float32(e.X), Y: float32(e.Y), Mods: nativeMods(native.KeyEvent{Ctrl: e.Ctrl, Alt: e.Alt, Super: e.Super, Command: e.Command, Shift: e.Shift})})
	}
	return false
}

func (r *Runtime) Key(e native.KeyEvent) error {
	if r.BeforeKey(e) {
		return nil
	}
	return r.Surface.Key(e)
}
func (r *Runtime) TextInput(s string) error {
	if r.BeforeText(s) {
		return nil
	}
	return r.Surface.TextInput(s)
}
func (r *Runtime) Pointer(e native.PointerEvent) error {
	if r.BeforePointer(e) {
		return nil
	}
	return r.Surface.Pointer(e)
}

type Context struct {
	r                *Runtime
	prefix           string
	serial           int
	persistentSerial int
}

func (c *Context) Runtime() *Runtime { return c.r }
func (c *Context) Key(key any) *Context {
	return &Context{r: c.r, prefix: c.prefix + "/" + fmt.Sprint(key)}
}
func (c *Context) Persistent(key string, init func() any) any {
	c.persistentSerial++
	parent := c.r.stack[len(c.r.stack)-1].id
	k := unique(parent+"/"+c.prefix+"/state/"+key, c.persistentSerial)
	if v, ok := c.r.state[k]; ok {
		return v
	}
	v := init()
	c.r.state[k] = v
	return v
}
func (c *Context) RegisterInput(prefix string, fn func(InputEvent) bool) { c.r.inputs[prefix] = fn }
func (c *Context) Theme() *Theme                                         { return c.r.theme }
func (c *Context) SetTheme(t *Theme) {
	if t != nil {
		c.r.theme = t
	}
}
func (c *Context) Now() time.Time { return c.r.clock }
func (c *Context) After(d time.Duration) {
	if d < 0 {
		d = 0
	}
	if !c.r.wakeScheduled || d < c.r.after {
		c.r.after = d
		c.r.wakeScheduled = true
	}
}

func (c *Context) Size() (float32, float32) { return c.r.width, c.r.height }
func (c *Context) Modifiers() Modifiers {
	if len(c.r.shortcuts) > 0 {
		return c.r.shortcuts[len(c.r.shortcuts)-1].Mods
	}
	return 0
}
func (c *Context) Shortcut(m Modifiers, k Key) bool {
	for i, e := range c.r.shortcuts {
		if e.Mods == m && strings.EqualFold(e.Key, k) {
			c.r.shortcuts = append(c.r.shortcuts[:i], c.r.shortcuts[i+1:]...)
			c.r.Invalidate()
			return true
		}
	}
	return false
}

type TitleBarInsets struct{ Left, Right, Height float32 }

func (c *Context) TitleBar() TitleBarInsets { return TitleBarInsets{Left: 76, Height: 40} }
func (c *Context) WriteClipboard(s string) bool {
	if c.r.Clipboard != nil {
		return c.r.Clipboard(s)
	}
	c.r.state["clipboard"] = s
	return true
}
func (c *Context) ReadClipboard() string {
	if c.r.ReadClipboard != nil {
		return c.r.ReadClipboard()
	}
	text, _ := c.r.state["clipboard"].(string)
	return text
}
func (c *Context) OpenURL(s string) error {
	if c.r.OpenLink != nil {
		return c.r.OpenLink(s)
	}
	return nil
}
func SafeToOpen(s string) bool {
	u, e := url.Parse(s)
	return e == nil && (u.Scheme == "https" || u.Scheme == "http" || u.Scheme == "mailto")
}
func (c *Context) add(kind, text string) Element {
	c.serial++
	p := c.r.stack[len(c.r.stack)-1]
	if p.counts == nil {
		p.counts = map[string]int{}
	}
	p.counts[c.prefix]++
	n := &node{id: unique(p.id+"/"+c.prefix, p.counts[c.prefix]), kind: kind, text: text, label: text, r: c.r, c: c}
	p.children = append(p.children, n)
	c.r.nodes[n.id] = n
	return Element{n}
}
func Native(c *Context, build func(id string) *native.Element) Element {
	e := c.add("native", "")
	e.n.native = build
	return e
}
func (c *Context) OnSync(id string, fn func()) { c.r.syncs[id] = fn }

type Handle struct {
	id        string
	r         *Runtime
	requested bool
}

func (h *Handle) Focus() {
	if h.r != nil {
		h.r.focus = h.id
	} else {
		h.requested = true
	}
}
func (h *Handle) Focused(c *Context) bool { return c.r.Surface != nil && c.r.Surface.Focused() == h.id }
func (e Element) Bind(h *Handle) Element {
	h.id = e.n.id
	h.r = e.n.r
	if h.requested {
		h.Focus()
		h.requested = false
	}
	return e
}

func (h *Handle) Bind(c *Context, id string) { BindHandle(c, h, id) }

func (r *Runtime) DragRegion() string { s, _ := r.state["drag-region"].(string); return s }

func (r *Runtime) Invalidate() {
	r.needsFrame = true
	if r.Wake != nil {
		r.Wake(0)
	}
}
func (c *Context) MarkChanged(id string) { c.r.state[id+"/changed"] = true; c.r.Invalidate() }
