package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"omnicode/internal/ui"
)

func startupFakeCLI(t *testing.T, root, name string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > startup-arguments.txt\nprintf started > startup-marker\n"), 0700); err != nil {
		t.Fatal(err)
	}
	return path
}
func waitStartupDone(t *testing.T, a *app) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); a.ai.running; {
		a.drainAI()
		if time.Now().After(deadline) {
			t.Fatal("startup did not complete", a.ai.progress)
		}
		time.Sleep(time.Millisecond)
	}
}
func TestAISubmitPreparationIsAsyncAndCancelable(t *testing.T) {
	a := newApp(t.TempDir())
	a.prefs.Engine = "CodeBuddy CLI"
	a.prefs.BuddyPath = startupFakeCLI(t, a.root, "fake-cli")
	a.prefs.AIAccess = "完全控制"
	a.ai.draft = "first task"
	entered, exited := make(chan struct{}), make(chan struct{})
	a.ai.prepareReview = func(ctx context.Context, root, dir string, approval bool) (*aiReview, error) {
		close(entered)
		defer close(exited)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(3 * time.Second):
			return nil, errors.New("test watchdog: prepare was not canceled")
		}
	}
	t.Cleanup(func() {
		if a.ai.cancel != nil {
			a.ai.cancel()
		}
	})
	v := ui.NewTester(a.aiContent, 420, 680)
	if err := v.Click("Send message"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("prepare worker not entered")
	}
	select {
	case <-exited:
		t.Fatal("submit waited for preparation to exit")
	default:
	}
	if !a.ai.running || a.ai.progress != "正在准备项目…" {
		t.Fatal("preparation was not visible", a.ai.running, a.ai.progress)
	}
	if err := v.Click("Prompt text"); err != nil {
		t.Fatal(err)
	}
	v.Type("queued while preparing")
	if err := v.Click("加入任务队列"); err != nil {
		t.Fatal(err)
	}
	if len(a.ai.queue.Items) != 1 || a.ai.queue.Items[0].Task != "queued while preparing" {
		t.Fatal("queue input blocked")
	}
	if err := v.Click("Stop response"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-exited:
	case <-time.After(time.Second):
		t.Fatal("stop did not cancel prepare context")
	}
	waitStartupDone(t, a)
	if !a.ai.queue.Paused || len(a.ai.queue.Items) != 1 || a.ai.err == "" {
		t.Fatal("cancel lost queue/error state")
	}
	if _, err := os.Stat(filepath.Join(a.root, "startup-marker")); !os.IsNotExist(err) {
		t.Fatal("canceled preparation launched CLI", err)
	}
}
func TestAIStartupFreezesPreferencesAndExplicitContext(t *testing.T) {
	a := newApp(t.TempDir())
	a.prefs.Engine = "CodeBuddy CLI"
	a.prefs.BuddyPath = startupFakeCLI(t, a.root, "captured-cli")
	a.prefs.AIAccess = "完全控制"
	a.ai.draft = "captured task"
	d := contextDocument(t, a.root, "capture.go", "captured source")
	item, err := captureAIContext(a.root, d, false)
	if err != nil {
		t.Fatal(err)
	}
	if err = a.ai.context.Add(item); err != nil {
		t.Fatal(err)
	}
	entered, release := make(chan bool, 1), make(chan struct{})
	a.ai.prepareReview = func(ctx context.Context, root, dir string, approval bool) (*aiReview, error) {
		entered <- approval
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-release:
			return &aiReview{Root: root, Temp: dir, Work: root, Approval: approval}, nil
		}
	}
	t.Cleanup(func() {
		if a.ai.cancel != nil {
			a.ai.cancel()
		}
	})
	a.sendAI()
	select {
	case approval := <-entered:
		if approval {
			t.Fatal("captured access mode changed")
		}
	case <-time.After(time.Second):
		t.Fatal("prepare not entered")
	}
	a.prefs.Engine = "missing-engine"
	a.prefs.BuddyPath = "/does/not/exist"
	a.prefs.AIAccess = "修改前审批"
	a.ai.draft = "later draft"
	d.state.Buffer.Set("later source")
	a.ai.context.Attachments = []aiContextAttachment{}
	close(release)
	waitStartupDone(t, a)
	if a.ai.err != "" {
		t.Fatal("captured CLI preferences not used", a.ai.err)
	}
	args, err := os.ReadFile(filepath.Join(a.root, "startup-arguments.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(args), "captured task") || !strings.Contains(string(args), "captured source") || strings.Contains(string(args), "later source") || strings.Contains(string(args), "later draft") {
		t.Fatal("startup read mutable prompt/context", string(args))
	}
}

func TestAIStartupReviewSnapshotsKeepOpenDiffIdentity(t *testing.T) {
	for _, preparedDelivered := range []bool{true, false} {
		name := "prepared delivered"
		if !preparedDelivered {
			name = "prepared dropped"
		}
		t.Run(name, func(t *testing.T) {
			a := newApp(t.TempDir())
			p := a.ai.aiSession
			p.root = a.root
			p.running = true
			p.events = make(chan aiEvent, 2)
			prepared := &aiReview{Root: a.root, Work: a.root, Temp: t.TempDir(), Approval: true}
			var openDiffReview *aiReview
			if preparedDelivered {
				p.events <- aiEvent{review: prepared, progress: "prepared"}
				a.drainAI()
				openDiffReview = p.review
				if openDiffReview != prepared || !p.running {
					t.Fatal("prepared review was not exposed during execution")
				}
			}
			completed := *prepared
			completed.Changes = []aiChange{{Path: "changed.txt"}}
			p.events <- aiEvent{review: &completed, done: true}
			a.drainAI()
			if p.running || !p.pending() || p.review.Temp != prepared.Temp || len(p.review.Changes) != 1 || p.review.Changes[0].Path != "changed.txt" {
				t.Fatalf("completion failed to restore pending changes: %+v", p.review)
			}
			if preparedDelivered && p.review != openDiffReview {
				t.Fatal("completion detached already-open diff from its review")
			}
		})
	}
}
