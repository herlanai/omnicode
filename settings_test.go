package main

import (
	"context"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"omnicode/internal/ui"
)

func TestPreferencesRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.sqlite")
	s, err := openProjectStore(path)
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.settings()
	if err != nil {
		t.Fatal(err)
	}
	p.Theme = "深色"
	p.EditorFont = "Menlo"
	p.EditorSize = 17
	p.VimMode = true
	p.Engine = "DSH"
	p.DSHPath = "/opt/bin/dsh"
	p.Models = append(p.Models, modelProfile{Name: "Custom", Model: "custom", Provider: "local", API: "openai-completions", BaseURL: "http://localhost:8000/v1", KeyEnv: "LOCAL_KEY"})
	p.DefaultModel = 2
	if err = s.saveSettings(p); err != nil {
		t.Fatal(err)
	}
	s.db.Close()
	s, err = openProjectStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	got, err := s.settings()
	if err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(p)
	b, _ := json.Marshal(got)
	if string(a) != string(b) {
		t.Fatalf("settings changed on reopen: %s", b)
	}
}
func TestSettingsNativeLayout(t *testing.T) {
	a := newApp("")
	for _, tab := range []string{"外观", "AI 引擎"} {
		a.settingsTab = tab
		a.settingsOpen = true
		view := ui.NewTester(a.view, 760, 680)
		if view.Image().Bounds().Dx() != 760 {
			t.Fatal("invalid layout")
		}
		if os.Getenv("OMNICODE_SETTINGS_SCREENSHOT") != "" {
			name := "appearance"
			if tab == "AI 引擎" {
				name = "engines"
			}
			os.MkdirAll("artifacts", 0755)
			f, err := os.Create("artifacts/settings-" + name + ".png")
			if err != nil {
				t.Fatal(err)
			}
			png.Encode(f, view.Image())
			f.Close()
		}
	}
	a.prefs.Theme = "深色"
	a.applyAppearance()
	if a.theme.Text == a.theme.Background {
		t.Fatal("dark theme lacks contrast")
	}
}

func TestDeepSeekEndpointMigration(t *testing.T) {
	s, err := openProjectStore(filepath.Join(t.TempDir(), "cache.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	p, err := s.settings()
	if err != nil {
		t.Fatal(err)
	}
	if p.Models[0].BaseURL != "https://api.deepseek.com" {
		t.Fatal("missing default endpoint")
	}
	p.Models[0].BaseURL = ""
	custom := p.Models[0]
	custom.BaseURL = "https://my-proxy.example/v1"
	p.Models = append(p.Models, custom)
	if err = s.saveSettings(p); err != nil {
		t.Fatal(err)
	}
	got, err := s.settings()
	if err != nil {
		t.Fatal(err)
	}
	if got.Models[0].BaseURL != "https://api.deepseek.com" || got.Models[1].BaseURL != "" || got.Models[2].BaseURL != custom.BaseURL {
		t.Fatalf("incorrect endpoint migration: %+v", got.Models)
	}
}

func TestWorkspaceSettingsNavigation(t *testing.T) {
	a := newApp("")
	a.newFile()
	doc := a.current()
	v := ui.NewTester(a.view, 1100, 720)
	for _, label := range []string{"设置  ⌘ ,", "AI 引擎", "返回工作区"} {
		if err := v.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	if a.settingsOpen || a.current() != doc || a.settingsTab != "AI 引擎" {
		t.Fatal("settings navigation lost workspace state")
	}
	a.showSettings()
	v.Frame()
	v.Key(ui.Cmd, ui.KeyW)
	if a.settingsOpen || a.current() != doc {
		t.Fatal("closing settings closed the editor instead")
	}
}

func TestSettingsAndScheduleSharedNavigation(t *testing.T) {
	a := newApp("")
	v := ui.NewTester(a.view, 800, 520)
	for _, label := range []string{"设置  ⌘ ,", "AI 引擎", "定时任务", "设置  ⌘ ,", "切换侧栏", "切换侧栏", "文件浏览器"} {
		if err := v.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	if a.settingsOpen || a.schedules.open || !a.sidebar || a.settingsTab != "AI 引擎" {
		t.Fatal("shared navigation lost page state")
	}
}

func TestThemeSelectionAppliesAndPersistsBetweenFrames(t *testing.T) {
	a := newApp(t.TempDir())
	a.prefs.Theme = "跟随系统"
	a.applyAppearance()
	store, err := openProjectStore(filepath.Join(t.TempDir(), "settings.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.db.Close()
	a.projects = store
	a.settingsOpen = true
	a.settingsTab = "外观"
	v := ui.NewTester(a.view, 1000, 850)
	defer v.Close()
	current := "跟随系统"
	for _, choice := range []string{"深色", "浅色", "跟随系统"} {
		if err := v.Click("选择: " + current); err != nil {
			t.Fatal(err)
		}
		if err := v.Click(choice); err != nil {
			t.Fatal(err)
		}
		v.Frame()
		dark := choice == "深色" || choice == "跟随系统" && a.systemDark
		want := ui.Hex("#ffffff")
		if dark {
			want = ui.Hex("#202121")
		}
		if a.theme.Background != want {
			t.Fatalf("%s not applied: %v", choice, a.theme.Background)
		}
		saved, err := store.settings()
		if err != nil || saved.Theme != choice {
			t.Fatalf("%s not persisted: %s, %v", choice, saved.Theme, err)
		}
		current = choice
	}
}

func TestRetiredEngineMigration(t *testing.T) {
	root := t.TempDir()
	s, err := openProjectStore(filepath.Join(root, "cache.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	if _, err = s.settings(); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err = s.db.Execute(ctx, `INSERT OR REPLACE INTO settings(key,value) VALUES('preferences',?)`, `{"Engine":"pi-coding-agent","Theme":"深色"}`); err != nil {
		t.Fatal(err)
	}
	prefs, err := s.settings()
	if err != nil || prefs.Engine != builtinEngine || prefs.Theme != "深色" {
		t.Fatalf("settings migration failed: %v", err)
	}
	session := &aiSession{draft: "pending task", engine: legacyPiEngine}
	request, err := captureAIQueuedRequest(session, root, nil, prefs)
	if err != nil {
		t.Fatal(err)
	}
	session.applyStoredChat(root, "old", storedAIChat{Engine: legacyPiEngine, Draft: "unsent", Queue: []aiQueuedRequest{request}})
	if session.engine != builtinEngine || session.draft != "unsent" || !session.queue.Paused || len(session.queue.Items) != 1 || session.queue.Items[0].Config.Engine != builtinEngine || session.queue.Items[0].Task != "pending task" {
		t.Fatal("restored task must remain paused with its original text")
	}
	if err = s.initSchedules(); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Execute(ctx, `INSERT INTO scheduled_tasks(workspace,name,prompt,engine,cadence,clock,due) VALUES(?,?,?,?,?,?,?)`, root, "old", "review", legacyPiEngine, "每天", "09:00", 123); err != nil {
		t.Fatal(err)
	}
	if err = s.initSchedules(); err != nil {
		t.Fatal(err)
	}
	rows, err := s.db.Query(ctx, `SELECT due,engine,prompt FROM scheduled_tasks`)
	if err != nil || len(rows.Values) != 1 || rows.Values[0][0] != int64(123) || rows.Values[0][1] != builtinEngine || rows.Values[0][2] != "review" {
		t.Fatalf("schedule migration failed: %v", err)
	}

	before := time.Now().Unix()
	if _, err = s.db.Execute(ctx, `INSERT INTO scheduled_tasks(workspace,name,prompt,engine,cadence,clock,due,result) VALUES('a','marked','run',?,'每天','09:00',0,?),('b','paused','wait',?,'每天','09:00',0,'')`, builtinEngine, "原引擎已移除，请确认引擎后再启用", legacyPiEngine); err != nil {
		t.Fatal(err)
	}
	if err = s.initSchedules(); err != nil {
		t.Fatal(err)
	}
	rows, err = s.db.Query(ctx, `SELECT due,engine,result FROM scheduled_tasks WHERE name IN ('marked','paused') ORDER BY name`)
	if err != nil || len(rows.Values) != 2 || rows.Values[0][0].(int64) <= before || rows.Values[0][2] != "" || rows.Values[1][0] != int64(0) || rows.Values[1][1] != builtinEngine {
		t.Fatalf("unexpected schedule recovery: %v %v", rows, err)
	}
	if _, err = s.db.Execute(ctx, `UPDATE scheduled_tasks SET due=0 WHERE name='marked'`); err != nil {
		t.Fatal(err)
	}
	if err = s.initSchedules(); err != nil {
		t.Fatal(err)
	}
	rows, err = s.db.Query(ctx, `SELECT due FROM scheduled_tasks WHERE name='marked'`)
	if err != nil || len(rows.Values) != 1 || rows.Values[0][0] != int64(0) {
		t.Fatal("manual pause lost on restart")
	}
}
