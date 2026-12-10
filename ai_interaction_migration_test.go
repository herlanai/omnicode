package main

import (
	"fmt"
	"image/png"
	"omnicode/internal/ui"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// This exercises the entire native-control path; earlier engine coverage called
// sendAI directly and did not prove the visible composer could submit.
func TestAIVisibleToolbarComposerAndSend(t *testing.T) {
	for _, width := range []int{800, 900, 1100, 1440} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			engine := filepath.Join(t.TempDir(), "local-agent")
			if err := os.WriteFile(engine, []byte("#!/bin/sh\nprintf 'verified native composer reply'\n"), 0700); err != nil {
				t.Fatal(err)
			}
			a := newApp(t.TempDir())
			a.prefs.Engine = "CodeBuddy CLI"
			a.prefs.BuddyPath = engine
			a.prefs.AIAccess = "完全控制"
			height := 720
			if width == 800 {
				height = 520
			}
			v := ui.NewTester(a.view, width, height)
			defer v.Close()
			for cycle := 0; cycle < 2; cycle++ {
				if err := v.Click("打开 AI 对话"); err != nil {
					t.Fatal(err)
				}
				prompt, ok := v.Find("Prompt text")
				if !ok || prompt.W < 100 || prompt.H < 30 || prompt.X < 0 || prompt.Y+prompt.H > float32(height) {
					t.Fatalf("composer not usable after toolbar toggle: %+v", prompt)
				}
				if cycle == 0 {
					if err := v.Click("隐藏 AI"); err != nil {
						t.Fatal(err)
					}
				}
			}
			if err := v.Click("Prompt text"); err != nil {
				t.Fatal(err)
			}
			v.Type("test toolbar and real composer submission")
			if err := v.Click("Send message"); err != nil {
				t.Fatal(err)
			}
			if !a.ai.running {
				t.Fatalf("native submit did not start engine: %s", a.ai.err)
			}
			until := time.Now().Add(3 * time.Second)
			for a.ai.running && time.Now().Before(until) {
				v.Frame()
				time.Sleep(10 * time.Millisecond)
			}
			if a.ai.running || a.ai.err != "" {
				t.Fatalf("engine failed: running=%v error=%s", a.ai.running, a.ai.err)
			}
			if !v.HasText("verified native composer reply") {
				t.Fatal("engine reply missing from visible conversation")
			}
			if a.ai.draft != "" {
				t.Fatalf("submitted draft retained: %q", a.ai.draft)
			}
		})
	}
}

func TestAIHistoryLongTitlesScrollAndContextActions(t *testing.T) {
	store, err := openProjectStore(filepath.Join(t.TempDir(), "history.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.db.Close()
	a := newApp(t.TempDir())
	a.projects = store
	for i := 0; i < 35; i++ {
		title := fmt.Sprintf("历史记录%02d — 很长的中文项目讨论和实现细节，不应把侧栏图标挤出或撑开布局", i)
		chat := storedAIChat{Messages: []storedAIMessage{{Role: "user", Text: title}, {Role: "assistant", Text: fmt.Sprintf("history response %02d", i)}}}
		if err = store.saveAIChat(fmt.Sprint(i), a.root, title, chat); err != nil {
			t.Fatal(err)
		}
	}
	v := ui.NewTester(a.view, 1200, 720)
	defer v.Close()
	var latest aiHistoryEntry
	for _, e := range a.ai.history {
		latest = e
		break
	}
	row, ok := v.Find(latest.Title)
	if !ok || row.H < 20 || row.X < 42 || row.X+row.W > 42+a.sidebarWidth {
		t.Fatalf("history row outside sidebar: %+v", row)
	}
	// Pointer invocation must open the row-specific context menu without loading
	// the conversation. Its menu must remain fully inside the window.
	before := a.ai.chatID
	if err = v.RightClick(latest.Title); err != nil {
		t.Fatal(err)
	}
	if a.ai.chatID != before {
		t.Fatal("secondary click activated conversation")
	}
	menu, ok := v.Find("删除对话")
	if !ok || menu.W <= 0 || menu.H <= 0 || menu.X < 0 || menu.Y < 0 || menu.X+menu.W > 1200 || menu.Y+menu.H > 720 {
		t.Fatalf("context action clipped: %+v", menu)
	}
	if err = v.ChooseMenuItem("删除对话"); err != nil {
		t.Fatal(err)
	}
	entries, err := store.aiHistory(a.root)
	if err != nil || len(entries) != 34 {
		t.Fatalf("context delete failed: %d %v", len(entries), err)
	}
	// Scroll the actual sidebar viewport, then activate an older visible row.
	v.Scroll(170, 500, 0, 10000)
	var older aiHistoryEntry
	for _, entry := range a.ai.history {
		bounds, _ := v.Find(entry.Title)
		if bounds.H >= 24 {
			older = entry
		}
	}
	if older.ID == "" {
		t.Fatal("older history unreachable after wheel scroll")
	}
	if err = v.Click(older.Title); err != nil {
		t.Fatal(err)
	}
	if !a.ai.visible || a.ai.chatID != older.ID {
		t.Fatal("visible history row did not load its conversation")
	}
	prompt, ok := v.Find("Prompt text")
	if !ok || prompt.W < 100 || prompt.H < 30 {
		t.Fatalf("restored conversation composer unusable: %+v", prompt)
	}
	if !v.HasText("history response") {
		t.Fatal("restored messages missing")
	}
	if path := os.Getenv("OMNICODE_AI_HISTORY_SCREENSHOT"); path != "" {
		file, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		if err = png.Encode(file, v.Image()); err != nil {
			t.Fatal(err)
		}
	}
}
