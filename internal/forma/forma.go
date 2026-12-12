// Package forma composes omnicode's forms and AI interface from OmniGo controls.
package forma

import (
	"strings"
	"time"

	native "github.com/herlanai/omnigo/omniui/baseui"
	md "github.com/herlanai/omnigo/omniui/plugins/markdown"
	ui "omnicode/internal/ui"
)

type Preset string
type ThemeOptions struct {
	Preset   Preset
	Dark     bool
	Radius   *float32
	FontSize float32
}

func NewTheme(o ThemeOptions) *ui.Theme {
	t := ui.NewTheme(o.Dark)
	t.Radius = 16
	t.FontSize = 14
	if o.Radius != nil {
		t.Radius = *o.Radius
	}
	if o.FontSize != 0 {
		t.FontSize = o.FontSize
	}
	return t
}

type Variant int

const Ghost Variant = 1

type Size int

const Small Size = 1

type ButtonOptions struct {
	Variant Variant
	Size    Size
}

func Button(c *ui.Context, label string, options ...ButtonOptions) ui.Element {
	e := ui.Button(c, label).Height(36).Padding(0, 12).Radius(c.Theme().Radius * 2).FontSize(c.Theme().FontSize).FontWeight(500)
	if len(options) > 0 && options[0].Variant == Ghost {
		e.Background(ui.Transparent).Border(0, ui.Transparent)
	}
	if len(options) > 0 && options[0].Size == Small {
		e.Height(32)
	}
	return e
}

type InputOptions struct {
	Placeholder        string
	Disabled, ReadOnly bool
}

func Input(c *ui.Context, value *string, options ...InputOptions) ui.Element {
	e := ui.Input(c, value).Height(36).Padding(4, 12).Radius(c.Theme().Radius*2).FontSize(c.Theme().FontSize).Background(c.Theme().Border.Alpha(.3)).Border(1, c.Theme().Border)
	if len(options) > 0 {
		o := options[0]
		e.Placeholder(o.Placeholder).Disabled(o.Disabled).ReadOnly(o.ReadOnly)
	}
	return e
}
func Checkbox(c *ui.Context, value *bool, label string) ui.Element {
	return CheckboxAction(c, *value, label, func(v bool) { *value = v })
}
func CheckboxAction(c *ui.Context, checked bool, label string, change func(bool)) ui.Element {
	return ui.Native(c, func(id string) *native.Element {
		return native.Checkbox(id, label, checked, func(v bool) { change(v); c.MarkChanged(id) })
	})
}
func Select(c *ui.Context, value *string, values []string) ui.Element {
	state := c.Persistent("select", func() any { return &native.SelectState{} }).(*native.SelectState)
	state.Value = *value
	options := make([]native.Option, len(values))
	for i, v := range values {
		options[i] = native.Option{ID: v, Label: v}
	}
	return ui.Native(c, func(id string) *native.Element {
		return native.Select(id, "选择", state, options, func(v string) { *value = v; c.MarkChanged(id) }).WithSurfacePainter(formControlPaint(c), true)
	})
}
func Field(c *ui.Context, label string, children func()) ui.Element {
	return ui.Composite(c, func(id string, kids []*native.Element) *native.Element {
		return native.Column(id, append([]*native.Element{native.Text(id+"/label", label).FontSize(float64(c.Theme().FontSize)).FontWeight(500)}, kids...)...).Gap(6)
	}, children).Gap(8)
}
func Dialog(c *ui.Context, open *bool, title string, children func()) ui.Element {
	return ui.Composite(c, func(id string, kids []*native.Element) *native.Element {
		close := native.IconButton(id+"/close", "Close dialog", closeIcon, func() { *open = false }).Variant(native.Ghost).Width(32).Height(32)
		header := native.Row(id+"/header", native.Text(id+"/title", title).FontSize(float64(c.Theme().FontSize)*16/14).FontWeight(500).Grow(1), close)
		return native.Modal(id, title, *open, func() { *open = false }, append([]*native.Element{header}, kids...)...).Backdrop(ui.Color{A: 204}.NRGBA())
	}, children).Width(min(448, max(0, func() float32 { w, _ := c.Size(); return w - 32 }()))).Padding(24).Gap(24).Radius(c.Theme().Radius*2).Background(c.Theme().Surface).Border(1, c.Theme().Border)
}

func Spinner(c *ui.Context) ui.Element {
	return ui.Native(c, func(id string) *native.Element { return native.Spinner(id, "正在处理") })
}

const MessageUser = "user"
const MessageAssistant = "assistant"

type AIMessageOptions struct{ Streaming bool }

type messageCopy struct {
	at time.Time
	ok bool
}

func AIMessage(c *ui.Context, role, text string, options ...AIMessageOptions) ui.Element {
	state := c.Persistent("markdown", func() any { return &md.State{} }).(*md.State)
	copied := c.Persistent("copy-state", func() any { return &messageCopy{} }).(*messageCopy)
	streaming := len(options) > 0 && options[0].Streaming
	return ui.Native(c, func(id string) *native.Element {
		size := float64(c.Theme().FontSize)
		var body *native.Element
		if role == MessageUser {
			prose := native.RichText(id+"/text", []native.TextSpan{{Text: text}}, native.RichTextOptions{Size: size, LineHeight: 1.6})
			bubble := native.Column(id+"/bubble", prose).Padding(12).BoxLayout(native.BoxLayout{PaddingSet: true, PaddingTop: 12, PaddingBottom: 12, PaddingLeft: 14, PaddingRight: 14}).PaintSurface(func(p *native.Painter, r native.Rect) {
				p.Fill(r, c.Theme().SurfaceHover.NRGBA(), float64(c.Theme().Radius)*22/16)
			})
			body = native.Row(id+"/row", native.Column(id+"/space").Grow(1), bubble.Grow(4))
		} else {
			var err error
			body, err = state.View(id+"/body", text, md.Options{CopyIcon: copyIcon, FontSize: size, LineHeight: 1.6, BlockSpacing: size, OnLink: func(destination string) { _ = c.OpenURL(destination) }, OnCopyCode: func(code string) { c.WriteClipboard(code) }})
			if err != nil {
				body = native.Text(id+"/error", err.Error()).Wrap(true)
			}
		}
		label := "Copy"
		icon := copyIcon
		if !copied.at.IsZero() && c.Now().Sub(copied.at) < 2*time.Second {
			label = "Copied"
			if !copied.ok {
				label = "Copy failed"
			}
			icon = checkIcon
			c.After(2*time.Second - c.Now().Sub(copied.at))
		}
		copy := native.IconButton(id+"/copy", label, icon, func() { copied.ok = c.WriteClipboard(text); copied.at = c.Now() }).Variant(native.Ghost).Width(28).Height(28).CornerRadius(float64(c.Theme().Radius) * 6 / 16).Disabled(streaming || text == "")
		actions := []*native.Element{copy, native.Tooltip(id+"/copy-tip", id+"/copy", label)}
		if role == MessageUser {
			actions = append([]*native.Element{native.Column(id + "/actions-space").Grow(1)}, actions...)
		}
		parts := []*native.Element{body}
		if streaming {
			parts = append(parts, native.Text(id+"/streaming", "Responding…").FontSize(size*12/14).Muted(true))
		}
		parts = append(parts, native.Row(id+"/actions", actions...).Gap(2))
		return native.Column(id, parts...)
	}).FillWidth().Gap(10)
}

type disclosure struct {
	state    native.DisclosureState
	exported bool
	ready    bool
}

func Reasoning(c *ui.Context, text string, running bool, duration time.Duration, open *bool) ui.Element {
	s := c.Persistent("reasoning", func() any { return &disclosure{} }).(*disclosure)
	if !s.ready || *open != s.exported {
		s.state.Open = *open
	} else {
		*open = s.state.Open
	}
	s.ready, s.exported = true, *open
	return ui.Native(c, func(id string) *native.Element { return native.Reasoning(id, text, running, duration, &s.state) })
}

type ModelOption = native.ModelOption
type PromptAttachment = native.PromptAttachment
type PromptSubmission = native.PromptSubmission
type PromptStatus = native.PromptStatus

const PromptReady = native.PromptReady
const PromptStreaming = native.PromptStreaming

type PromptInputState struct {
	Text, Model, Effort string
	Attachments         []PromptAttachment
}
type PromptInputOptions struct {
	Placeholder         string
	Models              []ModelOption
	Status              PromptStatus
	InputRef            *ui.Handle
	HideAttach          bool
	QueueWhileStreaming bool
	OnRemove            func(PromptAttachment)
	OnModelChange       func(string, string)
	OnSubmit            func(PromptSubmission)
	OnStop              func()
	Tools               func()
}
type promptState struct {
	attachmentScroll native.ScrollState
	buffer           *native.TextBuffer
	model            native.ModelSelectorState
	exported         string
}

func PromptInput(c *ui.Context, value *PromptInputState, o PromptInputOptions) ui.Element {
	s := c.Persistent("prompt", func() any { return &promptState{buffer: native.NewTextBuffer(value.Text), exported: value.Text} }).(*promptState)
	if value.Text != s.exported {
		s.buffer.Set(value.Text)
	} else {
		value.Text = s.buffer.String()
	}
	s.exported = value.Text
	s.model.Model, s.model.Effort = value.Model, value.Effort
	return ui.Composite(c, func(id string, tools []*native.Element) *native.Element {
		busy := o.Status == PromptStreaming
		submit := func() {
			if (busy && !o.QueueWhileStreaming) || o.OnSubmit == nil || s.buffer.Composition() != "" || (strings.TrimSpace(s.buffer.String()) == "" && len(value.Attachments) == 0) {
				return
			}
			o.OnSubmit(PromptSubmission{Text: s.buffer.String(), Model: s.model.Model, Effort: s.model.Effort, Attachments: append([]PromptAttachment(nil), value.Attachments...)})
			s.buffer.Set(value.Text)
			s.exported = value.Text
		}
		var children []*native.Element
		var attachments []*native.Element
		for _, attachment := range value.Attachments {
			a := attachment
			attachments = append(attachments, native.Row(id+"/attachment/"+a.ID,
				native.Text(id+"/attachment/"+a.ID+"/label", a.Name+" · "+a.Description).Grow(1).BoxLayout(native.BoxLayout{FlexBasisZero: true}).MaxLines(1),
				native.Button(id+"/attachment/"+a.ID+"/remove", "×", func() {
					if o.OnRemove != nil {
						o.OnRemove(a)
					}
				}).Width(24).Height(24).Variant(native.Ghost).Label("Remove attachment "+a.Name).Disabled(busy && !o.QueueWhileStreaming),
			).Height(28).Gap(6))
		}
		if len(attachments) > 0 {
			children = append(children, native.ScrollArea(id+"/attachments", &s.attachmentScroll, native.Column(id+"/attachment-list", attachments...)).Height(float64(min(3, len(attachments))*28)))
		}
		input := native.Textarea(id+"/text", "Prompt text", s.buffer).Placeholder(o.Placeholder).Height(56).Padding(2).InputTextInset(2).FontSize(float64(c.Theme().FontSize)).Disabled(busy && !o.QueueWhileStreaming).WithSurfacePainter(func(*native.Painter, native.SurfaceAppearance) bool { return true }, false).OnKey(func(ev native.KeyEvent) bool {
			if ev.Key == "Enter" && !ev.Shift && !ev.Command && !ev.Up && !ev.Repeat && s.buffer.Composition() == "" {
				submit()
				return true
			}
			return false
		})
		if o.InputRef != nil {
			o.InputRef.Bind(c, id+"/text")
		}
		children = append(children, input)
		actions := append([]*native.Element(nil), tools...)
		actions = append(actions, native.Column(id+"/space").Grow(1))
		if len(o.Models) > 0 {
			actions = append(actions, native.ModelSelector(id+"/model", &s.model, o.Models, o.OnModelChange, native.ModelSelectorOptions{Compact: true, FontSize: float64(c.Theme().FontSize)}).WithSurfacePainter(modelControlPaint(c), true).Disabled(busy))
		}
		if busy {
			if o.QueueWhileStreaming {
				actions = append(actions, native.IconButton(id+"/queue", "加入任务队列", sendIcon, submit).Width(32).Height(32).Variant(native.Ghost).Disabled(strings.TrimSpace(s.buffer.String()) == ""), native.Tooltip(id+"/queue-tip", id+"/queue", "加入队列，当前任务结束后处理"))
			}
			actions = append(actions, native.IconButton(id+"/stop", "Stop response", stopIcon, o.OnStop).Width(32).Height(32).Variant(native.Ghost).TextColor(c.Theme().Background.NRGBA()).WithSurfacePainter(sendControlPaint(c), false), native.Tooltip(id+"/stop-tip", id+"/stop", "停止生成"))
		} else {
			actions = append(actions, native.IconButton(id+"/send", "Send message", sendIcon, submit).Width(32).Height(32).Variant(native.Ghost).TextColor(c.Theme().Background.NRGBA()).WithSurfacePainter(sendControlPaint(c), false).Disabled(strings.TrimSpace(s.buffer.String()) == "" && len(value.Attachments) == 0), native.Tooltip(id+"/send-tip", id+"/send", "发送消息"))
		}
		children = append(children, native.Row(id+"/actions", actions...).Gap(8))
		return native.Column(id, children...)
	}, o.Tools).Padding(12).Gap(12).Radius(c.Theme().Radius * 20 / 16).Background(c.Theme().SurfaceHover)
}

var sendIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="24" height="24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M12 20V4M5 11l7-7 7 7"/></svg>`))
var stopIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="24" height="24" fill="none" stroke="currentColor" stroke-width="1.5"><rect x="6" y="6" width="12" height="12" rx="2"/></svg>`))

func formControlPaint(c *ui.Context) native.SurfacePainter {
	return func(p *native.Painter, a native.SurfaceAppearance) bool {
		if a.Part != native.SurfaceBody || a.Kind != native.ButtonKind || a.Variant != native.Outline {
			return false
		}
		radius := float64(c.Theme().Radius) * 2
		fill := c.Theme().Border.Alpha(.3)
		if a.Hovered || a.Pressed {
			fill = c.Theme().SurfaceHover
		}
		p.Fill(a.Bounds, fill.NRGBA(), radius)
		p.Stroke(a.Bounds, c.Theme().Border.NRGBA(), radius, 1)
		return true
	}
}

var copyIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="24" height="24" fill="none" stroke="currentColor" stroke-width="1.5"><rect x="8" y="8" width="12" height="12" rx="2"/><path d="M16 8V5a2 2 0 0 0-2-2H5a2 2 0 0 0-2 2v9a2 2 0 0 0 2 2h3"/></svg>`))
var checkIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="24" height="24" fill="none" stroke="currentColor" stroke-width="1.5"><path d="m5 12 4 4L19 6"/></svg>`))
var closeIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="24" height="24" fill="none" stroke="currentColor" stroke-width="1.5"><path d="m6 6 12 12M6 18 18 6"/></svg>`))

func modelControlPaint(c *ui.Context) native.SurfacePainter {
	return func(p *native.Painter, a native.SurfaceAppearance) bool {
		if a.Kind != native.ButtonKind || a.Variant != native.Outline {
			return false
		}
		p.Fill(a.Bounds, c.Theme().Background.NRGBA(), 16)
		p.Stroke(a.Bounds, c.Theme().Border.NRGBA(), 16, 1)
		return true
	}
}
func sendControlPaint(c *ui.Context) native.SurfacePainter {
	return func(p *native.Painter, a native.SurfaceAppearance) bool {
		fill := c.Theme().TextMuted
		if a.Disabled {
			fill = fill.Alpha(.5)
		}
		p.Fill(a.Bounds, fill.NRGBA(), 16)
		return true
	}
}
