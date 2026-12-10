package editor

import (
	"strings"
	"testing"
)

var benchmarkPosition Position
var benchmarkSelection Selection

func BenchmarkDocumentEndPosition(b *testing.B) {
	buffer := NewBuffer(strings.Repeat("一行 text 😀\n", 100000))
	st := &State{Buffer: buffer}
	st.Select(buffer.Len(), buffer.Len())
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchmarkPosition = st.CursorPos()
		benchmarkSelection = st.Selection()
	}
}

func TestSnapshotIndexedLinesStayImmutable(t *testing.T) {
	b := NewBuffer("首行😀\nsecond\n末尾")
	old := b.Snapshot()
	st := &State{Buffer: b}
	st.Select(3, 7)
	if selected := st.SelectedText(); selected != "行" {
		t.Fatalf("UTF8 boundary normalization: %q", selected)
	}
	b.Set("replacement\n")
	if old.LineCount() != 3 || old.Line(1) != "second" || old.Pos(old.Len()) != (Position{2, 2}) {
		t.Fatal("snapshot changed after edit")
	}
	if old.LineStart(-1) != 0 || old.LineStart(100) != old.Len() || old.LineOf(old.Len()+10) != 2 {
		t.Fatal("line boundary clamping changed")
	}
}
