// Package ui composes application UI state into OmniGo's native controls.
// It owns no platform renderer or text engine.
package ui

import (
	"fmt"
	native "github.com/herlanai/omnigo/omniui/baseui"
	"image/color"
	"strconv"
	"strings"
	"time"
)

type Color struct{ R, G, B, A uint8 }

var Transparent = Color{}

func RGB(r, g, b uint8) Color { return Color{r, g, b, 255} }
func Hex(s string) Color {
	v, e := strconv.ParseUint(strings.TrimPrefix(s, "#"), 16, 32)
	if e != nil {
		panic(e)
	}
	if len(strings.TrimPrefix(s, "#")) == 8 {
		return Color{uint8(v >> 24), uint8(v >> 16), uint8(v >> 8), uint8(v)}
	}
	return RGB(uint8(v>>16), uint8(v>>8), uint8(v))
}
func (c Color) NRGBA() color.NRGBA                     { return color.NRGBA{c.R, c.G, c.B, c.A} }
func (c Color) RGBA() (uint32, uint32, uint32, uint32) { return c.NRGBA().RGBA() }
func (c Color) Mix(o Color, t float32) Color {
	f := func(a, b uint8) uint8 { return uint8(float32(a)*(1-t) + float32(b)*t) }
	return Color{f(c.R, o.R), f(c.G, o.G), f(c.B, o.B), f(c.A, o.A)}
}
func fromColor(c color.NRGBA) Color { return Color{c.R, c.G, c.B, c.A} }

type Theme struct {
	Dark                                                                                                                      bool
	Font                                                                                                                      string
	FontSize                                                                                                                  float32
	Radius                                                                                                                    float32
	Background, Sidebar, Surface, SurfaceHover, SurfacePressed, Text, TextMuted, Border, Accent, Selection, Danger, Scrollbar Color
}

func NewTheme(dark bool) *Theme {
	n := native.NewTheme(dark)
	return &Theme{Dark: dark, FontSize: 14, Background: fromColor(n.Background), Sidebar: fromColor(n.Muted), Surface: fromColor(n.Surface), SurfaceHover: fromColor(n.Hover), SurfacePressed: fromColor(n.Selection), Text: fromColor(n.Text), TextMuted: fromColor(n.MutedText), Border: fromColor(n.Border), Accent: fromColor(n.Accent), Selection: fromColor(n.Selection), Danger: fromColor(n.Danger), Scrollbar: fromColor(n.Border)}
}
func (t *Theme) Native() native.Theme {
	n := native.NewTheme(t.Dark)
	n.FontFamily = t.Font
	if n.FontFamily == "" {
		n.FontFamily = "system-ui"
	}
	n.Background = t.Background.NRGBA()
	n.Surface = t.Surface.NRGBA()
	n.Text = t.Text.NRGBA()
	n.MutedText = t.TextMuted.NRGBA()
	n.Muted = t.Sidebar.NRGBA()
	n.Hover = t.SurfaceHover.NRGBA()
	n.Border = t.Border.NRGBA()
	n.Accent = t.Accent.NRGBA()
	n.Selection = t.Selection.NRGBA()
	n.Danger = t.Danger.NRGBA()
	n.Scrollbar = t.Scrollbar.NRGBA()
	n.Radius = float64(t.Radius)
	menuBackground, menuHover, menuBorder := Hex("#ffffff"), Hex("#f4f4f4"), Hex("#e4e4e4")
	if t.Dark {
		menuBackground, menuHover, menuBorder = Hex("#252525"), Hex("#353535"), Hex("#454545")
	}
	n.MenuStyle = &native.MenuAppearance{
		PanelRadius: 16, ItemRadius: 12, RowHeight: 36,
		Background: menuBackground.NRGBA(), Hover: menuHover.NRGBA(), Border: menuBorder.NRGBA(),
	}
	if t.FontSize > 0 {
		n.FontSize = float64(t.FontSize)
	}
	return n
}

type Font struct {
	Family string
	Size   float32
	Weight int
}
type Rect struct{ X, Y, W, H float32 }

func rect(r native.Rect) Rect { return Rect{float32(r.X), float32(r.Y), float32(r.W), float32(r.H)} }

type Alignment uint8

const (
	Start Alignment = iota
	Center
	End
)

type CursorType string

const (
	CursorPointer   CursorType = "pointer"
	CursorResizeEW  CursorType = "resize-ew"
	CursorResizeNS  CursorType = "resize-ns"
	CursorResizeRow CursorType = "resize-row"
)

type Key = string
type Modifiers uint32

const (
	Cmd Modifiers = 1 << iota
	Ctrl
	Alt
	Shift
)
const (
	KeyA         = "a"
	KeyB         = "b"
	KeyF         = "f"
	KeyI         = "i"
	KeyN         = "n"
	KeyO         = "o"
	KeyP         = "p"
	KeyR         = "r"
	KeyS         = "s"
	KeyV         = "v"
	KeyW         = "w"
	KeyZ         = "z"
	KeyBackquote = "`"
	KeyBackspace = "Backspace"
	KeyDelete    = "Delete"
	KeyDown      = "Down"
	KeyEnd       = "End"
	KeyEnter     = "Enter"
	KeyEscape    = "Escape"
	KeyF12       = "F12"
	KeyLeft      = "Left"
	KeyRight     = "Right"
	KeyTab       = "Tab"
	KeyUp        = "Up"
)

type InputKind uint8

const (
	InputKeyDown InputKind = iota
	InputPointerDown
	InputText
	InputPointerMove
)

type InputEvent struct {
	Kind InputKind
	Key  Key
	Mods Modifiers
	Text string
	X, Y float32
}

func nativeMods(e native.KeyEvent) Modifiers {
	var m Modifiers
	if e.Command || e.Super {
		m |= Cmd
	}
	if e.Ctrl {
		m |= Ctrl
	}
	if e.Alt {
		m |= Alt
	}
	if e.Shift {
		m |= Shift
	}
	return m
}
func keyEvent(m Modifiers, k Key) native.KeyEvent {
	return native.KeyEvent{Key: k, Command: m&Cmd != 0, Super: m&Cmd != 0, Ctrl: m&Ctrl != 0, Alt: m&Alt != 0, Shift: m&Shift != 0}
}

type ElementTransition struct {
	Colors   bool
	Duration time.Duration
}
type View = func(*Context)

func unique(prefix string, n int) string { return fmt.Sprintf("%s/%d", prefix, n) }

func (c Color) Alpha(a float32) Color { c.A = uint8(max(0, min(1, a)) * 255); return c }
