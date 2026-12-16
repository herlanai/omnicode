package ui

import (
	"fmt"
	native "github.com/herlanai/omnigo/omniui/baseui"
	"image/color"
	"math"
	"strings"
	"time"
)

type node struct {
	cornerRadii                    [4]float64
	edgeBorder                     [4]float32
	hasEdgeBorder                  bool
	fontWeight                     int
	radiusSet                      bool
	expanded, checked, checkedSet  bool
	margin                         []float32
	imageSource                    ImageSource
	imageFit                       ImageFit
	sticky                         bool
	counts                         map[string]int
	transition                     ElementTransition
	layout                         native.BoxLayout
	maxLines                       int
	reveal                         bool
	hideScrollbars, keepScrollbars bool

	id, kind, text, label, tip, placeholder                                                    string
	r                                                                                          *Runtime
	c                                                                                          *Context
	children                                                                                   []*node
	native                                                                                     func(string) *native.Element
	composite                                                                                  func(string, []*native.Element) *native.Element
	width, height, minWidth, minHeight, maxWidth, grow, gap, padding, radius, border, fontSize float32
	fillWidth, fillHeight, wrap, disabled, readonly, bold, autoFocus, password, selected       bool
	background, foreground, borderColor                                                        *Color
	click                                                                                      func()
	menu, contextMenu                                                                          func(*Menu)
	scroll                                                                                     *native.ScrollState
	input                                                                                      *string
	buffer                                                                                     *native.TextBuffer
	number                                                                                     *float64
	lo, hi, step                                                                               float64
	split                                                                                      *native.SplitState
	splitValue                                                                                 *float32
	splitPercent, vertical                                                                     bool
	focusTarget                                                                                string
}
type Element struct{ n *node }

func (e Element) ID() string { return e.n.id }
func (e Element) Children(fn func()) Element {
	if fn != nil {
		e.n.r.stack = append(e.n.r.stack, e.n)
		fn()
		e.n.r.stack = e.n.r.stack[:len(e.n.r.stack)-1]
	}
	return e
}
func Composite(c *Context, build func(string, []*native.Element) *native.Element, children func()) Element {
	e := c.add("composite", "")
	e.n.composite = build
	return e.Children(children)
}
func (e Element) OnClick(fn func()) Element         { e.n.click = fn; return e }
func (e Element) Width(v float32) Element           { e.n.width = v; return e }
func (e Element) Height(v float32) Element          { e.n.height = v; return e }
func (e Element) Size(w, h float32) Element         { return e.Width(w).Height(h) }
func (e Element) MinWidth(v float32) Element        { e.n.minWidth = v; return e }
func (e Element) MinHeight(v float32) Element       { e.n.minHeight = v; return e }
func (e Element) MaxWidth(v float32) Element        { e.n.maxWidth = v; return e }
func (e Element) MaxWidthPercent(v float32) Element { return e.MaxWidth(e.n.r.width * v / 100) }
func (e Element) Grow(v float32) Element            { e.n.grow = v; return e }
func (e Element) Shrink(v float32) Element {
	if v == 0 && e.n.width == 0 {
		e.n.width = e.n.minWidth
	}
	return e
}
func (e Element) Basis(v float32) Element { return e.Width(v) }
func (e Element) FillWidth() Element      { e.n.fillWidth = true; return e }
func (e Element) FillHeight() Element     { e.n.fillHeight = true; return e }
func (e Element) Fill() Element           { return e.FillWidth().FillHeight() }
func (e Element) Gap(v float32) Element   { e.n.gap = v; return e }
func (e Element) Padding(v ...float32) Element {
	if len(v) == 0 {
		return e
	}
	t, r, b, l := v[0], v[0], v[0], v[0]
	if len(v) == 2 {
		r, l = v[1], v[1]
	} else if len(v) == 3 {
		r, l, b = v[1], v[1], v[2]
	} else if len(v) >= 4 {
		r, b, l = v[1], v[2], v[3]
	}
	e.n.padding = 0
	e.n.layout.PaddingSet = true
	e.n.layout.PaddingTop = float64(t)
	e.n.layout.PaddingRight = float64(r)
	e.n.layout.PaddingBottom = float64(b)
	e.n.layout.PaddingLeft = float64(l)
	return e
}
func (e Element) Margin(v ...float32) Element { e.n.margin = append([]float32(nil), v...); return e }
func (e Element) Radius(v ...float32) Element {
	if len(v) == 0 {
		return e
	}
	a, b, c, d := v[0], v[0], v[0], v[0]
	if len(v) == 2 {
		b, d = v[1], v[1]
	} else if len(v) == 3 {
		b, d, c = v[1], v[1], v[2]
	} else if len(v) >= 4 {
		b, c, d = v[1], v[2], v[3]
	}
	e.n.radius = v[0]
	e.n.radiusSet = true
	e.n.cornerRadii = [4]float64{float64(a), float64(b), float64(c), float64(d)}
	return e
}

func (e Element) Border(w float32, c Color) Element { e.n.border = w; e.n.borderColor = &c; return e }
func (e Element) BorderWidth(v ...float32) Element {
	if len(v) == 0 {
		return e
	}
	t, r, b, l := v[0], v[0], v[0], v[0]
	if len(v) == 2 {
		r, l = v[1], v[1]
	} else if len(v) == 3 {
		r, l, b = v[1], v[1], v[2]
	} else if len(v) >= 4 {
		r, b, l = v[1], v[2], v[3]
	}
	e.n.edgeBorder = [4]float32{t, r, b, l}
	e.n.hasEdgeBorder = true
	return e
}

func (e Element) BorderColor(c Color) Element { e.n.borderColor = &c; return e }
func (e Element) Background(c Color) Element  { e.n.background = &c; return e }
func (e Element) TextColor(c Color) Element   { e.n.foreground = &c; return e }
func (e Element) FontSize(v float32) Element  { e.n.fontSize = v; return e }
func (e Element) Font(f any) Element {
	switch v := f.(type) {
	case Font:
		e.n.r.state[e.n.id+"/font"] = v.Family
		if v.Weight > 0 {
			e.FontWeight(v.Weight)
		}
		if v.Size > 0 {
			e.FontSize(v.Size)
		}
	case string:
		e.n.r.state[e.n.id+"/font"] = v
	}
	return e
}
func (e Element) FontWeight(v int) Element     { e.n.fontWeight = v; return e }
func (e Element) Bold() Element                { e.n.fontWeight = 600; return e }
func (e Element) Label(v string) Element       { e.n.label = v; return e }
func (e Element) Tooltip(v string) Element     { e.n.tip = v; return e }
func (e Element) Placeholder(v string) Element { e.n.placeholder = v; return e }
func (e Element) Disabled(v bool) Element      { e.n.disabled = v; return e }
func (e Element) ReadOnly(v bool) Element      { e.n.readonly = v; return e }
func (e Element) Wrap() Element                { e.n.wrap = true; return e }
func (e Element) MaxLines(v int) Element {
	e.n.maxLines = v
	if v == 1 {
		e.n.wrap = false
	}
	return e
}
func (e Element) Truncate() Element            { return e.MaxLines(1) }
func (e Element) Ellipsis(_ ...string) Element { return e.MaxLines(1) }
func (e Element) SingleLine() Element {
	if e.n.kind == "textarea" {
		e.n.kind = "input"
	}
	return e.MaxLines(1)
}
func (e Element) Password() Element       { e.n.password = true; return e }
func (e Element) Expanded(v bool) Element { e.n.expanded = v; return e }
func (e Element) Checked(v bool) Element  { e.n.checked, e.n.checkedSet = v, true; return e }
func (e Element) Selectable() Element {
	if e.n.kind == "text" {
		e.n.kind = "selectable"
	}
	return e
}
func (e Element) AutoFocus() Element            { e.n.autoFocus = true; return e }
func (e Element) FocusTarget(id string) Element { e.n.focusTarget = id; return e }
func (e Element) Focus() {
	id := e.n.focusTarget
	if id == "" {
		id = e.n.id
	}
	e.n.r.focus = id
}
func (e Element) Focused() bool {
	if e.n.r.Surface == nil {
		return false
	}
	id := e.n.r.Surface.Focused()
	return id == e.n.id || len(id) > len(e.n.id) && id[:len(e.n.id)+1] == e.n.id+"/"
}
func (e Element) Hovered() bool {
	return e.n.r.hovered == e.n.id || strings.HasPrefix(e.n.r.hovered, e.n.id+"/")
}
func (e Element) Pressed() bool {
	return e.n.r.pressed == e.n.id || strings.HasPrefix(e.n.r.pressed, e.n.id+"/")
}
func (e Element) Clicked() bool {
	if e.n.r.clicked == e.n.id {
		e.n.r.Invalidate()
		return true
	}
	return false
}
func (e Element) Changed() bool {
	v, ok := e.n.r.state[e.n.id+"/changed"].(bool)
	if ok && v {
		delete(e.n.r.state, e.n.id+"/changed")
		e.n.r.Invalidate()
		return true
	}
	return false
}
func (e Element) Bounds() Rect {
	if e.n.r.Surface != nil {
		r, _ := e.n.r.Surface.Bounds(e.n.id)
		return rect(r)
	}
	return Rect{W: e.n.width, H: e.n.height}
}

// Layout-specific alignment and overlay requests are represented by native
// Row/Column composition. Toolbars use fixed dimensions and independent controls.
func (e Element) AlignItems(v Alignment) Element {
	e.n.layout.AlignItems = native.BoxAlignment(v)
	return e
}
func (e Element) Justify(v Alignment) Element { e.n.layout.Justify = native.BoxAlignment(v); return e }
func (e Element) Center() Element             { return e.AlignItems(Center).Justify(Center) }
func (e Element) Absolute() Element           { e.n.layout.Absolute = true; return e }
func (e Element) Top(v float32) Element       { e.n.layout.Top = float64(v); return e }
func (e Element) Right(v float32) Element {
	e.n.layout.Right = float64(v)
	e.n.layout.RightSet = true
	return e
}
func (e Element) Clip() Element {
	if e.n.scroll == nil {
		e.n.scroll = &native.ScrollState{}
	}
	return e
}
func (e Element) Scrollbars(v bool) Element              { e.n.hideScrollbars = !v; return e }
func (e Element) KeepScrollbars(v bool) Element          { e.n.keepScrollbars = v; return e }
func (e Element) Cursor(v CursorType) Element            { e.n.r.state[e.n.id+"/cursor"] = v; return e }
func (e Element) DragWindow() Element                    { e.n.r.state["drag-region"] = e.n.id; return e }
func (e Element) Transition(t ElementTransition) Element { e.n.transition = t; return e }
func (e Element) Menu(fn func(*Menu)) Element            { e.n.menu = fn; return e }
func (e Element) ContextMenu(fn func(*Menu)) Element     { e.n.contextMenu = fn; return e }
func (n *node) compile() *native.Element {
	children := make([]*native.Element, 0, len(n.children))
	for _, c := range n.children {
		if c.fillHeight && n.kind != "row" && c.height == 0 {
			c.grow = max(1, c.grow)
		}
		if c.fillWidth && n.kind == "row" && c.width == 0 {
			c.grow = max(1, c.grow)
		}
		children = append(children, c.compile())
	}
	var e *native.Element
	switch n.kind {
	case "native":
		e = n.native(n.id)
	case "composite":
		e = n.composite(n.id, children)
	case "row":
		if n.click != nil {
			e = native.ActionRow(n.id, n.label, n.click, children...)
		} else {
			e = native.Row(n.id, children...)
		}
	case "button":
		action := func() {

			if !n.disabled {
				n.r.clicked = n.id
				if n.click != nil {
					n.click()
				}
			}
		}
		e = native.Button(n.id, n.text, action).Variant(native.Ghost)
		if len(children) > 0 { // Icon/content button retains the command as its own hit target.
			e = native.ActionRow(n.id, n.label, action, children...).Height(float64(max(24, n.height)))
		}
	case "text":
		e = native.Text(n.id, n.text).Wrap(n.wrap)
	case "selectable":
		key := n.id + "/selectable-buffer"
		b, _ := n.r.state[key].(*native.TextBuffer)
		if b == nil {
			b = native.NewTextBuffer(n.text)
			n.r.state[key] = b
		} else if b.String() != n.text {
			b.Set(n.text)
		}
		n.readonly = true
		e = native.SelectableText(n.id, n.label, b)
	case "input", "textarea":
		if n.kind == "input" {
			e = native.Input(n.id, n.label, n.buffer)
		} else {
			e = native.Textarea(n.id, n.label, n.buffer)
		}
		e.Password(n.password).Placeholder(n.placeholder).OnSubmit(func() { n.r.state[n.id+"/submitted"] = true })
	case "number":
		state := &native.NumberInputState{Value: *n.number}
		e = native.NumberInput(n.id, n.label, state, native.NumberInputOptions{Min: n.lo, Max: n.hi, Step: n.step, OnChange: func(v float64) { *n.number = v }})
	case "scroll", "scroll-x", "scroll-both":
		e = native.ScrollArea(n.id, n.scroll, children...).HorizontalScroll(n.kind != "scroll").Height(0).OverlayScrollbars(true).AutoHideScrollbars(true)
	case "split":
		if len(children) < 2 {
			e = native.Column(n.id, children...)
		} else {
			e = native.Resizable(n.id, n.split, n.vertical, children[0], children[1]).Width(0).Height(0)
		}
	default:
		e = native.Column(n.id, children...)
	}
	if e == nil {
		e = native.Text(n.id, "控件不可用")
	}
	if n.click != nil && n.kind != "button" {
		e.OnActivate(n.click)
		e.OnKey(func(k native.KeyEvent) bool {
			if !k.Up && (k.Key == "Enter" || k.Key == " ") {
				n.click()
				return true
			}
			return false
		})
	}
	width := n.width
	if n.maxWidth > 0 && width > n.maxWidth {
		width = n.maxWidth
	}
	if width > 0 {
		e.Width(float64(width))
	}
	if n.height > 0 {
		e.Height(float64(n.height))
	}
	if n.minHeight > 0 {
		e.MinHeight(float64(n.minHeight))
	}
	e.Expanded(n.expanded)
	// Native controls may already have a checked value bound to application state.
	if n.checkedSet {
		e.Checked(n.checked)
	}
	e.Grow(float64(n.grow)).Gap(float64(n.gap)).Padding(float64(n.padding)).Disabled(n.disabled).ReadOnly(n.readonly)
	if n.fontSize > 0 {
		e.FontSize(float64(max(6, min(72, n.fontSize))))
	}
	if n.fontWeight > 0 {
		e.FontWeight(n.fontWeight)
	}
	if n.radiusSet {
		e.CornerRadius(float64(n.radius))
	}
	if n.label != "" {
		e.Label(n.label)
		if n.kind == "native" {
			e.ControlLabel(n.label)
		}
	}
	if n.autoFocus && n.r.Surface != nil && (n.r.Surface.Focused() == "" || n.r.previousNodes[n.id] == nil) {
		n.r.focus = n.id
		if n.focusTarget != "" {
			n.r.focus = n.focusTarget
		}
	}
	if n.background != nil || n.borderColor != nil {
		e.WithSurfacePainter(func(p *native.Painter, a native.SurfaceAppearance) bool {
			bg := a.Fill
			if n.background != nil {
				bg = n.animatedColor("background", *n.background).NRGBA()
			}
			p.FillCorners(a.Bounds, bg, n.cornerRadii)
			if n.borderColor != nil && n.hasEdgeBorder {
				p.StrokeEdgeCorners(a.Bounds, n.borderColor.NRGBA(), [4]float64{float64(n.edgeBorder[0]), float64(n.edgeBorder[1]), float64(n.edgeBorder[2]), float64(n.edgeBorder[3])}, n.cornerRadii)
			} else if n.borderColor != nil && n.border > 0 {
				p.StrokeCorners(a.Bounds, n.borderColor.NRGBA(), n.cornerRadii, float64(n.border))
			}
			return true
		}, false)
	}
	if n.foreground != nil {
		e.TextColor(n.animatedColor("foreground", *n.foreground).NRGBA())
	}
	n.layout.MinWidth = float64(n.minWidth)
	n.layout.MaxWidth = float64(n.maxWidth)
	n.layout.FillWidth = n.fillWidth
	n.layout.FillHeight = n.fillHeight
	n.layout.FlexBasisZero = n.grow > 0 && n.height == 0
	if f, ok := n.r.state[n.id+"/font"].(string); ok {
		e.FontFamily(f)
	}
	if n.scroll != nil && n.kind != "scroll" && n.kind != "scroll-x" && n.kind != "scroll-both" {
		e.Clip()
	}
	e.BoxLayout(n.layout).MaxLines(n.maxLines).Scrollbars(!n.hideScrollbars, n.keepScrollbars)
	if cursor, ok := n.r.state[n.id+"/cursor"].(CursorType); ok {
		e.Cursor(string(cursor))
	}
	if n.sticky {
		e.StickyTop()
	}
	if n.reveal {
		e.RevealChild(n.id)
	}
	if n.menu != nil || n.contextMenu != nil {
		innerLayout := n.layout
		innerLayout.Absolute = false
		e.BoxLayout(innerLayout)
	}
	if n.menu != nil {
		e = n.wrapMenu(e, n.menu, false)
	}
	if n.contextMenu != nil {
		e = n.wrapMenu(e, n.contextMenu, true)
	}
	if n.menu != nil || n.contextMenu != nil {
		wrapperLayout := n.layout
		wrapperLayout.PaddingSet = false
		wrapperLayout.AlignItems = native.BoxStart
		wrapperLayout.Justify = native.BoxStart
		e.Grow(float64(n.grow)).Width(float64(width)).Height(float64(n.height)).BoxLayout(wrapperLayout)
	}
	if n.tip != "" {
		e.InFlow()
		e = native.Column(n.id+"/with-tooltip", e, native.Tooltip(n.id+"/tip", n.id, n.tip)).Gap(0).Grow(float64(n.grow)).Width(float64(width)).Height(float64(n.height)).BoxLayout(native.BoxLayout{FillWidth: n.fillWidth, FillHeight: n.fillHeight, MinWidth: float64(n.minWidth), MaxWidth: float64(n.maxWidth), Absolute: n.layout.Absolute, Top: n.layout.Top, Right: n.layout.Right, RightSet: n.layout.RightSet})
	}
	if len(n.margin) > 0 {
		v := n.margin
		t, r, b, l := v[0], v[0], v[0], v[0]
		if len(v) == 2 {
			r, l = v[1], v[1]
		} else if len(v) == 3 {
			r, l, b = v[1], v[1], v[2]
		} else if len(v) >= 4 {
			r, b, l = v[1], v[2], v[3]
		}
		e.InFlow()
		wrapper := native.Column(n.id+"/margin", e).Grow(float64(n.grow))
		if n.width > 0 {
			wrapper.Width(float64(n.width + l + r))
		}
		if n.height > 0 {
			wrapper.Height(float64(n.height + t + b))
		}
		layout := native.BoxLayout{PaddingSet: true, PaddingTop: float64(t), PaddingRight: float64(r), PaddingBottom: float64(b), PaddingLeft: float64(l), FillWidth: n.fillWidth, FillHeight: n.fillHeight, FlexBasisZero: n.layout.FlexBasisZero, Absolute: n.layout.Absolute, Top: n.layout.Top, Left: n.layout.Left, Right: n.layout.Right, RightSet: n.layout.RightSet}
		if n.minWidth > 0 {
			layout.MinWidth = float64(n.minWidth + l + r)
		}
		if n.maxWidth > 0 {
			layout.MaxWidth = float64(n.maxWidth + l + r)
		}
		e = wrapper.BoxLayout(layout)
	}
	return e
}

var _ = fmt.Sprint
var _ = math.Max
var _ color.Color = Color{}

func (e Element) Submitted() bool {
	key := e.n.id + "/submitted"
	value, _ := e.n.r.state[key].(bool)
	delete(e.n.r.state, key)
	if value {
		e.n.r.Invalidate()
	}
	return value
}
func (e Element) ScrollIntoView() { e.n.reveal = true }

type colorTween struct {
	from, to, current Color
	started           time.Time
}

func (n *node) animatedColor(key string, target Color) Color {
	if !n.transition.Colors || n.transition.Duration <= 0 {
		return target
	}
	key = n.id + "/transition/" + key
	old, ok := n.r.state[key].(*colorTween)
	if !ok {
		old = &colorTween{from: target, to: target, current: target, started: n.r.clock}
		n.r.state[key] = old
	}
	if old.to != target {
		old.from = old.current
		old.to = target
		old.started = n.r.clock
	}
	t := float32(n.r.clock.Sub(old.started)) / float32(n.transition.Duration)
	t = max(0, min(1, t))
	old.current = old.from.Mix(old.to, t)
	if t < 1 && n.r.Wake != nil {
		n.r.Wake(16 * time.Millisecond)
	}
	return old.current
}

// ResetScroll returns a reused viewport to its origin when its content changes.
func (e Element) ResetScroll() {
	if e.n.scroll != nil {
		e.n.scroll.X, e.n.scroll.Y = 0, 0
	}
}
