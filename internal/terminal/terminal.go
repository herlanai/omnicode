// Package terminal joins OmniGo's PTY transport and VT screen with application
// session ownership, bounded history search, and native input controls.
package terminal

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	native "github.com/herlanai/omnigo/omniui/baseui"
	vt "github.com/herlanai/omnigo/omniui/plugins/terminal"
	ui "omnicode/internal/ui"
)

type Font struct {
	Family string
	Size   float32
}
type Options struct {
	OnOutput func(*Terminal)
	Command  []string
	Dir      string
	Font     Font
}
type SearchStatus struct {
	Text            string
	Selected, Total int
}
type Terminal struct {
	mu           sync.Mutex
	session      *vt.Session
	screen       *vt.Screen
	cancel       context.CancelFunc
	done         chan struct{}
	closeOnce    sync.Once
	directory    string
	font         Font
	exit         int
	alternate    bool
	control      string
	search       SearchStatus
	matches      []int
	searchBuffer *native.TextBuffer
	inputBuffer  *native.TextBuffer
	selection    vt.SelectionState
	scroll       native.ScrollState
	liveScroll   native.ScrollState
	history      bool
	err          error
}

func New(o Options) (*Terminal, error) {
	command, args := "", []string{}
	if len(o.Command) > 0 {
		command, args = o.Command[0], o.Command[1:]
	} else {
		command = os.Getenv("SHELL")
		if command == "" {
			command = "/bin/sh"
		}
		args = []string{"-l"}
	}
	ctx, cancel := context.WithCancel(context.Background())
	s, err := vt.Start(ctx, vt.Options{Command: command, Args: args, Dir: o.Dir, Env: []string{"TERM=xterm-256color", "COLORTERM=truecolor"}, Columns: 80, Rows: 24})
	if err != nil {
		cancel()
		return nil, err
	}
	screen, err := vt.NewScreen(80, 24)
	if err != nil {
		s.Close()
		cancel()
		return nil, err
	}
	t := &Terminal{session: s, screen: screen, cancel: cancel, done: make(chan struct{}), directory: o.Dir, font: platformFont(o.Font), exit: -1}
	screen.HistoryLimit = 10000
	if t.font.Size <= 0 {
		t.font.Size = 13
	}
	go t.read(o.OnOutput)
	return t, nil
}
func (t *Terminal) read(onOutput func(*Terminal)) {
	// Batch PTY bursts without scheduling frames for a silent shell.
	var pending atomic.Bool
	notify := func() {
		if onOutput != nil && pending.CompareAndSwap(false, true) {
			time.AfterFunc(32*time.Millisecond, func() { pending.Store(false); onOutput(t) })
		}
	}
	buffer := make([]byte, 32<<10)
	for {
		n, err := t.session.Read(buffer)
		if n > 0 {
			t.mu.Lock()
			t.observe(buffer[:n])
			if e := t.screen.Feed(buffer[:n]); e != nil {
				t.err = e
			}
			replies := t.screen.DrainResponses()
			t.mu.Unlock()
			notify()
			if len(replies) > 0 {
				t.Send(replies)
			}
		}
		if err != nil {
			if !errors.Is(err, io.EOF) {
				t.mu.Lock()
				t.err = err
				t.mu.Unlock()
			}
			break
		}
	}
	err := t.session.Wait()
	code := 0
	var status *exec.ExitError
	if errors.As(err, &status) {
		code = status.ExitCode()
	} else if err != nil {
		code = -1
	}
	t.mu.Lock()
	t.exit = code
	t.mu.Unlock()
	close(t.done)
	notify()
}

// OSC 7 tracks the shell's reported current directory. Do not execute terminal
// escape payloads or allow them to open arbitrary URLs.
func (t *Terminal) observe(data []byte) {
	t.control += string(data)
	if len(t.control) > 65536 {
		t.control = t.control[len(t.control)-65536:]
	}
	for {
		i := strings.Index(t.control, "\x1b]7;")
		if i < 0 {
			break
		}
		tail := t.control[i+4:]
		end := strings.IndexAny(tail, "\a\x1b")
		if end < 0 {
			break
		}
		if u, e := url.Parse(tail[:end]); e == nil && u.Scheme == "file" && strings.HasPrefix(u.Path, "/") {
			t.directory = u.Path
		}
		t.control = tail[end+1:]
	}
	// Keep a bounded suffix to recognize sequences split across reads.
	start, stop := strings.LastIndex(t.control, "\x1b[?1049h"), strings.LastIndex(t.control, "\x1b[?1049l")
	if start >= 0 || stop >= 0 {
		t.alternate = start > stop
	}
	if len(t.control) > 4096 {
		t.control = t.control[len(t.control)-4096:]
	}
}
func (t *Terminal) Done() <-chan struct{} { return t.done }
func (t *Terminal) ExitCode() int         { t.mu.Lock(); defer t.mu.Unlock(); return t.exit }
func (t *Terminal) Close() error {
	var err error
	t.closeOnce.Do(func() { t.cancel(); err = t.session.Close() })
	return err
}
func (t *Terminal) Send(data []byte) {
	if _, err := t.session.Write(data); err != nil {
		t.mu.Lock()
		t.err = err
		t.mu.Unlock()
	}
}
func (t *Terminal) Dir() string { t.mu.Lock(); defer t.mu.Unlock(); return t.directory }
func platformFont(f Font) Font {
	if f.Family == "" || f.Family == "monospace" {
		f.Family = "system-monospace"
	}
	return f
}
func (t *Terminal) SetFont(f Font) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if f.Size > 0 {
		t.font = platformFont(f)
	}
}
func (t *Terminal) textLocked() string {
	var content vt.SelectionState
	content.SelectAll(t.screen)
	return content.Text()
}
func (t *Terminal) Text() string { t.mu.Lock(); defer t.mu.Unlock(); return t.textLocked() }
func (t *Terminal) ClearScreen() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.alternate {
		return false
	}
	cols, rows := t.screen.Size()
	t.screen, _ = vt.NewScreen(cols, rows)
	t.screen.HistoryLimit = 10000
	return true
}
func (t *Terminal) Search(query string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.search = SearchStatus{Text: query}
	t.matches = nil
	text := t.textLocked()
	t.searchBuffer = native.NewTextBuffer(text)
	if query != "" {
		for offset := 0; offset <= len(text); {
			n := strings.Index(text[offset:], query)
			if n < 0 {
				break
			}
			position := offset + n
			t.matches = append(t.matches, position)
			offset = position + len(query)
		}
	}
	t.search.Total = len(t.matches)
	if len(t.matches) > 0 {
		t.search.Selected = len(t.matches)
		t.selectMatchLocked()
	}
}
func (t *Terminal) selectMatchLocked() {
	if t.searchBuffer == nil || t.search.Selected < 1 || t.search.Selected > len(t.matches) {
		return
	}
	text := t.searchBuffer.String()
	position := t.matches[t.search.Selected-1]
	start := utf8.RuneCountInString(text[:position])
	t.searchBuffer.Select(start, start+utf8.RuneCountInString(t.search.Text))
	line := strings.Count(text[:position], "\n")
	t.scroll.Y = float64(line) * float64(t.font.Size) * 1.5
}
func (t *Terminal) SearchStatus() SearchStatus { t.mu.Lock(); defer t.mu.Unlock(); return t.search }
func (t *Terminal) SearchNext() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.search.Total > 0 {
		t.search.Selected = (t.search.Selected+t.search.Total-2)%t.search.Total + 1
		t.selectMatchLocked()
	}
}
func (t *Terminal) SearchPrevious() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.search.Total > 0 {
		t.search.Selected = t.search.Selected%t.search.Total + 1
		t.selectMatchLocked()
	}
}
func (t *Terminal) EndSearch() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.search = SearchStatus{}
	t.matches = nil
	t.searchBuffer = nil
}
func View(c *ui.Context, t *Terminal) ui.Element {
	element := ui.Native(c, func(id string) *native.Element {
		t.mu.Lock()
		defer t.mu.Unlock()
		if t.history && t.search.Text == "" {
			text := t.textLocked()
			if t.searchBuffer == nil {
				t.searchBuffer = native.NewTextBuffer(text)
			} else if t.searchBuffer.String() != text {
				anchor, caret := t.searchBuffer.Selection()
				t.searchBuffer.Set(text)
				t.searchBuffer.Select(anchor, caret)
			}
		}
		if t.searchBuffer != nil {
			text := native.SelectableText(id, "终端搜索结果", t.searchBuffer).
				FontFamily(t.font.Family).FontSize(float64(t.font.Size)).Wrap(false).FocusRing(false)
			return native.ScrollArea(id+"/scroll", &t.scroll, text).Grow(1).FocusRing(false).FocusTarget(id)
		}
		if t.inputBuffer == nil {
			t.inputBuffer = native.NewTextBuffer("")
		}
		background, foreground := c.Theme().Background.NRGBA(), c.Theme().Text.NRGBA()
		screen := vt.View(id, t.screen, vt.ViewOptions{Selection: &t.selection, InputBuffer: t.inputBuffer, Background: &background, Foreground: &foreground, FontFamily: t.font.Family, FontSize: float64(t.font.Size), OnInput: t.Send, ScrollState: &t.liveScroll})
		return screen.Width(0).Height(0).Grow(1)
	})
	// The Canvas width is columns*advance, not the available pane width.
	// Measuring it and subtracting the scrollbar again shrinks one column on
	// every frame. Resize the PTY only from the independent scroll viewport.
	bounds := ui.Rect{}
	if surface := c.Surface(); surface != nil {
		if viewport, ok := surface.Bounds(element.ID() + "/scroll"); ok {
			bounds = ui.Rect{X: float32(viewport.X), Y: float32(viewport.Y), W: float32(viewport.W), H: float32(viewport.H)}
		}
	}
	if bounds.W > 0 && bounds.H > 0 {
		t.mu.Lock()
		cols, rows := vt.ViewportCells(t.font.Family, float64(t.font.Size), float64(bounds.W), float64(bounds.H))
		cols, rows = min(500, cols), min(500, rows)
		oldCols, oldRows := t.screen.Size()
		if cols != oldCols || rows != oldRows {
			if err := t.session.Resize(cols, rows); err == nil {
				_ = t.screen.Resize(cols, rows)
			} else {
				t.err = fmt.Errorf("调整终端大小：%w", err)
			}
		}
		t.mu.Unlock()
	}
	return element.ContextMenu(func(m *ui.Menu) {
		t.mu.Lock()
		history := t.history
		readonly := t.searchBuffer != nil
		selected := t.selection.Text()
		if readonly {
			selected = t.searchBuffer.Selected()
		}
		t.mu.Unlock()
		if m.Item("查看滚动历史").Checked(history).Chosen() {
			t.mu.Lock()
			t.history = !t.history
			if !t.history && t.search.Text == "" {
				t.searchBuffer = nil
			}
			t.mu.Unlock()
		}
		if m.Item("复制所选").Disabled(selected == "").Chosen() {
			c.WriteClipboard(selected)
			element.Focus()
		}
		if m.Item("粘贴").Disabled(readonly).Chosen() {
			t.mu.Lock()
			data := t.screen.PasteBytes(c.ReadClipboard())
			t.mu.Unlock()
			t.Send(data)
			element.Focus()
		}
		if m.Item("全选").Chosen() {
			t.mu.Lock()
			if t.searchBuffer != nil {
				t.searchBuffer.Select(0, utf8.RuneCountInString(t.searchBuffer.String()))
			} else {
				t.selection.SelectAll(t.screen)
			}
			t.mu.Unlock()
			element.Focus()
		}
		if m.Item("清除滚动历史").Chosen() {
			t.mu.Lock()
			t.screen.ClearHistory()
			t.selection = vt.SelectionState{}
			t.mu.Unlock()
		}
		if m.Item("复制终端输出").Chosen() {
			c.WriteClipboard(t.Text())
			element.Focus()
		}
		if m.Item("返回交互终端").Chosen() {
			t.mu.Lock()
			t.history = false
			t.searchBuffer = nil
			t.search = SearchStatus{}
			t.mu.Unlock()
			element.Focus()
		}
	})
}
