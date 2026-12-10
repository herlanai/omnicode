package main

import (
	"encoding/json"
	"errors"
	"omnicode/internal/ui"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAIQueueImmutableContextConfigAndFreshHistory(t *testing.T) {
	root := t.TempDir()
	prefs := defaultPreferences()
	prefs.Models[0].APIKey = "do-not-persist"
	p := &aiSession{draft: "explain captured code", engine: "CodeBuddy CLI", selection: &aiSelection{File: "one.go", First: 1, Last: 1, Code: "old"}}
	d := newDocument("one.go", "old")
	d.path = filepath.Join(root, "one.go")
	attached, err := captureAIContext(root, d, false)
	if err != nil {
		t.Fatal(err)
	}
	p.context.Add(attached)
	request, err := captureAIQueuedRequest(p, root, d, prefs)
	if err != nil {
		t.Fatal(err)
	}
	p.selection.Code = "mutated"
	p.context.Attachments[0].Code = "changed"
	prefs.Models[0].Model = "different"
	prompt := request.prompt([]aiMessage{{"assistant", "completed predecessor answer"}})
	if !strings.Contains(prompt, "completed predecessor answer") || !strings.Contains(prompt, `"old"`) || strings.Contains(prompt, "mutated") || strings.Contains(prompt, "changed") {
		t.Fatal(prompt)
	}
	if request.Config.Models[0].Model == "different" {
		t.Fatal("configuration aliases live preferences")
	}
	data, _ := json.Marshal(request)
	if strings.Contains(string(data), "do-not-persist") {
		t.Fatal("credential persisted")
	}
	current := defaultPreferences()
	current.Models[0].APIKey = "current-key"
	resolved := request.preferences(current)
	if resolved.Models[0].APIKey != "current-key" || resolved.Engine != "CodeBuddy CLI" {
		t.Fatal("configuration restore failed")
	}
	current.Models[0].Model = "unrelated"
	if request.preferences(current).Models[0].APIKey != "" {
		t.Fatal("credential attached to different model")
	}
}
func TestAIQueueOrderingEditingAndRestartPause(t *testing.T) {
	var q aiTaskQueue
	for _, id := range []string{"a", "b", "c"} {
		if err := q.add(aiQueuedRequest{ID: id, Task: id, Config: aiQueueConfig{Engine: "CodeBuddy CLI", Access: "修改前审批"}, Root: "/project"}); err != nil {
			t.Fatal(err)
		}
	}
	q.move("c", -1)
	if q.Items[1].ID != "c" {
		t.Fatal("reorder")
	}
	q.edit("c", "edited")
	if q.Items[1].Task != "edited" {
		t.Fatal("edit")
	}
	if q.edit("c", " ") || q.move("a", -1) {
		t.Fatal("accepted invalid edit/move")
	}
	snapshot := q.snapshot()
	snapshot[0].Task = "alias"
	if q.Items[0].Task == "alias" {
		t.Fatal("snapshot aliased")
	}
	q.remove("b")
	data, _ := json.Marshal(q.snapshot())
	var items []aiQueuedRequest
	json.Unmarshal(data, &items)
	q.restore(items)
	if !q.Paused || len(q.Items) != 2 {
		t.Fatal("restart must pause pending requests")
	}
}
func TestAIQueueFailureApprovalAndProjectSwitchBlockAutostart(t *testing.T) {
	a := newApp(t.TempDir())
	p := a.ai.aiSession
	if p == nil {
		a.showAI()
		p = a.ai.aiSession
	}
	p.queue.Items = []aiQueuedRequest{{ID: "one", Task: "next", Config: aiQueueConfig{Engine: "CodeBuddy CLI", Access: "修改前审批"}, Root: a.root}}
	a.finishAIQueue(p, errors.New("stopped"))
	if !p.queue.Paused || p.running || len(p.queue.Items) != 1 {
		t.Fatal("failure launched queue")
	}
	p.queue.Paused = false
	p.review = &aiReview{Approval: true, Changes: []aiChange{{Path: "x"}}}
	a.finishAIQueue(p, nil)
	if !p.queue.Paused || p.running {
		t.Fatal("pending approval launched queue")
	}
	p.review = nil
	p.queue.Paused = false
	p.queue.Items[0].Root = filepath.Join(a.root, "other")
	if a.continueAIQueue(p, true) || p.running || !p.queue.Paused {
		t.Fatal("cross-project queued launch")
	}
}
func TestAIQueueVisibleReorderEditCancel(t *testing.T) {
	a := newApp(t.TempDir())
	a.showAI()
	p := a.ai.aiSession
	p.running = true
	for _, id := range []string{"first", "second"} {
		p.queue.add(aiQueuedRequest{ID: id, Task: id, Config: aiQueueConfig{Engine: "CodeBuddy CLI", Access: "修改前审批"}, Root: a.root})
	}
	v := ui.NewTester(func(c *ui.Context) { a.aiQueueView(c, p) }, 500, 260)
	defer v.Close()
	if err := v.Click("下移排队任务"); err != nil {
		t.Fatal(err)
	}
	if p.queue.Items[0].ID != "second" {
		t.Fatal("visible reorder did not act")
	}
	if err := v.Click("编辑排队任务"); err != nil {
		t.Fatal(err)
	}
	if err := v.Click("编辑排队任务内容"); err != nil {
		t.Fatal(err)
	}
	v.Key(ui.Cmd, ui.Key("a"))
	v.Type("edited second")
	if err := v.Click("保存排队任务"); err != nil {
		t.Fatal(err)
	}
	if p.queue.Items[0].Task != "edited second" || !p.queue.Paused {
		t.Fatal("inline edit failed")
	}
	if err := v.Click("移除排队任务"); err != nil {
		t.Fatal(err)
	}
	if len(p.queue.Items) != 1 || p.queue.Items[0].ID != "first" {
		t.Fatal("cancel wrong task")
	}
}
func TestAIQueueLocalEngineDispatchAndPersistence(t *testing.T) {
	engine := filepath.Join(t.TempDir(), "agent")
	if err := os.WriteFile(engine, []byte("#!/bin/sh\nsleep 0.02\nprintf 'local completed result'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	a := newApp(t.TempDir())
	a.showAI()
	p := a.ai.aiSession
	a.prefs.Engine = "CodeBuddy CLI"
	a.prefs.BuddyPath = engine
	a.prefs.AIAccess = "完全控制"
	store, err := openProjectStore(filepath.Join(t.TempDir(), "queue.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.db.Close()
	a.projects = store
	p.draft = "first"
	a.sendAI()
	if !p.running {
		t.Fatal(p.err)
	}
	p.draft = "second"
	a.sendAI()
	if len(p.queue.Items) != 1 || p.draft != "" {
		t.Fatal("running submit did not queue")
	}
	saved, err := store.loadAIChat(a.root, p.chatID)
	if err != nil || len(saved.Queue) != 1 {
		t.Fatalf("pending not persisted: %v %+v", err, saved)
	}
	deadline := time.Now().Add(3 * time.Second)
	for (p.running || len(p.queue.Items) > 0) && time.Now().Before(deadline) {
		a.drainAI()
		time.Sleep(5 * time.Millisecond)
	}
	if p.running || len(p.queue.Items) > 0 || len(p.messages) != 4 {
		t.Fatalf("queue not drained: running=%v items=%d messages=%v error=%s", p.running, len(p.queue.Items), p.messages, p.err)
	}
	restored := &aiSession{}
	restored.applyStoredChat(a.root, p.chatID, saved)
	if len(restored.queue.Items) != 1 || !restored.queue.Paused || restored.running {
		t.Fatal("restart resumed queue automatically")
	}
}

func TestAIQueueRejectsInvalidRestoresAndDoesNotElevatePermission(t *testing.T) {
	valid := aiQueuedRequest{ID: "valid", Task: "task", Root: "/project", Config: aiQueueConfig{Engine: "CodeBuddy CLI", Access: "完全控制"}}
	var q aiTaskQueue
	bad := valid
	bad.ID = "bad"
	bad.Root = "relative"
	huge := valid
	huge.ID = "huge"
	huge.Task = strings.Repeat("x", (64<<10)+1)
	q.restore([]aiQueuedRequest{valid, valid, bad, huge})
	if len(q.Items) != 1 || !q.Paused {
		t.Fatal("invalid or duplicate restored task survived")
	}
	current := defaultPreferences()
	current.AIAccess = "修改前审批"
	if got := valid.preferences(current).AIAccess; got != "修改前审批" {
		t.Fatal("continue escalated current permission", got)
	}
	q.Items = nil
	q.Paused = true
	q.Reason = "stale"
	if err := q.add(valid); err != nil {
		t.Fatal(err)
	}
	if q.Paused || q.Reason != "" {
		t.Fatal("new queue inherited stale pause")
	}
}

func TestAIQueueActualFailureAndStopKeepPending(t *testing.T) {
	for _, stopped := range []bool{false, true} {
		t.Run(map[bool]string{false: "failure", true: "stop"}[stopped], func(t *testing.T) {
			engine := filepath.Join(t.TempDir(), "agent")
			script := "#!/bin/sh\nprintf 'failed'; exit 3\n"
			if stopped {
				script = "#!/bin/sh\nprintf 'started'; exec sleep 30\n"
			}
			if err := os.WriteFile(engine, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			a := newApp(t.TempDir())
			a.showAI()
			p := a.ai.aiSession
			a.prefs.Engine = "CodeBuddy CLI"
			a.prefs.BuddyPath = engine
			a.prefs.AIAccess = "完全控制"
			p.draft = "first"
			a.sendAI()
			if !p.running {
				t.Fatal(p.err)
			}
			p.draft = "must remain pending"
			a.sendAI()
			if len(p.queue.Items) != 1 {
				t.Fatal("not queued")
			}
			if stopped {
				p.queue.pause("已停止")
				p.cancel()
			}
			deadline := time.Now().Add(3 * time.Second)
			for p.running && time.Now().Before(deadline) {
				a.drainAI()
				time.Sleep(5 * time.Millisecond)
			}
			if p.running || len(p.queue.Items) != 1 || !p.queue.Paused || len(p.messages) != 2 {
				t.Fatalf("unsafe continuation running=%v queue=%+v messages=%d", p.running, p.queue, len(p.messages))
			}
		})
	}
}

func TestAIQueueClosedStoreNeverStartsAndRestoresDraft(t *testing.T) {
	engineDir := t.TempDir()
	engine, marker := filepath.Join(engineDir, "agent"), filepath.Join(engineDir, "executed")
	if err := os.WriteFile(engine, []byte("#!/bin/sh\nprintf launched > '"+marker+"'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	a := newApp(t.TempDir())
	a.showAI()
	p := a.ai.aiSession
	a.prefs.Engine = "CodeBuddy CLI"
	a.prefs.BuddyPath = engine
	a.prefs.AIAccess = "完全控制"
	store, err := openProjectStore(filepath.Join(t.TempDir(), "queue.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	a.projects = store
	p.draft = "queued task"
	if !a.enqueueAI(p) {
		t.Fatal(p.err)
	}
	p.draft = "unfinished composer draft"
	p.selection = &aiSelection{File: "draft.go", First: 1, Last: 1, Code: "draft"}
	store.db.Close()
	if a.continueAIQueue(p, true) || p.running {
		t.Fatal("started despite failed durable checkpoint")
	}
	if len(p.queue.Items) != 1 || !p.queue.Paused || len(p.messages) != 0 || p.draft != "unfinished composer draft" || p.selection == nil || p.selection.Code != "draft" {
		t.Fatalf("rollback lost state: %+v", p)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("CLI executed with closed store", err)
	}
	if p.events != nil || p.cancel != nil || p.storageErr == "" {
		t.Fatal("failed launch retained runnable state")
	}
}
func TestAIQueueLaunchPersistsDequeueAndComposerTogether(t *testing.T) {
	engine := filepath.Join(t.TempDir(), "agent")
	os.WriteFile(engine, []byte("#!/bin/sh\nprintf reply\n"), 0700)
	a := newApp(t.TempDir())
	a.showAI()
	p := a.ai.aiSession
	a.prefs.Engine = "CodeBuddy CLI"
	a.prefs.BuddyPath = engine
	a.prefs.AIAccess = "完全控制"
	store, err := openProjectStore(filepath.Join(t.TempDir(), "queue.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.db.Close()
	a.projects = store
	p.draft = "queued"
	if !a.enqueueAI(p) {
		t.Fatal(p.err)
	}
	p.draft = "still editing"
	if !a.continueAIQueue(p, true) {
		t.Fatal(p.err)
	}
	stored, err := store.loadAIChat(a.root, p.chatID)
	if err != nil {
		t.Fatal(err)
	}
	if !stored.Running || len(stored.Queue) != 0 || stored.Draft != "still editing" || len(stored.Messages) != 2 {
		t.Fatalf("launch not atomically persisted: %+v", stored)
	}
	deadline := time.Now().Add(3 * time.Second)
	for p.running && time.Now().Before(deadline) {
		a.drainAI()
		time.Sleep(5 * time.Millisecond)
	}
	if p.running {
		p.cancel()
		t.Fatal("local engine did not finish")
	}
}
func TestAIQueueScheduledSessionRetainedWhilePending(t *testing.T) {
	a := newApp(t.TempDir())
	a.showAI()
	p := a.ai.aiSession
	store, err := openProjectStore(filepath.Join(t.TempDir(), "queue.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.db.Close()
	a.projects = store
	p.scheduleID = 42
	p.root = a.root
	p.chatID = "schedule-test"
	p.running = true
	p.messages = []aiMessage{{"user", "scheduled"}, {"assistant", "completed"}}
	p.queue.Items = []aiQueuedRequest{{ID: "followup", Task: "later", Root: a.root, Config: aiQueueConfig{Engine: "CodeBuddy CLI", Access: "修改前审批"}}}
	p.queue.pause("manual pause")
	p.events = make(chan aiEvent, 1)
	p.events <- aiEvent{done: true}
	a.newAITab()
	a.drainAISession(p)
	found := false
	for _, tab := range a.ai.tabs {
		found = found || tab == p
	}
	if !found || len(p.queue.Items) != 1 || p.running {
		t.Fatal("background scheduled session dropped its pending queue")
	}
}
