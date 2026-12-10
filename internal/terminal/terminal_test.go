package terminal

import (
	"strings"
	"testing"
	"time"

	vt "github.com/herlanai/omnigo/omniui/plugins/terminal"
)

func TestPTYOutputAndExit(t *testing.T) {
	session, err := New(Options{Command: []string{"/bin/sh", "-c", "printf 'native-terminal-ok'; exit 7"}, Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	select {
	case <-session.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("PTY did not exit")
	}
	if session.ExitCode() != 7 || !strings.Contains(session.Text(), "native-terminal-ok") {
		t.Fatalf("exit=%d text=%q", session.ExitCode(), session.Text())
	}
}
func TestSearchHistoryIsolationAndClear(t *testing.T) {
	screen, err := vt.NewScreen(40, 2)
	if err != nil {
		t.Fatal(err)
	}
	session := &Terminal{screen: screen, font: Font{Size: 13}}
	if err := screen.Feed([]byte("first hit\r\nsecond hit\r\nthird hit\r\n")); err != nil {
		t.Fatal(err)
	}
	session.Search("hit")
	if session.SearchStatus().Total != 3 {
		t.Fatalf("history matches: %+v", session.SearchStatus())
	}
	session.SearchNext()
	if session.SearchStatus().Selected != 2 {
		t.Fatal("previous match not selected")
	}
	session.SearchPrevious()
	if session.SearchStatus().Selected != 3 {
		t.Fatal("next match not selected")
	}
	session.EndSearch()
	if session.SearchStatus().Text != "" || session.searchBuffer != nil {
		t.Fatal("search state leaked")
	}
	session.alternate = true
	if session.ClearScreen() {
		t.Fatal("cleared alternate screen")
	}
	session.alternate = false
	if !session.ClearScreen() || strings.Contains(session.Text(), "hit") {
		t.Fatal("history not cleared")
	}
}
func TestOSCWorkingDirectoryAndSplitModes(t *testing.T) {
	session := &Terminal{directory: "/original"}
	session.observe([]byte("\x1b]7;file:///tmp/a%20b"))
	if session.directory != "/original" {
		t.Fatal("incomplete directory applied")
	}
	session.observe([]byte("\a"))
	if session.directory != "/tmp/a b" {
		t.Fatal(session.directory)
	}
	session.observe([]byte("\x1b[?104"))
	session.observe([]byte("9h"))
	if !session.alternate {
		t.Fatal("split alternate mode missed")
	}
	session.observe([]byte("\x1b[?1049l"))
	if session.alternate {
		t.Fatal("alternate mode not exited")
	}
}

func TestUnicodeHistoryAndSearch(t *testing.T) {
	screen, err := vt.NewScreen(12, 2)
	if err != nil {
		t.Fatal(err)
	}
	session := &Terminal{screen: screen, font: Font{Size: 13}}
	if err := screen.Feed([]byte("中文e\u0301\r\nnext\r\nlast")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(session.Text(), "中文e\u0301") {
		t.Fatalf("Unicode lost in history: %q", session.Text())
	}
	session.Search("文e\u0301")
	if session.SearchStatus().Total != 1 {
		t.Fatalf("Unicode search: %+v", session.SearchStatus())
	}
	anchor, caret := session.searchBuffer.Selection()
	if anchor != 1 || caret != 4 {
		t.Fatalf("selection offset: %d %d", anchor, caret)
	}
}

func TestTextAndSearchUseLogicalTerminalLines(t *testing.T) {
	screen, err := vt.NewScreen(8, 3)
	if err != nil {
		t.Fatal(err)
	}
	session := &Terminal{screen: screen, font: Font{Size: 13}}
	if err := screen.Feed([]byte("abcdefghijklmnop\r\n")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(session.Text(), "abcdefghijklmnop") {
		t.Fatalf("soft wrap entered clipboard: %q", session.Text())
	}
	session.Search("ghijk")
	if session.SearchStatus().Total != 1 {
		t.Fatal("search cannot cross a soft wrap")
	}
	if err := screen.Feed([]byte("\x1b[?1049hfull-screen")); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(session.Text(), "abcdefghijklmnop") {
		t.Fatal("main history leaked into alternate screen")
	}
}

// A program waiting for cursor status must receive a reply through the real
// PTY, without any user input. dd exits after the six-byte ESC[1;1R response.
func TestPTYCursorStatusReply(t *testing.T) {
	session, err := New(Options{Command: []string{"/bin/sh", "-c", "stty raw -echo; printf '\033[6n'; answer=$(dd bs=1 count=6 2>/dev/null); printf 'REPLY:%s' \"$answer\""}, Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	select {
	case <-session.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("program blocked waiting for cursor status")
	}
	if session.ExitCode() != 0 || !strings.Contains(session.Text(), "REPLY:") {
		t.Fatalf("status=%d output=%q", session.ExitCode(), session.Text())
	}
}
