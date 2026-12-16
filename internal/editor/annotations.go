package editor

import (
	"maps"
	"math"
	"sort"

	native "github.com/herlanai/omnigo/omniui/baseui"
	"omnicode/internal/ui"
)

func (st *State) gutterWidth() float64 {
	size := st.Font.Size
	if size <= 0 {
		size = 13
	}
	return 62 * float64(size) / 13
}

func (st *State) openGutter(c *ui.Context, ev ui.InputEvent) bool {
	st.gutterMenu = true
	// Both buttons open the same menu. A normal code context click moves the
	// caret to its target, but gutter actions must preserve the editing selection.
	surface := c.Runtime().Surface
	anchor, caret := st.native.Text.Selection()
	err := surface.Pointer(native.PointerEvent{Kind: "down", Button: 1, X: float64(ev.X), Y: float64(ev.Y)})
	st.native.Text.Select(anchor, caret)
	if surface.Focused() != st.viewID+"/code/input" {
		surface.Focus(st.viewID + "/code/input")
	}
	return err == nil
}

type annotationHit struct {
	top, bottom float64
	line        int
}

type annotationLayout struct {
	version             uint64
	wrap                bool
	family              string
	width, size, height float64
	folded              map[int]bool
	positions           map[int]int
}

// Line starts use the editor's actual visual rows, including folds and wraps.
// Cache only queried rows so scrolling doesn't measure the entire document.
func (st *State) annotationLine(surface *native.Surface, id string, r native.Rect, h float64) func(int) int {
	if !st.SoftWrap && len(st.native.Folded) == 0 {
		st.annotationRows = annotationLayout{}
		return func(i int) int { return i }
	}
	l := &st.annotationRows
	if l.positions == nil || l.wrap != st.SoftWrap || l.family != st.Font.Family || l.version != st.Buffer.Version() || l.width != r.W || l.size != float64(st.Font.Size) || l.height != h || !maps.Equal(l.folded, st.native.Folded) {
		*l = annotationLayout{version: st.Buffer.Version(), wrap: st.SoftWrap, family: st.Font.Family, width: r.W, size: float64(st.Font.Size), height: h, folded: maps.Clone(st.native.Folded), positions: map[int]int{}}
	}
	snap := st.Buffer.Snapshot()
	return func(i int) int {
		if row, ok := l.positions[i]; ok {
			return row
		}
		rect, ok := surface.TextInsertionRect(id, snap.document.UTF16(snap.LineStart(i)))
		if !ok {
			return i
		}
		row := int(math.Round((rect.Y - r.Y) / h))
		l.positions[i] = row
		return row
	}
}

func (st *State) annotated(c *ui.Context, id string, body *native.Element, o native.CodeEditorOptions) *native.Element {
	surface := c.Runtime().Surface
	theme := c.Theme()
	size := max(9, o.FontSize-1)
	width := max(st.AnnotationWidth, min(size*16, 200))
	if bounds, ok := surface.Bounds(id); ok && bounds.W > 0 {
		width = min(width, bounds.W*.45)
	}
	c.RegisterInput(id+"/annotations", func(ev ui.InputEvent) bool {
		if ev.Kind != ui.InputPointerDown {
			return false
		}
		st.annotationTarget = len(st.Annotations)
		for _, hit := range st.annotationHits {
			if float64(ev.Y) >= hit.top && float64(ev.Y) < hit.bottom {
				st.annotationTarget = hit.line
				break
			}
		}
		return st.openGutter(c, ev)
	})
	gutter := native.Canvas(id+"/annotations", "Git Blame", func(p *native.Painter, box native.Rect) {
		st.annotationHits = st.annotationHits[:0]
		input := id + "/code/input"
		r, ok := surface.Bounds(input)
		if !ok {
			return
		}
		viewport, ok := surface.VisibleBounds(id + "/code/scroll")
		if !ok {
			return
		}
		box.Y = viewport.Y
		box.H = viewport.H
		p = p.Clipped(box)
		p.Fill(box, theme.Selection.Alpha(.45).NRGBA(), 0)
		h := math.Round(o.FontSize * o.LineHeight)
		row := st.annotationLine(surface, input, r, h)
		n := min(len(st.Annotations), st.Buffer.Snapshot().LineCount())
		first := sort.Search(n, func(i int) bool { return r.Y+float64(row(i)+1)*h > box.Y })
		p.WithMonospaceFont(o.FontFamily, false, false, size, func(q *native.Painter) {
			for i := first; i < n; i++ {
				at := row(i)
				y := r.Y + float64(at)*h
				if y >= box.Y+box.H {
					break
				}
				// Reuse the exact painted line for commands, including folded ranges.
				line := i
				if i+1 < n && row(i+1) == at {
					end := i + 1 + sort.Search(n-i-1, func(j int) bool { return row(i+1+j) > at })
					if !st.native.Folded[i] {
						line = end - 1
					}
					i = end - 1
				}
				st.annotationHits = append(st.annotationHits, annotationHit{y, y + h, line})
				q.Text(box.X+7, y+h/2+size*.35, st.Annotations[line], theme.TextMuted.NRGBA())
			}
		})
	}).OnActivate(func() { surface.Focus(id + "/code/input") }).Width(width).BoxLayout(native.BoxLayout{FillHeight: true})
	return native.Row(id+"/annotated", gutter, body.Grow(1).BoxLayout(native.BoxLayout{FlexBasisZero: true})).Gap(0).Grow(1)
}
