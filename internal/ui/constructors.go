package ui

import (
	"fmt"
	native "github.com/herlanai/omnigo/omniui/baseui"
)

func Row(c *Context) Element                         { return c.add("row", "") }
func Column(c *Context) Element                      { return c.add("column", "") }
func Box(c *Context) Element                         { return c.add("column", "") }
func Button(c *Context, text string) Element         { return c.add("button", text) }
func ButtonBase(c *Context) Element                  { return Button(c, "").Background(Transparent) }
func Text(c *Context, text string) Element           { return c.add("text", text) }
func Spacer(c *Context) Element                      { return Box(c).Grow(1) }
func Input(c *Context, value *string) Element        { return input(c, value, "input") }
func TextAreaBase(c *Context, value *string) Element { return input(c, value, "textarea") }
func input(c *Context, value *string, kind string) Element {
	e := c.add(kind, "")
	e.n.input = value
	key := e.n.id + "/buffer"
	b, _ := c.r.state[key].(*native.TextBuffer)
	if b == nil {
		b = native.NewTextBuffer(*value)
		c.r.state[key] = b
	} else if b.String() != *value {
		b.Set(*value)
	}
	e.n.buffer = b
	snapshot := *value
	c.r.syncs[e.n.id] = func() {
		if *value == snapshot && *value != b.String() {
			*value = b.String()
			c.r.state[e.n.id+"/changed"] = true
		}
	}
	return e
}
func NumberInput(c *Context, v *float64, lo, hi, step float64) Element {
	e := c.add("number", "")
	e.n.number = v
	e.n.lo = lo
	e.n.hi = hi
	e.n.step = step
	return e
}
func scroll(c *Context, kind string) Element {
	e := c.add(kind, "")
	key := e.n.id + "/scroll"
	s, _ := c.r.state[key].(*native.ScrollState)
	if s == nil {
		s = &native.ScrollState{}
		c.r.state[key] = s
	}
	e.n.scroll = s
	return e
}
func Scroll(c *Context) Element           { return scroll(c, "scroll") }
func ScrollHorizontal(c *Context) Element { return scroll(c, "scroll-x") }
func ScrollBoth(c *Context) Element       { return scroll(c, "scroll-both") }
func split(c *Context, value *float32, percent, vertical, right bool, first, second func()) Element {
	e := c.add("split", "")
	e.n.splitValue = value
	e.n.splitPercent = percent
	e.n.vertical = vertical
	key := e.n.id + "/split"
	state, _ := c.r.state[key].(*native.SplitState)
	extent := c.r.width
	if vertical {
		extent = c.r.height
	}
	fraction := float64(*value / extent)
	if percent {
		fraction = float64(*value / 100)
	}
	if state == nil {
		state = &native.SplitState{Fraction: fraction, MinFirst: 20, MinSecond: 20, PixelSize: !percent, FirstSize: float64(*value), DividerSize: 1}
		c.r.state[key] = state
	}
	state.PixelSize = !percent
	state.AnchorSecond = right
	if right {
		state.SecondSize = float64(*value)
	} else if percent {
		state.Fraction = fraction
	} else {
		state.FirstSize = float64(*value)
	}
	e.n.split = state
	exported := *value
	c.r.syncs[e.n.id] = func() {
		if *value != exported {
			return
		}
		if right {
			*value = float32(state.SecondSize)
		} else if percent {
			*value = float32(state.Fraction * 100)
		} else {
			*value = float32(state.FirstSize)
		}
	}
	e.Children(func() {
		Column(c.Key(e.n.id + "/first")).Fill().Children(first)
		Column(c.Key(e.n.id + "/second")).Fill().Children(second)
	})
	return e
}
func Split(c *Context, v *float32, a, b func()) Element {
	return split(c, v, false, false, false, a, b)
}
func SplitPercent(c *Context, v *float32, a, b func()) Element {
	return split(c, v, true, false, false, a, b)
}
func SplitVerticalPercent(c *Context, v *float32, a, b func()) Element {
	return split(c, v, true, true, false, a, b)
}

type ListState struct {
	Scroll native.ScrollState
	Offset int
}
type TableColumn struct {
	ID, Title        string
	Width, MinWidth  float32
	Fixed, RowHeader bool
}

func List(c *Context, state *ListState, count int, row func(int)) Element {
	e := Scroll(c)
	if state != nil {
		e.n.scroll = &state.Scroll
	}
	return e.Children(func() {
		for i := 0; i < count; i++ {
			i := i
			Column(c.Key(fmt.Sprint("list-", i))).FillWidth().Children(func() { row(i) })
		}
	})
}
func Table(c *Context, state *ListState, columns []TableColumn, count int, cell func(int, int)) Element {
	e := ScrollBoth(c)
	if state != nil {
		e.n.scroll = &state.Scroll
	}
	return e.Children(func() {
		header := Row(c.Key("table-header"))
		header.n.sticky = true
		header.Children(func() {
			for i, col := range columns {
				Text(c.Key(fmt.Sprint(i)), col.Title).Width(col.Width).Height(30).Bold()
			}
		})
		for r := 0; r < count; r++ {
			r := r
			Row(c.Key(fmt.Sprint("row-", r))).Children(func() {
				for col, v := range columns {
					col := col
					Column(c.Key(fmt.Sprint(col))).Width(v.Width).MinHeight(28).Children(func() { cell(r, col) })
				}
			})
		}
	})
}
func (c *Context) Surface() *native.Surface { return c.r.Surface }
func BindHandle(c *Context, h *Handle, id string) {
	h.r = c.r
	h.id = id
	if h.requested {
		h.Focus()
		h.requested = false
	}
}

// SplitRight preserves the second pane width when its available space changes.
func SplitRight(c *Context, width *float32, first, second func()) Element {
	return split(c, width, false, false, true, first, second)
}
