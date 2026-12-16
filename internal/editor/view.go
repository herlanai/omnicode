package editor

import (
	"fmt"
	native "github.com/herlanai/omnigo/omniui/baseui"
	"omnicode/internal/ui"
	"strings"
	"unicode/utf8"
)

// HoverTipsEnabled temporarily disables editor hover popups. Keep the request
// and rendering implementation below so they can be restored with one switch.
const HoverTipsEnabled = false

// Prepare builds syntax, folding and font metrics caches on a newly loaded,
// exclusively owned document. No surface or window is mounted on the worker.
func (st *State) Prepare() {
	st.ensure()
	native.CodeEditor("prepare", &st.native, st.editorOptions(280))
}

func (st *State) editorOptions(editorHeight float64) native.CodeEditorOptions {
	language := "text"
	if l := st.Buffer.Language(); l != nil {
		language = l.ID
	}
	options := native.CodeEditorOptions{HideStatus: true, Height: editorHeight, Language: language, Label: st.Label, FontSize: float64(st.Font.Size), FontFamily: st.Font.Family, LineHeight: float64(st.LineHeight), SoftWrap: st.SoftWrap, ReadOnly: st.ReadOnly, NoInputMethod: st.NoInputMethod, CursorBlock: st.CursorShape == CursorBlock, OnChange: func(string) { st.Buffer.sync(); st.requestCompletion() }}
	if options.FontFamily == "" || options.FontFamily == "monospace" {
		options.FontFamily = "system-monospace"
	}
	if options.FontSize <= 0 {
		options.FontSize = 13
	}
	if options.LineHeight <= 0 {
		options.LineHeight = 1.5
	}
	return options
}

func View(c *ui.Context, st *State) ui.Element {
	st.ensure()
	element := ui.Native(c, func(id string) *native.Element {
		st.viewID = id
		if st.focusFind {
			var handle ui.Handle
			handle.Bind(c, id+"/search/query")
			handle.Focus()
			st.focusFind = false
		}
		c.RegisterInput(id+"/code/input", func(ev ui.InputEvent) bool {
			if ev.Kind == ui.InputKeyDown && ev.Key == "F10" {
				st.gutterMenu = false
			}
			if ev.Kind == ui.InputPointerDown {
				st.gutterMenu = false
				if st.ToggleAnnotations != nil {
					if r, ok := c.Runtime().Surface.Bounds(id + "/code/input"); ok && float64(ev.X) < r.X+st.gutterWidth()-20 {
						st.annotationTarget = -1
						return st.openGutter(c, ev)
					}
				}
				st.completions = nil
				st.hover = ""
				st.diagnosticHover = ""
			}
			// NativeTextIndex computes IME geometry for the whole document.
			// Plain pointer events already have native hit testing.
			if HoverTipsEnabled && ev.Kind == ui.InputPointerMove || ev.Kind == ui.InputPointerDown && (ev.Mods&ui.Alt != 0 || ev.Mods&ui.Cmd != 0 && st.OnDefinition != nil) {
				surface := c.Runtime().Surface
				if surface != nil && surface.Focused() == id+"/code/input" {
					if location, ok := surface.NativeTextIndex(float64(ev.X), float64(ev.Y)); ok {
						offset := st.Buffer.Snapshot().document.FromUTF16(location)
						if ev.Kind == ui.InputPointerDown && ev.Mods&ui.Alt != 0 {
							st.SetSelections(append(st.Selections(), Selection{offset, offset})...)
							return true
						}
						if ev.Kind == ui.InputPointerDown && ev.Mods&ui.Cmd != 0 && st.OnDefinition != nil {
							st.OnDefinition(offset)
							return true
						}
						if HoverTipsEnabled && ev.Kind == ui.InputPointerMove {
							st.diagnosticHover = ""
							if st.hover != "" && (offset < st.hoverStart || offset > st.hoverEnd) {
								st.hover = ""
							}
							if st.diagnosticVersion == st.Buffer.Version() {
								for _, d := range st.diagnostics {
									if offset >= d.Start && offset <= d.End {
										st.diagnosticHover = d.Message
										st.diagnosticHoverOffset = d.Start
										break
									}
								}
							}
						}
						if HoverTipsEnabled && ev.Kind == ui.InputPointerMove && st.OnHover != nil && (!st.hoverRequested || offset != st.lastHoverOffset) {
							st.hoverRequested = true
							st.lastHoverOffset = offset
							st.OnHover(HoverRequest{Offset: offset})
						}
					}
				}
			}
			return st.input(ev)
		})
		width, height := c.Size()
		editorHeight := max(120, float64(height)-80)
		if surface := c.Runtime().Surface; surface != nil {
			if r, ok := surface.Bounds(id); ok && r.H > 0 {
				editorHeight = max(60, r.H)
				width = float32(r.W)
			}
		}
		var children []*native.Element
		if st.find.Open {
			bar, barHeight := st.searchBar(c, id, float64(width))
			children = append(children, bar)
			editorHeight = max(1, editorHeight-barHeight)
		}
		options := st.editorOptions(editorHeight)
		selections := st.Selections()
		if len(selections) > 1 {
			for _, selection := range selections[:len(selections)-1] {
				options.Selections = append(options.Selections, native.CodeSelection{Anchor: st.Buffer.runeOffset(selection.Anchor), Caret: st.Buffer.runeOffset(selection.Head)})
			}
		}
		options.OnTextInput = func(text string) bool { return st.input(ui.InputEvent{Kind: ui.InputText, Text: text}) }
		if st.Theme != nil {
			options.ActiveLine = st.Theme.ActiveLine.NRGBA()
			options.Appearance = &native.CodeEditorAppearance{Background: st.Theme.Background.NRGBA(), Text: st.Theme.Text.NRGBA(), LineNumber: st.Theme.LineNumber.NRGBA(), ActiveLineNumber: st.Theme.ActiveLineNumber.NRGBA(), Selection: st.Theme.Selection.NRGBA(), InactiveSelection: st.Theme.InactiveSelection.NRGBA(), Cursor: st.Theme.Cursor.NRGBA(), MatchingBracket: st.Theme.MatchingBracket.NRGBA(), IndentGuide: st.Theme.IndentGuide.NRGBA(), GutterWidth: st.gutterWidth()}
			for i, token := range []TokenKind{TokenKeyword, TokenString, TokenComment, TokenNumber, TokenType, TokenFunction, TokenOperator, TokenConstant} {
				options.TokenColors[i] = st.Theme.Tokens[token].Color.NRGBA()
			}
		}
		if st.diagnosticVersion == st.Buffer.Version() {
			for _, d := range st.diagnostics {
				options.Diagnostics = append(options.Diagnostics, native.CodeDiagnostic{Start: st.Buffer.runeOffset(d.Start), End: st.Buffer.runeOffset(d.End), Severity: int(d.Severity), Message: d.Message})
			}
		}
		popupPoint := func(offset int) native.Rect {
			point := native.Rect{X: 62, Y: st.LineTop(st.Buffer.Pos(offset).Line), H: st.lineHeight()}
			if surface := c.Runtime().Surface; surface != nil {
				inputID := id + "/code/input"
				if bounds, ok := surface.Bounds(inputID); ok {
					location := st.Buffer.Snapshot().document.UTF16(offset)
					if caret, ok := surface.TextInsertionRect(inputID, location); ok {
						point = caret
						point.X -= bounds.X
						point.Y -= bounds.Y
					}
				}
			}
			return point
		}
		body := native.CodeEditor(id+"/code", &st.native, options)
		if st.Annotations != nil {
			body = st.annotated(c, id, body, options)
		}
		children = append(children, body)
		if len(st.completions) > 0 && st.completionVersion == st.Buffer.Version() && st.native.Text.Composition() == "" {
			st.completion.Select(fmt.Sprint(st.completionIndex))
			items := make([]native.CompletionItem, len(st.completions))
			for i, item := range st.completions {
				insert := item.Insert
				if insert == "" {
					insert = item.Label
				}
				items[i] = native.CompletionItem{ID: fmt.Sprint(i), Label: item.Label, Detail: item.Detail, InsertText: insert}
			}
			children = append(children, native.CompletionPopup(id+"/completion", id+"/code/input", popupPoint(st.Cursor()), &st.completion, st.native.Text, items, func(native.CompletionItem) {
				st.completions = nil
				st.Buffer.sync()
				if surface := c.Runtime().Surface; surface != nil {
					surface.Focus(id + "/code/input")
				}
			}))
		}
		hoverText, hoverOffset := st.hover, st.hoverStart
		if st.diagnosticHover != "" {
			hoverOffset = st.diagnosticHoverOffset
			if hoverText != "" {
				hoverText += "\n\n"
			}
			hoverText += st.diagnosticHover
		}
		if HoverTipsEnabled && hoverText != "" && st.native.Text.Composition() == "" {
			lines := strings.Count(hoverText, "\n") + 1 + utf8.RuneCountInString(hoverText)/48
			content := native.ScrollArea(id+"/hover/scroll", &st.hoverScroll, native.Text(id+"/hover/text", hoverText).Wrap(true).Role("note")).Height(min(200, max(28, float64(lines)*20))).OverlayScrollbars(true).AutoHideScrollbars(true)
			children = append(children, native.EditorPopover(id+"/hover", id+"/code/input", popupPoint(hoverOffset), content).Role("tooltip"))
		}

		return native.Column(id, children...).Gap(0).Grow(1).Label(st.Label)
	}).Label(st.Label).ContextMenu(func(m *ui.Menu) {
		if st.gutterMenu && st.ToggleAnnotations != nil {
			if st.annotationTarget >= 0 && st.Annotations != nil {
				if m.Item("Close Annotations").Chosen() {
					st.ToggleAnnotations()
					return
				}
				if st.AnnotationMenu != nil {
					st.AnnotationMenu(c, m, st.annotationTarget)
				}
				return
			}
			if m.Item("Annotate with Git Blame").Checked(st.Annotations != nil).Chosen() {
				st.ToggleAnnotations()
			}
			return
		}
		st.menu(c, m)
	})
	return element.FocusTarget(element.ID() + "/code/input")
}

type DiffLayout uint8

const (
	DiffSplit DiffLayout = iota
	DiffUnified
)

type DiffState struct {
	Old, New        *Buffer
	Layout          DiffLayout
	ExpandUnchanged bool
	Editable        bool
	Theme           *Theme
	Font            ui.Font
	native          native.DiffState
}

func DiffView(c *ui.Context, st *DiffState) ui.Element {
	if st.Old == nil {
		st.Old = NewBuffer("")
	}
	if st.New == nil {
		st.New = NewBuffer("")
	}
	return ui.Native(c, func(id string) *native.Element {
		st.native.ToolbarIcons = &diffToolbarIcons
		st.native.FontFamily, st.native.FontSize = st.Font.Family, float64(st.Font.Size)
		if st.native.Old != st.Old.String() || st.native.New != st.New.String() {
			st.native.SetText(st.Old.String(), st.New.String())
			st.native.Unified = st.Layout == DiffUnified
		}
		_, height := c.Size()
		if st.Editable {
			return native.DiffView(id, &st.native, max(120, float64(height)-80), func(text string) { st.New.Set(text) })
		}
		return native.DiffReview(id, &st.native, max(120, float64(height)-80))
	})
}
