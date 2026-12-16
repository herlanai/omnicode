package editor

import (
	"fmt"
	"strings"

	native "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/icon/lucide"
	"omnicode/internal/ui"
)

// Keep the application toolbar independent from CodeEditor's built-in text
// buttons. The editor still owns selection, folding, scrolling and undo.
type editorFind struct {
	native.FindBarState
	query   string
	version uint64
	matches int
}

func (st *State) selectMatch(at int) {
	if at < 0 {
		return
	}
	st.Select(at, at+len(st.find.query))
	st.ScrollTo(st.Buffer.Snapshot().LineOf(at))
}

// Count only when the query or buffer changes. Avoid retaining an index of
// every match in large files.
func (st *State) syncFind() {
	f := &st.find
	q := f.Query.String()
	if f.query == q && f.version == st.Buffer.Version() {
		return
	}
	changed := q != f.query
	f.query, f.version, f.Current, f.matches = q, st.Buffer.Version(), 0, 0
	if q == "" {
		return
	}
	text := st.Buffer.String()
	f.matches = strings.Count(text, q)
	if changed && f.matches > 0 {
		st.selectMatch(strings.Index(text, q))
	}
	if !changed && f.matches > 0 {
		f.Current = min(f.matches-1, strings.Count(text[:st.Selection().Start()], q))
	}
}

func (st *State) moveMatch(back bool) {
	st.syncFind()
	f := &st.find
	if f.matches == 0 {
		return
	}
	text := st.Buffer.String()
	sel := st.Selection()
	if back {
		f.Current = strings.Count(text[:sel.Start()], f.query) - 1
		if f.Current < 0 {
			f.Current = f.matches - 1
		}
	} else {
		f.Current = strings.Count(text[:sel.End()], f.query) % f.matches
	}
	at := 0
	for i := 0; i <= f.Current; i++ {
		at += strings.Index(text[at:], f.query)
		if i < f.Current {
			at += len(f.query)
		}
	}
	st.selectMatch(at)
}

func (st *State) searchBar(c *ui.Context, editorID string, width float64) (*native.Element, float64) {
	id := editorID + "/search"
	f := &st.find
	if f.Query == nil {
		f.Query = native.NewTextBuffer("")
	}
	st.syncFind()
	surface := c.Runtime().Surface
	closeBar := func() { st.Run(Cancel); surface.Focus(editorID + "/code/input") }
	navigate := func(back bool) { st.moveMatch(back); surface.Focus(id + "/query") }
	replaceOne := func() {
		if st.ReadOnly || f.matches == 0 {
			return
		}
		if len(st.Selections()) > 1 || st.SelectedText() != f.query {
			st.moveMatch(false)
		}
		st.Insert(st.native.Replace.String())
		st.moveMatch(false)
		surface.Focus(id + "/value")
	}
	replaceAll := func() {
		if !st.ReadOnly && f.matches > 0 {
			st.ReplaceAll(f.query, st.native.Replace.String())
			surface.Focus(id + "/value")
		}
	}
	input := func(key, label string, b *native.TextBuffer) *native.Element {
		return native.Input(id+key, label, b).Placeholder(label).Height(30).FontSize(13).CornerRadius(6).Grow(1).BoxLayout(native.BoxLayout{FlexBasisZero: true}).OnKey(func(e native.KeyEvent) bool {
			if e.Up || b.Composition() != "" {
				return false
			}
			if e.Key == "Escape" {
				closeBar()
				return true
			}
			if e.Key == "Enter" && key == "/value" {
				replaceOne()
				return true
			}
			if e.Key == "Enter" || e.Key == "F3" || (e.Command && strings.EqualFold(e.Key, "g")) {
				navigate(e.Shift)
				return true
			}
			return false
		})
	}
	compact := width < 320
	size := float64(28)
	if compact {
		size = min(size, max(18, (width-84)/5))
	}
	var tips []*native.Element
	button := func(key, label, icon string, action func()) *native.Element {
		bid := id + key
		tips = append(tips, native.Tooltip(bid+"/tip", bid, label))
		return native.IconButton(bid, label, lucide.Must(icon), action).Variant(native.Ghost).Width(size).Height(28).Padding(4).CornerRadius(5).Disabled(key != "/close" && f.matches == 0)
	}
	current := 0
	if f.matches > 0 {
		current = f.Current + 1
	}
	countWidth := float64(32 + 16*len(fmt.Sprint(f.matches)))
	count := native.Text(id+"/count", fmt.Sprintf("%d / %d", current, f.matches)).FontSize(12).Muted(true).MaxLines(1)
	query := input("/query", "查找", f.Query).Role("searchbox")
	previous := button("/previous", "上一个匹配项", "arrow-up", func() { navigate(true) })
	next := button("/next", "下一个匹配项", "arrow-down", func() { navigate(false) })
	closeButton := button("/close", "关闭查找", "x", closeBar)
	var rows []*native.Element
	row := func(key string, items ...*native.Element) {
		rows = append(rows, native.Row(id+key, items...).Height(30).Gap(4).BoxLayout(native.BoxLayout{FillWidth: true, AlignItems: native.BoxCenter}))
	}
	if compact {
		row("/find", query)
	} else {
		counter := native.Row(id+"/counter", count).Width(countWidth).BoxLayout(native.BoxLayout{AlignItems: native.BoxCenter, Justify: native.BoxCenter})
		row("/find", query, counter, previous, next, closeButton)
	}
	controls := []*native.Element{count, previous, next}
	if compact {
		count.Grow(1).BoxLayout(native.BoxLayout{FlexBasisZero: true})
	}
	if !st.ReadOnly {
		if st.native.Replace == nil {
			st.native.Replace = native.NewTextBuffer("")
		}
		value := input("/value", "替换为", st.native.Replace)
		one := button("/one", "替换当前匹配项", "replace", replaceOne)
		all := button("/all", "全部替换", "replace-all", replaceAll)
		if compact {
			row("/replace", value)
			controls = append(controls, one, all)
		} else {
			spacer := native.Row(id + "/spacer").Width(countWidth + size + 4)
			row("/replace", value, spacer, one, all)
		}
	}
	if compact {
		row("/actions", append(controls, closeButton)...)
	}
	height := float64(len(rows)*34 + 12)
	return native.Column(id, append(rows, tips...)...).Gap(4).Padding(8).Height(height).BoxLayout(native.BoxLayout{FillWidth: true}), height
}
