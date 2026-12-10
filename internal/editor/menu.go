package editor

import (
	"omnicode/internal/ui"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

type menuEdit struct {
	start, end int
	text       string
}

// applyMenuEdits commits a set of non-overlapping byte edits as one undo unit.
func (st *State) applyMenuEdits(edits []menuEdit) {
	if st.ReadOnly || len(edits) == 0 {
		return
	}
	sort.SliceStable(edits, func(i, j int) bool { return edits[i].start < edits[j].start })
	var out strings.Builder
	at := 0
	var selections []Selection
	for _, e := range edits {
		if e.start < at {
			continue
		}
		out.WriteString(st.Buffer.Slice(at, e.start))
		start := out.Len()
		out.WriteString(e.text)
		selections = append(selections, Selection{start, out.Len()})
		at = e.end
	}
	out.WriteString(st.Buffer.Slice(at, st.Buffer.Len()))
	st.native.Text.ReplaceRange(0, utf8.RuneCountInString(st.Buffer.String()), out.String())
	st.Buffer.sync()
	st.SetSelections(selections...)
}

var editorClipboard struct {
	text   string
	pieces []string
	whole  []bool
}

func (st *State) copyMenu(c *ui.Context, cut bool) {
	selections := st.Selections()
	snap := st.Buffer.Snapshot()
	var edits []menuEdit
	var text strings.Builder
	pieces := make([]string, len(selections))
	whole := make([]bool, len(selections))
	for i, s := range selections {
		start, end := s.Start(), s.End()
		whole[i] = start == end
		if whole[i] {
			line := snap.LineOf(start)
			start = snap.LineStart(line)
			end = min(st.Buffer.Len(), snap.LineEnd(line)+1)
		}
		piece := st.Buffer.Slice(start, end)
		if whole[i] && !strings.HasSuffix(piece, "\n") {
			piece += "\n"
		}
		if i > 0 && !whole[i-1] {
			text.WriteByte('\n')
		}
		text.WriteString(piece)
		pieces[i] = piece
		edits = append(edits, menuEdit{start, end, ""})
	}
	if c.WriteClipboard(text.String()) {
		editorClipboard.text = text.String()
		editorClipboard.pieces = pieces
		editorClipboard.whole = whole
		if cut {
			st.applyMenuEdits(edits)
		}
	}
}
func (st *State) pasteMenu(text string) {
	if text == "" || st.ReadOnly {
		return
	}
	sels := st.Selections()
	var edits []menuEdit
	snap := st.Buffer.Snapshot()
	for i, s := range sels {
		piece := text
		whole := false
		if text == editorClipboard.text {
			if len(sels) == len(editorClipboard.pieces) {
				piece = editorClipboard.pieces[i]
				whole = editorClipboard.whole[i]
			} else {
				whole = true
				for _, v := range editorClipboard.whole {
					whole = whole && v
				}
			}
		}
		start, end := s.Start(), s.End()
		if whole && start == end {
			start = snap.LineStart(snap.LineOf(start))
			end = start
		}
		edits = append(edits, menuEdit{start, end, strings.ReplaceAll(piece, "\r\n", "\n")})
	}
	st.applyMenuEdits(edits)
	for i := range st.selections {
		st.selections[i].Anchor = st.selections[i].Head
	}
	st.SetSelections(st.selections...)
}
func (st *State) menu(c *ui.Context, m *ui.Menu) {
	choose := func(label, shortcut string, disabled bool, action func()) {
		if m.Item(label).Shortcut(shortcut).Disabled(disabled).Chosen() {
			action()
		}
	}
	if st.OnDefinition != nil {
		choose("Go to Definition", "F12", false, func() { st.OnDefinition(st.Cursor()) })
		m.Separator()
	}
	choose("Cut", "⌘X", st.ReadOnly, func() { st.copyMenu(c, true) })
	choose("Copy", "⌘C", false, func() { st.copyMenu(c, false) })
	choose("Paste", "⌘V", st.ReadOnly, func() { st.pasteMenu(c.ReadClipboard()) })
	m.Separator()
	choose("Select All", "⌘A", false, func() { st.Select(0, st.Buffer.Len()) })
	if !st.ReadOnly {
		choose("Toggle Comment", "⌘/", false, st.toggleComment)
	}
	m.Submenu("Selection", func(m *ui.Menu) {
		if m.Item("Select Next Occurrence").Shortcut("⌘D").Chosen() {
			st.selectNextOccurrence()
		}
		if m.Item("Select All Occurrences").Shortcut("⇧⌘L").Chosen() {
			st.selectAllOccurrences()
		}
		if m.Item("Expand Selection").Chosen() {
			st.expandSelection()
		}
		has := false
		for _, s := range st.Selections() {
			has = has || s.Start() != s.End()
		}
		if m.Item("Split into Lines").Disabled(!has).Chosen() {
			st.splitSelectionLines()
		}
	})
	if !st.ReadOnly {
		m.Submenu("Transform", func(m *ui.Menu) {
			for _, label := range []string{"Upper Case", "Lower Case", "Title Case", "Snake Case", "Kebab Case", "Camel Case", "Pascal Case", "", "Sort Lines", "Reverse Lines", "Unique Lines", "Join Lines", "Trim Trailing Whitespace"} {
				if label == "" {
					m.Separator()
					continue
				}
				if m.Item(label).Chosen() {
					st.transformMenu(label)
				}
			}
		})
	}
	m.Submenu("Folding", func(m *ui.Menu) {
		if m.Item("Fold").Chosen() {
			st.native.SetFold(st.CursorPos().Line, true)
		}
		if m.Item("Unfold").Chosen() {
			st.native.SetFold(st.CursorPos().Line, false)
		}
		if m.Item("Fold All").Chosen() {
			st.native.SetAllFolds(true)
		}
		if m.Item("Unfold All").Chosen() {
			st.native.SetAllFolds(false)
		}
	})
	if st.ContextMenu != nil {
		m.Separator()
		st.ContextMenu(m)
	}
}
func (st *State) selectAllOccurrences() {
	if st.SelectedText() == "" {
		st.selectNextOccurrence()
	}
	query := st.SelectedText()
	if query == "" {
		return
	}
	source := st.Buffer.String()
	var sels []Selection
	for at := 0; at <= len(source)-len(query); {
		n := strings.Index(source[at:], query)
		if n < 0 {
			break
		}
		at += n
		sels = append(sels, Selection{at, at + len(query)})
		at += len(query)
	}
	if len(sels) > 0 {
		st.SetSelections(sels...)
	}
}
func (st *State) splitSelectionLines() {
	snap := st.Buffer.Snapshot()
	var sels []Selection
	for _, s := range st.Selections() {
		last := snap.LineOf(s.End())
		if s.End() > s.Start() && s.End() == snap.LineStart(last) {
			last--
		}
		for line := snap.LineOf(s.Start()); line <= last; line++ {
			a, z := max(s.Start(), snap.LineStart(line)), min(s.End(), snap.LineEnd(line))
			if a <= z {
				sels = append(sels, Selection{a, z})
			}
		}
	}
	if len(sels) > 0 {
		st.SetSelections(sels...)
	}
}
func (st *State) expandSelection() {
	s := st.Selection()
	if s.Start() == s.End() {
		st.selectNextOccurrence()
		return
	}
	if a, z, ok := st.native.EnclosingSelection(st.Buffer.runeOffset(s.Start()), st.Buffer.runeOffset(s.End())); ok {
		st.Select(st.Buffer.byteOffset(a), st.Buffer.byteOffset(z))
		return
	}
	snap := st.Buffer.Snapshot()
	a, z := snap.LineStart(snap.LineOf(s.Start())), snap.LineEnd(snap.LineOf(s.End()))
	if a == s.Start() && z == s.End() {
		a = 0
		z = st.Buffer.Len()
	}
	st.Select(a, z)
}
func caseWords(text string) []string {
	var words []string
	var word []rune
	runes := []rune(text)
	flush := func() {
		if len(word) > 0 {
			words = append(words, strings.ToLower(string(word)))
			word = nil
		}
	}
	for i, r := range runes {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			flush()
			continue
		}
		if unicode.IsUpper(r) && len(word) > 0 && (unicode.IsLower(word[len(word)-1]) || (i+1 < len(runes) && unicode.IsLower(runes[i+1]))) {
			flush()
		}
		word = append(word, r)
	}
	flush()
	return words
}
func titleWord(s string) string {
	r := []rune(s)
	if len(r) > 0 {
		r[0] = unicode.ToUpper(r[0])
	}
	return string(r)
}
func (st *State) transformMenu(kind string) {
	sels := st.Selections()
	snap := st.Buffer.Snapshot()
	if kind == "Trim Trailing Whitespace" {
		var edits []menuEdit
		for line := 0; line < snap.LineCount(); line++ {
			text := snap.Line(line)
			trim := strings.TrimRight(text, " \t")
			if len(trim) < len(text) {
				edits = append(edits, menuEdit{snap.LineStart(line) + len(trim), snap.LineEnd(line), ""})
			}
		}
		st.applyPreservingSelections(edits)
		return
	}
	lineMode := strings.Contains(kind, "Lines") || kind == "Trim Trailing Whitespace"
	var edits []menuEdit
	for _, s := range sels {
		a, z := s.Start(), s.End()
		if lineMode {
			if kind == "Join Lines" {
				first, last := snap.LineOf(a), snap.LineOf(z)
				if z > a && z == snap.LineStart(last) {
					last--
				}
				if last == first {
					last = min(last+1, snap.LineCount()-1)
				}
				a, z = snap.LineStart(first), snap.LineEnd(last)
			} else if a == z {
				a = 0
				z = st.Buffer.Len()
			} else {
				a = snap.LineStart(snap.LineOf(a))
				last := snap.LineOf(z)
				if z == snap.LineStart(last) && last > 0 {
					last--
				}
				z = snap.LineEnd(last)
			}
		} else if a == z {
			st.Select(a, z)
			st.selectNextOccurrence()
			word := st.Selection()
			a, z = word.Start(), word.End()
		}
		text := st.Buffer.Slice(a, z)
		result := text
		switch kind {
		case "Upper Case":
			result = strings.ToUpper(text)
		case "Lower Case":
			result = strings.ToLower(text)
		case "Title Case":
			start := true
			result = strings.Map(func(r rune) rune {
				if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
					start = true
					return r
				}
				if start {
					start = false
					return unicode.ToUpper(r)
				}
				return unicode.ToLower(r)
			}, text)
		case "Snake Case", "Kebab Case", "Camel Case", "Pascal Case":
			words := caseWords(text)
			separator := ""
			if kind == "Snake Case" {
				separator = "_"
			}
			if kind == "Kebab Case" {
				separator = "-"
			}
			if kind == "Camel Case" || kind == "Pascal Case" {
				for i := range words {
					if i > 0 || kind == "Pascal Case" {
						words[i] = titleWord(words[i])
					}
				}
			}
			result = strings.Join(words, separator)
		default:
			trailing := strings.HasSuffix(text, "\n")
			lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
			switch kind {
			case "Sort Lines":
				sort.Strings(lines)
			case "Reverse Lines":
				for i, j := 0, len(lines)-1; i < j; i, j = i+1, j-1 {
					lines[i], lines[j] = lines[j], lines[i]
				}
			case "Unique Lines":
				seen := map[string]bool{}
				unique := lines[:0]
				for _, line := range lines {
					if !seen[line] {
						seen[line] = true
						unique = append(unique, line)
					}
				}
				lines = unique
			case "Join Lines":
				joined := lines[0]
				for _, next := range lines[1:] {
					left, right := strings.TrimRight(joined, " \t"), strings.TrimLeft(next, " \t")
					for _, prefix := range []string{"//", "#", "--"} {
						if strings.HasPrefix(strings.TrimLeft(left, " \t"), prefix) && strings.HasPrefix(right, prefix) {
							right = strings.TrimLeft(strings.TrimPrefix(right, prefix), " \t")
							break
						}
					}
					sep := " "
					if right == "" || strings.HasPrefix(right, ")") || strings.HasPrefix(right, "]") || strings.HasSuffix(left, "(") || strings.HasSuffix(left, "[") {
						sep = ""
					}
					joined = left + sep + right
				}
				lines = []string{joined}
			case "Trim Trailing Whitespace":
				for i := range lines {
					lines[i] = strings.TrimRight(lines[i], " \t\r")
				}
			}
			result = strings.Join(lines, "\n")
			if trailing {
				result += "\n"
			}
		}
		edits = append(edits, menuEdit{a, z, result})
	}
	if kind == "Join Lines" {
		st.applyPreservingSelections(edits)
		return
	}
	st.applyMenuEdits(edits)
	if lineMode {
		after := st.Selections()
		for i, old := range sels {
			if old.Start() == old.End() && i < len(after) {
				at := min(old.Head, st.Buffer.Len())
				after[i] = Selection{at, at}
			}
		}
		st.SetSelections(after...)
	}
}
func (st *State) toggleComment() {
	if st.ReadOnly || st.Buffer.Language() == nil {
		return
	}
	snap := st.Buffer.Snapshot()
	prefix := "//"
	suffix := ""
	if l := st.Buffer.Language(); l != nil {
		switch l.ID {
		case "python", "shell", "yaml", "toml", "ruby":
			prefix = "#"
		case "sql":
			prefix = "--"
		case "html", "xml", "markdown":
			prefix = "<!--"
			suffix = " -->"
		case "css":
			prefix = "/*"
			suffix = " */"
		}
	}
	lines := map[int]bool{}
	for _, s := range st.Selections() {
		first, last := snap.LineOf(s.Start()), snap.LineOf(s.End())
		if s.End() > s.Start() && s.End() == snap.LineStart(last) {
			last--
		}
		for line := first; line <= last; line++ {
			lines[line] = true
		}
	}
	uncomment := true
	for line := range lines {
		text := strings.TrimLeft(snap.Line(line), " \t")
		if text != "" && !strings.HasPrefix(text, prefix) {
			uncomment = false
		}
	}
	var edits []menuEdit
	for line := range lines {
		a, z := snap.LineStart(line), snap.LineEnd(line)
		text := snap.Slice(a, z)
		trim := strings.TrimLeft(text, " \t")
		if trim == "" {
			continue
		}
		indent := len(text) - len(trim)
		if uncomment {
			remove := len(prefix)
			if strings.HasPrefix(trim[remove:], " ") {
				remove++
			}
			edits = append(edits, menuEdit{a + indent, a + indent + remove, ""})
			if suffix != "" && strings.HasSuffix(trim, suffix) {
				edits = append(edits, menuEdit{z - len(suffix), z, ""})
			}
		} else {
			edits = append(edits, menuEdit{a + indent, a + indent, prefix + " "})
			if suffix != "" {
				edits = append(edits, menuEdit{z, z, suffix})
			}
		}
	}
	st.applyPreservingSelections(edits)
}

func (st *State) applyPreservingSelections(edits []menuEdit) {
	before := st.Selections()
	st.applyMenuEdits(edits)
	move := func(pos int) int {
		delta := 0
		for _, e := range edits {
			if pos < e.start {
				break
			}
			if pos <= e.end {
				if e.start == e.end {
					return e.start + delta + len(e.text)
				}
				return e.start + delta + min(pos-e.start, len(e.text))
			}
			delta += len(e.text) - (e.end - e.start)
		}
		return pos + delta
	}
	for i, s := range before {
		before[i] = Selection{move(s.Anchor), move(s.Head)}
	}
	st.SetSelections(before...)
}
