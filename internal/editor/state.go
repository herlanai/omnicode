package editor

import (
	"math"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	native "github.com/herlanai/omnigo/omniui/baseui"
	"omnicode/internal/ui"
)

type Selection struct{ Anchor, Head int }

func (s Selection) Start() int { return min(s.Anchor, s.Head) }
func (s Selection) End() int   { return max(s.Anchor, s.Head) }

type CursorShape uint8

const (
	CursorBar CursorShape = iota
	CursorBlock
)

type TokenKind uint8

const (
	TokenKeyword TokenKind = iota
	TokenOperator
	TokenString
	TokenFunction
	TokenType
	TokenNumber
	TokenComment
	TokenConstant
)

type TokenStyle struct{ Color ui.Color }
type Theme struct {
	Background, Text, LineNumber, ActiveLineNumber                     ui.Color
	Selection, InactiveSelection, Cursor, MatchingBracket, IndentGuide ui.Color
	ActiveLine                                                         ui.Color
	Added, Deleted                                                     ui.Color
	Tokens                                                             [16]TokenStyle
}

func DefaultTheme(t *ui.Theme) *Theme {
	out := &Theme{Background: t.Background, Text: t.Text, LineNumber: t.TextMuted.Alpha(.75), ActiveLineNumber: t.Text, Selection: t.Selection, InactiveSelection: t.Selection.Alpha(.55), Cursor: t.Accent, MatchingBracket: t.Text.Alpha(.35), IndentGuide: t.Border.Alpha(.55), ActiveLine: t.Surface, Added: ui.Color{R: 50, G: 180, B: 100, A: 255}, Deleted: t.Danger}
	for i := range out.Tokens {
		out.Tokens[i].Color = t.Text
	}
	out.Tokens[TokenConstant].Color = ui.Hex("#0550ae")
	if t.Dark {
		out.Tokens[TokenConstant].Color = ui.Hex("#79c0ff")
	}
	return out
}

type CompletionKind uint8

const (
	CompletionText CompletionKind = iota
	CompletionMethod
	CompletionFunction
	CompletionField
	CompletionVariable
	CompletionType
	CompletionModule
	CompletionKeyword
	CompletionConstant
)

type Completion struct {
	Label, Detail, Insert, Documentation, FilterText string
	Kind                                             CompletionKind
}
type CompletionRequest struct {
	Offset int
	Prefix string
}
type HoverRequest struct{ Offset int }
type Severity uint8
type Diagnostic struct {
	Start, End      int
	Severity        Severity
	Message, Source string
}
type Command uint8

const (
	Cancel Command = iota
	Undo
	Redo
	Find
	FindNext
	FindPrevious
	Delete
	NewlineAbove
	NewlineBelow
)

type State struct {
	Annotations                       []string
	AnnotationWidth                   float64
	ToggleAnnotations                 func()
	AnnotationMenu                    func(*ui.Context, *ui.Menu, int)
	annotationTarget                  int
	annotationHits                    []annotationHit
	gutterMenu                        bool
	annotationRows                    annotationLayout
	Buffer                            *Buffer
	Font                              ui.Font
	LineHeight                        float32
	Label                             string
	Theme                             *Theme
	ReadOnly, SoftWrap, NoInputMethod bool
	CursorShape                       CursorShape
	ContextMenu                       func(*ui.Menu)
	OnInput                           func(ui.InputEvent) bool
	OnCompletion                      func(CompletionRequest)
	OnHover                           func(HoverRequest)
	OnDefinition                      func(int)
	native                            native.CodeEditorState
	selections                        []Selection
	selectionAnchor, selectionHead    int
	completion                        native.CompletionState
	completions                       []Completion
	completionIndex                   int
	completionVersion                 uint64
	completionStart                   int
	hover                             string
	diagnosticHover                   string
	diagnosticHoverOffset             int
	hoverScroll                       native.ScrollState
	hoverStart, hoverEnd              int
	diagnostics                       []Diagnostic
	diagnosticVersion                 uint64
	focusFind                         bool
	viewID                            string
	hoverRequested                    bool
	lastHoverOffset                   int
}

func (st *State) ensure() {
	if st.Buffer == nil {
		st.Buffer = NewBuffer("")
	}
	st.native.Text = st.Buffer.Native()
}
func (st *State) Selection() Selection {
	st.ensure()
	a, h := st.native.Text.Selection()
	return Selection{st.Buffer.byteOffset(a), st.Buffer.byteOffset(h)}
}
func (st *State) Selections() []Selection {
	current := st.Selection()
	if current.Anchor != st.selectionAnchor || current.Head != st.selectionHead {
		st.selections = nil
	}
	if len(st.selections) > 0 {
		return append([]Selection(nil), st.selections...)
	}
	return []Selection{current}
}
func (st *State) Select(start, end int) { st.SetSelections(Selection{start, end}) }
func (st *State) SetSelections(selections ...Selection) {
	st.ensure()
	if len(selections) == 0 {
		return
	}
	st.selections = append(st.selections[:0], selections...)
	for i, s := range st.selections {
		st.selections[i] = Selection{st.Buffer.byteOffset(st.Buffer.runeOffset(s.Anchor)), st.Buffer.byteOffset(st.Buffer.runeOffset(s.Head))}
	}
	s := st.selections[len(st.selections)-1]
	st.native.Text.Select(st.Buffer.runeOffset(s.Anchor), st.Buffer.runeOffset(s.Head))
	st.selectionAnchor, st.selectionHead = s.Anchor, s.Head
}
func (st *State) Cursor() int         { return st.Selection().Head }
func (st *State) CursorPos() Position { return st.Buffer.Pos(st.Cursor()) }
func (st *State) SelectedText() string {
	s := st.Selection()
	return st.Buffer.Slice(s.Start(), s.End())
}
func (st *State) Insert(value string) {
	st.ensure()
	if st.ReadOnly {
		return
	}
	selections := st.Selections()
	if len(selections) == 1 {
		st.native.Text.Replace(value)
		st.Buffer.sync()
		st.selections = nil
		return
	}
	sort.SliceStable(selections, func(i, j int) bool { return selections[i].Start() < selections[j].Start() })
	var out strings.Builder
	var next []Selection
	at := 0
	for _, s := range selections {
		if s.Start() < at {
			continue
		}
		out.WriteString(st.Buffer.Slice(at, s.Start()))
		out.WriteString(value)
		pos := out.Len()
		next = append(next, Selection{pos, pos})
		at = s.End()
	}
	out.WriteString(st.Buffer.Slice(at, st.Buffer.Len()))
	st.native.Text.ReplaceRange(0, utf8.RuneCountInString(st.Buffer.String()), out.String())
	st.Buffer.sync()
	st.SetSelections(next...)
}
func (st *State) ScrollTo(line int) {
	st.ensure()
	st.native.Scroll.Y = max(0, float64(line)*st.lineHeight())
}
func (st *State) ScrollY() float64         { st.ensure(); return st.native.Scroll.Y }
func (st *State) SetScrollY(value float64) { st.ensure(); st.native.Scroll.Y = max(0, value) }
func (st *State) lineHeight() float64 {
	size := st.Font.Size
	if size <= 0 {
		size = 13
	}
	h := st.LineHeight
	if h <= 0 {
		h = 1.5
	}
	return math.Round(float64(size * h))
}
func (st *State) LineTop(line int) float64 { return float64(line)*st.lineHeight() + 10 - st.ScrollY() }
func (st *State) Find(query string) {
	st.ensure()
	st.native.Find.Open = true
	if st.native.Find.Query == nil {
		st.native.Find.Query = native.NewTextBuffer(query)
	} else {
		st.native.Find.Query.Set(query)
	}
}
func (st *State) FindMatches() (int, int) {
	st.ensure()
	if st.native.Find.Query == nil {
		return 0, 0
	}
	q := st.native.Find.Query.String()
	if q == "" {
		return 0, 0
	}
	return strings.Count(st.Buffer.String(), q), strings.Count(st.Buffer.Slice(0, st.Selection().Start()), q)
}
func (st *State) Run(command Command) {
	st.ensure()
	switch command {
	case Cancel:
		st.completions = nil
		st.hover = ""
		st.native.Find.Open = false
		st.native.Text.CancelComposition()
	case Undo:
		if !st.ReadOnly {
			st.Buffer.Undo()
			st.selections = nil
		}
	case Redo:
		if !st.ReadOnly {
			st.Buffer.Redo()
			st.selections = nil
		}
	case Find:
		st.native.Find.Open = true
		st.focusFind = true
	case FindNext, FindPrevious:
		if st.native.Find.Query != nil {
			st.native.FindNext(st.native.Find.Query.String(), command == FindPrevious)
			st.selections = nil
			st.ScrollTo(st.CursorPos().Line)
		}
	case Delete:
		if st.ReadOnly {
			return
		}
		s := st.Selection()
		if s.Start() == s.End() {
			_, n := utf8.DecodeRuneInString(st.Buffer.Slice(s.Head, st.Buffer.Len()))
			if n > 0 {
				st.Select(s.Head, s.Head+n)
			}
		}
		st.Insert("")
	case NewlineAbove, NewlineBelow:
		if st.ReadOnly {
			return
		}
		line := st.CursorPos().Line
		s := st.Buffer.Snapshot()
		start := s.LineStart(line)
		end := s.LineEnd(line)
		indentEnd := start
		for indentEnd < end && (s.source[indentEnd] == ' ' || s.source[indentEnd] == '\t') {
			indentEnd++
		}
		indent := s.Slice(start, indentEnd)
		if command == NewlineAbove {
			st.Select(start, start)
			st.Insert(indent + "\n")
			st.Select(start+len(indent), start+len(indent))
		} else {
			st.Select(end, end)
			st.Insert("\n" + indent)
		}
	}
}
func (st *State) ShowCompletions(start int, items []Completion) {
	st.ensure()
	st.completions = append([]Completion(nil), items...)
	st.completionIndex = 0
	st.completionVersion = st.Buffer.Version()
	st.completionStart = start
	st.completion.Begin(st.native.Text, st.Buffer.runeOffset(start), st.Buffer.runeOffset(st.Cursor()))
}
func (st *State) applyCompletion(index int) bool {
	if st.ReadOnly || index < 0 || index >= len(st.completions) || st.completionVersion != st.Buffer.Version() {
		st.completions = nil
		return false
	}
	item := st.completions[index]
	insert := item.Insert
	if insert == "" {
		insert = item.Label
	}
	ok := st.completion.Apply(st.native.Text, native.CompletionItem{ID: item.Label, Label: item.Label, InsertText: insert})
	st.completions = nil
	st.selections = nil
	st.Buffer.sync()
	return ok
}
func (st *State) ShowHover(start, end int, text string, _ any) {
	st.hoverStart, st.hoverEnd, st.hover = start, end, text
}
func (st *State) SetDiagnostics(version uint64, items []Diagnostic) {
	if st.Buffer.Version() != version {
		return
	}
	st.diagnosticVersion = version
	st.diagnostics = append([]Diagnostic(nil), items...)
}
func (st *State) requestCompletion() {
	if st.OnCompletion == nil || st.ReadOnly {
		return
	}
	offset := st.Cursor()
	text := st.Buffer.Slice(0, offset)
	start := len(text)
	for start > 0 {
		r, n := utf8.DecodeLastRuneInString(text[:start])
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
			break
		}
		start -= n
	}
	st.OnCompletion(CompletionRequest{Offset: offset, Prefix: text[start:]})
}

// ReplaceAll applies one atomic edit so undo restores every occurrence together.
func (st *State) ReplaceAll(query, replacement string) int {
	st.ensure()
	if st.ReadOnly || query == "" {
		return 0
	}
	text := st.Buffer.String()
	count := strings.Count(text, query)
	if count > 0 {
		st.Buffer.Set(strings.ReplaceAll(text, query, replacement))
		st.selections = nil
	}
	return count
}
func (st *State) selectNextOccurrence() {
	selections := st.Selections()
	last := selections[len(selections)-1]
	query := st.Buffer.Slice(last.Start(), last.End())
	if query == "" {
		source := st.Buffer.String()
		a, z := last.Head, last.Head
		for a > 0 {
			r, n := utf8.DecodeLastRuneInString(source[:a])
			if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
				break
			}
			a -= n
		}
		for z < len(source) {
			r, n := utf8.DecodeRuneInString(source[z:])
			if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
				break
			}
			z += n
		}
		st.Select(a, z)
		return
	}
	source := st.Buffer.String()
	at := strings.Index(source[last.End():], query)
	if at >= 0 {
		at += last.End()
	} else {
		at = strings.Index(source[:last.Start()], query)
	}
	if at < 0 {
		return
	}
	for _, sel := range selections {
		if sel.Start() == at {
			return
		}
	}
	st.SetSelections(append(selections, Selection{at, at + len(query)})...)
}
func (st *State) input(ev ui.InputEvent) bool {
	st.ensure()
	if st.native.Text.Composition() != "" {
		if ev.Kind == ui.InputKeyDown {
			if strings.EqualFold(string(ev.Key), "escape") {
				st.native.Text.CancelComposition()
			}
			return true
		}
		return false
	}
	if ev.Kind == ui.InputText || ev.Kind == ui.InputKeyDown {
		st.hover = ""
		st.diagnosticHover = ""
	}
	if st.OnInput != nil && st.OnInput(ev) {
		st.Buffer.sync()
		return true
	}
	if ev.Kind == ui.InputText {
		if st.ReadOnly || st.NoInputMethod {
			return true
		}
		st.Insert(ev.Text)
		st.requestCompletion()
		return true
	}
	if ev.Kind != ui.InputKeyDown {
		return false
	}
	key := strings.ToLower(string(ev.Key))
	if key == "f12" && st.OnDefinition != nil {
		st.OnDefinition(st.Cursor())
		return true
	}
	if ev.Mods&ui.Cmd != 0 && key == "/" {
		st.toggleComment()
		return true
	}
	if ev.Mods&(ui.Cmd|ui.Shift) == ui.Cmd|ui.Shift && key == "l" {
		st.selectAllOccurrences()
		return true
	}
	if st.completionVersion != st.Buffer.Version() {
		st.completions = nil
	}
	if ev.Mods&ui.Cmd != 0 && key == "d" {
		st.selectNextOccurrence()
		return true
	}
	if len(st.Selections()) > 1 && ev.Mods == 0 {
		switch key {
		case "backspace", "delete":
			selections := st.Selections()
			source := st.Buffer.String()
			for i, sel := range selections {
				if sel.Start() == sel.End() {
					if key == "backspace" && sel.Head > 0 {
						_, n := utf8.DecodeLastRuneInString(source[:sel.Head])
						selections[i].Anchor -= n
					} else if key == "delete" && sel.Head < len(source) {
						_, n := utf8.DecodeRuneInString(source[sel.Head:])
						selections[i].Head += n
					}
				}
			}
			st.SetSelections(selections...)
			st.Insert("")
			return true
		case "enter":
			st.Insert("\n")
			return true
		case "tab":
			st.Insert("    ")
			return true
		}
	}

	if key == "escape" {
		st.Run(Cancel)
		return true
	}
	if key == "f12" && st.OnDefinition != nil {
		st.OnDefinition(st.Cursor())
		return true
	}
	if (ev.Mods&ui.Ctrl != 0) && key == "space" {
		st.requestCompletion()
		return true
	}
	if len(st.completions) > 0 {
		switch key {
		case "enter", "tab":
			return st.applyCompletion(st.completionIndex)
		case "down":
			st.completionIndex = (st.completionIndex + 1) % len(st.completions)
			return true
		case "up":
			st.completionIndex = (st.completionIndex + len(st.completions) - 1) % len(st.completions)
			return true
		}
	}
	if ev.Mods&ui.Cmd != 0 {
		switch key {
		case "z":
			if ev.Mods&ui.Shift != 0 {
				st.Run(Redo)
			} else {
				st.Run(Undo)
			}
			return true
		case "f":
			st.Run(Find)
			return true
		}
	}
	return false
}
