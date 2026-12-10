package main

import (
	"fmt"
	native "github.com/herlanai/omnigo/omniui/baseui"
	"omnicode/internal/terminal"
	"omnicode/internal/ui"
	"strings"
	"testing"
	"time"
)

// Run actual shell commands after the same focus transitions as the application.
// Markers are assembled by printf, so PTY echo cannot make the test pass.
func TestTerminalShellFocusTransitionsAndNativeInput(t *testing.T) {
	a := newApp(t.TempDir())
	panes := make([]*shellPane, 2)
	for i := range panes {
		session, err := terminal.New(terminal.Options{Command: []string{"/bin/sh", "-i"}, Dir: a.root})
		if err != nil {
			t.Fatal(err)
		}
		defer session.Close()
		pane := &shellPane{id: fmt.Sprint(i + 1), name: fmt.Sprintf("shell-%d", i+1), session: session, directory: a.root}
		panes[i] = pane
		tab := &shellTab{panes: []*shellPane{pane}, selected: pane}
		a.terminal.tabs = append(a.terminal.tabs, tab)
	}
	a.terminal.active = a.terminal.tabs[0]
	a.terminal.visible = true
	a.terminal.focus = panes[0]
	v := ui.NewTester(a.view, 1200, 780)
	defer v.Close()
	wait := func(p *shellPane, mark string) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for !strings.Contains(p.session.Text(), mark) {
			if time.Now().After(deadline) {
				t.Fatalf("missing %q, focus=%q output=%q", mark, v.Runtime.Surface.Focused(), p.session.Text())
			}
			v.Frame()
			time.Sleep(5 * time.Millisecond)
		}
	}
	command := func(p *shellPane, tag string) {
		t.Helper()
		v.Type("printf 'RESULT%s:%s\\n' '_' '" + tag + "'")
		v.Key(0, ui.KeyEnter)
		wait(p, "RESULT_:"+tag)
	}
	command(panes[0], "initial")
	if err := v.Click("shell-2"); err != nil {
		t.Fatal(err)
	}
	command(panes[1], "second")
	if err := v.Click("隐藏终端"); err != nil {
		t.Fatal(err)
	}
	if err := v.Click("切换终端  Ctrl+`"); err != nil {
		t.Fatal(err)
	}
	command(panes[1], "restored")
	if err := v.Click("shell-1"); err != nil {
		t.Fatal(err)
	}
	if err := v.Click("Terminal screen"); err != nil {
		t.Fatal(err)
	}
	command(panes[0], "clicked")
	v.Type("printf 'RUN%s\\n' 'NING'; sleep 30")
	v.Key(0, ui.KeyEnter)
	wait(panes[0], "RUNNING")
	v.Key(ui.Ctrl, ui.Key("c"))
	command(panes[0], "interrupt")
	if err := v.Runtime.Surface.Paste("printf 'RESULT%s:%s\\n' '_' 'pasted'"); err != nil {
		t.Fatal(err)
	}
	v.Key(0, ui.KeyEnter)
	wait(panes[0], "RESULT_:pasted")
	v.Type("printf 'RESULT%s:%s\\n' '_' '")
	selected := native.TextRange{Location: 2}
	surface := v.Runtime.Surface
	if err := surface.EditNativeText("中文", native.TextRange{Location: -1}, &selected); err != nil {
		t.Fatal(err)
	}
	v.Frame()
	if err := surface.EditNativeText("中文", native.TextRange{Location: -1}, nil); err != nil {
		t.Fatal(err)
	}
	v.Type("'")
	v.Key(0, ui.KeyEnter)
	wait(panes[0], "RESULT_:中文")
	v.Runtime.ReadClipboard = func() string { return "printf 'RESULT%s:%s\\n' '_' 'menu-paste'" }
	if err := v.RightClick("Terminal screen"); err != nil {
		t.Fatal(err)
	}
	if err := v.ChooseMenuItem("粘贴"); err != nil {
		t.Fatal(err)
	}
	v.Key(0, ui.KeyEnter)
	wait(panes[0], "RESULT_:menu-paste")
	if err := v.RightClick("Terminal screen"); err != nil {
		t.Fatal(err)
	}
	if err := v.ChooseMenuItem("全选"); err != nil {
		t.Fatal(err)
	}
	if got, ok := v.Runtime.Surface.CopySelection(); !ok || !strings.Contains(got, "RESULT_:menu-paste") {
		t.Fatalf("select-all copy=%q ok=%v", got, ok)
	}
	if err := v.RightClick("Terminal screen"); err != nil {
		t.Fatal(err)
	}
	if err := v.ChooseMenuItem("查看滚动历史"); err != nil {
		t.Fatal(err)
	}
	v.Type("SHOULD_NOT_BE_SENT")
	if err := v.RightClick("终端搜索结果"); err != nil {
		t.Fatal(err)
	}
	if err := v.ChooseMenuItem("返回交互终端"); err != nil {
		t.Fatal(err)
	}
	command(panes[0], "returned")
	if strings.Contains(panes[0].session.Text(), "SHOULD_NOT_BE_SENT") {
		t.Fatal("history viewer sent input")
	}

}

func TestTerminalDefaultLoginShellInput(t *testing.T) {
	t.Setenv("ZDOTDIR", t.TempDir())
	a := newApp(t.TempDir())
	s, err := a.launchShell(a.root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	pane := &shellPane{id: "default", session: s, directory: a.root}
	tab := &shellTab{panes: []*shellPane{pane}, selected: pane}
	a.terminal = terminalPanel{tabs: []*shellTab{tab}, active: tab, visible: true, focus: pane}
	v := ui.NewTester(a.view, 1200, 780)
	defer v.Close()
	initial, ok := v.Find("Terminal screen")
	if !ok {
		t.Fatal("missing terminal")
	}
	for i := 0; i < 120; i++ {
		v.Frame()
	}
	stable, ok := v.Find("Terminal screen")
	if !ok || stable.W < initial.W-20 || stable.W < 500 {
		t.Fatalf("terminal canvas shrank across idle frames: before=%+v after=%+v", initial, stable)
	}
	v.Type("printf 'LOGIN%s:%s\\n' '_' 'accepted'")
	v.Key(0, ui.KeyEnter)
	deadline := time.Now().Add(8 * time.Second)
	for !strings.Contains(s.Text(), "LOGIN_:accepted") {
		if time.Now().After(deadline) {
			t.Fatalf("default shell not accepting input: %q", s.Text())
		}
		v.Frame()
		time.Sleep(10 * time.Millisecond)
	}
}
