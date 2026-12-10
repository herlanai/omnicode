package main

import (
	"strings"
	"testing"
	"time"

	"omnicode/internal/terminal"
	"omnicode/internal/ui"
)

// Exercise the full workspace, real PTY and focused native control together.
// Checking a visible flag alone misses a clipped panel or focus on its wrapper.
func TestTerminalWorkspaceInput(t *testing.T) {
	a := newApp(t.TempDir())
	s, err := terminal.New(terminal.Options{Command: []string{"/bin/sh", "-c", "read answer; printf 'RECEIVED:%s' \"$answer\""}, Dir: a.root})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	pane := &shellPane{id: "1", session: s, directory: a.root}
	tab := &shellTab{panes: []*shellPane{pane}, selected: pane}
	a.terminal = terminalPanel{tabs: []*shellTab{tab}, active: tab, focus: pane, visible: true}
	v := ui.NewTester(a.view, 1200, 780)
	defer v.Close()
	r, ok := v.Find("Terminal screen")
	if !ok || r.W < 200 || r.H < 100 || r.Y+r.H > 780 {
		t.Fatalf("terminal not usable: %v %v", r, ok)
	}
	v.Type("你好 terminal")
	v.Key(0, ui.KeyEnter)
	select {
	case <-s.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("focused terminal did not deliver input to PTY")
	}
	if !strings.Contains(s.Text(), "RECEIVED:你好 terminal") {
		t.Fatalf("PTY output: %q", s.Text())
	}
	var copied string
	v.Runtime.Clipboard = func(value string) bool { copied = value; return true }
	if err := v.RightClick("Terminal screen"); err != nil {
		t.Fatal(err)
	}
	if err := v.ChooseMenuItem("复制终端输出"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(copied, "RECEIVED:你好 terminal") {
		t.Fatal("terminal context-menu copy lost the PTY output")
	}
	if err := v.Click("隐藏终端"); err != nil {
		t.Fatal(err)
	}
	if a.terminal.visible {
		t.Fatal("hide did not work")
	}
	if err := v.Click("切换终端  Ctrl+`"); err != nil {
		t.Fatal(err)
	}
	if !a.terminal.visible {
		t.Fatal("toolbar did not restore terminal")
	}
}
