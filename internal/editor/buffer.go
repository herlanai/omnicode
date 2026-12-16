// Package editor composes omnicode editing behavior with OmniGo native controls.
// Its application-facing offsets are UTF-8 bytes; OmniGo text selections are
// converted at the boundary because the native control uses rune offsets.
package editor

import (
	"path/filepath"
	"strings"
	"unicode/utf8"

	native "github.com/herlanai/omnigo/omniui/baseui"
)

type Language struct{ Name, ID string }

func LanguageFor(name string) *Language {
	ext := strings.ToLower(filepath.Ext(name))
	languages := map[string]Language{
		".go": {"Go", "go"}, ".js": {"JavaScript", "javascript"}, ".jsx": {"JavaScript", "javascript"}, ".ts": {"TypeScript", "typescript"}, ".tsx": {"TypeScript", "typescript"},
		".json": {"JSON", "json"}, ".py": {"Python", "python"}, ".rs": {"Rust", "rust"}, ".c": {"C", "c"}, ".h": {"C", "c"}, ".cpp": {"C++", "cpp"}, ".java": {"Java", "java"},
		".html": {"HTML", "html"}, ".htm": {"HTML", "html"}, ".css": {"CSS", "css"}, ".md": {"Markdown", "markdown"}, ".markdown": {"Markdown", "markdown"},
		".sh": {"Shell", "shell"}, ".bash": {"Shell", "shell"}, ".zsh": {"Shell", "shell"}, ".yaml": {"YAML", "yaml"}, ".yml": {"YAML", "yaml"}, ".toml": {"TOML", "toml"},
		".sql": {"SQL", "sql"}, ".xml": {"XML", "xml"}, ".svg": {"XML", "xml"}, ".http": {"HTTP", "http"}, ".diff": {"Diff", "diff"}, ".patch": {"Diff", "diff"},
	}
	if l, ok := languages[ext]; ok {
		return &l
	}
	return nil
}

type Position struct{ Line, Col int }
type Buffer struct {
	text     *native.TextBuffer
	saved    string
	ending   string
	language *Language
	version  uint64
	observed native.TextSnapshot
}

func NewBuffer(source string) *Buffer {
	ending := "\n"
	if strings.Contains(source, "\r\n") {
		ending = "\r\n"
	}
	if !utf8.ValidString(source) {
		source = strings.ToValidUTF8(source, "�")
	}
	source = strings.ReplaceAll(source, "\r\n", "\n")
	b := &Buffer{text: native.NewTextBuffer(source), saved: source, ending: ending}
	b.text.Select(0, 0)
	b.observed = b.text.Snapshot()
	return b
}
func (b *Buffer) sync() {
	snapshot := b.text.Snapshot()
	if !snapshot.Same(b.observed) {
		b.version++
		b.observed = snapshot
	}
}
func (b *Buffer) Native() *native.TextBuffer     { return b.text }
func (b *Buffer) String() string                 { return b.text.String() }
func (b *Buffer) Len() int                       { return len(b.String()) }
func (b *Buffer) Version() uint64                { b.sync(); return b.version }
func (b *Buffer) Modified() bool                 { return b.String() != b.saved }
func (b *Buffer) MarkSaved()                     { b.saved = b.String() }
func (b *Buffer) Set(source string)              { b.text.Set(strings.ReplaceAll(source, "\r\n", "\n")); b.sync() }
func (b *Buffer) SetLanguage(language *Language) { b.language = language }
func (b *Buffer) Language() *Language            { return b.language }
func (b *Buffer) SetLineEnding(ending string) {
	if ending == "\r\n" {
		b.ending = ending
	} else {
		b.ending = "\n"
	}
}
func (b *Buffer) LineEnding() string { return b.ending }
func (b *Buffer) Snapshot() Snapshot {
	return Snapshot{source: b.String(), document: b.text.Snapshot()}
}
func (b *Buffer) Slice(start, end int) string { return b.Snapshot().Slice(start, end) }
func (b *Buffer) Pos(offset int) Position     { return b.Snapshot().Pos(offset) }
func (b *Buffer) Undo() bool                  { ok := b.text.Undo(); b.sync(); return ok }
func (b *Buffer) Redo() bool                  { ok := b.text.Redo(); b.sync(); return ok }

// Snapshot is immutable and can safely be used by search/language workers.
type Snapshot struct {
	source   string
	document native.TextSnapshot
}

func (s Snapshot) String() string { return s.source }
func (s Snapshot) Len() int       { return len(s.source) }
func (s Snapshot) Slice(start, end int) string {
	start = max(0, min(start, len(s.source)))
	end = max(start, min(end, len(s.source)))
	return s.source[start:end]
}
func (s Snapshot) LineCount() int         { return s.document.LineCount() }
func (s Snapshot) LineOf(offset int) int  { return s.document.LineOf(offset) }
func (s Snapshot) LineStart(line int) int { return s.document.LineStart(line) }
func (s Snapshot) LineEnd(line int) int   { return s.document.LineEnd(line) }
func (s Snapshot) Pos(offset int) Position {
	offset = max(0, min(offset, len(s.source)))
	line := s.LineOf(offset)
	start := s.LineStart(line)
	if offset-start > 4096 {
		return Position{line, s.document.RuneOffset(offset) - s.document.RuneOffset(start)}
	}
	return Position{line, utf8.RuneCountInString(s.source[start:offset])}
}
func (b *Buffer) byteOffset(runes int) int { return b.text.Snapshot().FromRune(runes) }
func (b *Buffer) runeOffset(bytes int) int { return b.text.Snapshot().RuneOffset(bytes) }

func (s Snapshot) Line(line int) string { return s.Slice(s.LineStart(line), s.LineEnd(line)) }
