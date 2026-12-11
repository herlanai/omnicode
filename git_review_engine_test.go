package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReviewUsesSelectedBuiltinEngine(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer review-key" {
			t.Error("review did not use configured key")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"review-ok\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	defer server.Close()
	for _, scope := range []string{"current-file", "all"} {
		t.Run(scope, func(t *testing.T) {
			a := newApp(t.TempDir())
			a.prefs.Engine = "CodeBuddy CLI"
			a.prefs.BuddyPath = "/nonexistent/codebuddy"
			a.prefs.Models[0].APIKey = "review-key"
			a.prefs.Models[0].BaseURL = server.URL
			a.ai.engine = builtinEngine
			r := &gitReviewUI{root: a.root, scope: scope, fileSnapshot: &GitReviewSnapshot{Scope: scope, Files: []GitReviewFile{{Path: "file.go", Diff: "package main"}}}}
			a.startGitReview(r)
			defer r.cancel()
			// Subsequent UI choices must not change the running review's engine.
			a.ai.engine = "DSH"
			if r.engine != builtinEngine {
				t.Fatalf("review captured %q", r.engine)
			}
			var output strings.Builder
			timer := time.NewTimer(10 * time.Second)
			defer timer.Stop()
			for {
				select {
				case ev := <-r.events:
					output.WriteString(ev.text)
					if ev.done {
						if ev.err != nil || output.String() != "review-ok" {
							t.Fatalf("result %q: %v", output.String(), ev.err)
						}
						return
					}
				case <-timer.C:
					t.Fatal("review did not complete")
				}
			}
		})
	}
}

func TestGitActionsFollowComposerAtLaunch(t *testing.T) {
	_, project := gitTestRepo(t)
	gitWrite(t, project.Path, "main.go", "package main\n")
	gitMust(t, project.Path, "add", "main.go")
	gitMust(t, project.Path, "commit", "-m", "base")
	gitWrite(t, project.Path, "main.go", "package main\n// staged_marker\n")
	gitMust(t, project.Path, "add", "main.go")
	gitWrite(t, project.Path, "main.go", "package main\n// unstaged_marker\n")
	a := newApp(project.Path)
	a.prefs.Engine = "CodeBuddy CLI"
	a.prefs.BuddyPath = "/nonexistent/codebuddy"
	a.prefs.CodexPath = filepath.Join(t.TempDir(), "codex")
	t.Setenv("CODEX_HOME", t.TempDir())
	script := `#!/bin/sh
set -e
grep -q staged_marker git-review.json
case "$*" in
 *"--sandbox read-only --model git-model -c model_reasoning_effort=high -")
 grep -q 'Conventional Commits'
 if grep -q unstaged_marker git-review.json; then exit 5; fi
 result="feat: staged only";;
 *"--sandbox read-only --model review-model -c model_reasoning_effort=low -")
 grep -q 'Review only'
 grep -q reviewRules git-review.json
 result="reviewed";;
 *) exit 7;;
esac
printf '{"type":"item.completed","item":{"type":"agent_message","text":"%s"}}\n' "$result"
echo '{"type":"turn.completed"}'
`
	if err := os.WriteFile(a.prefs.CodexPath, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	a.ai.engine = codexEngine
	a.ai.choice = aiChoice{"git-model", "high"}
	a.gitGenerateMessage()
	a.ai.engine = "DSH"
	a.ai.choice = aiChoice{}
	ev := waitGitEvent(t, a)
	if ev.err != nil || ev.draft != "feat: staged only" {
		t.Fatalf("commit %q: %v", ev.draft, ev.err)
	}
	r := &gitReviewUI{root: project.Path, scope: "staged", engine: "DSH", ocr: true}
	a.ai.engine = codexEngine
	a.ai.choice = aiChoice{"review-model", "low"}
	a.startGitReview(r)
	defer r.cancel()
	a.ai.engine = "DSH"
	var output strings.Builder
	timer := time.NewTimer(10 * time.Second)
	defer timer.Stop()
	for {
		select {
		case e := <-r.events:
			output.WriteString(e.text)
			if e.done {
				if e.err != nil || output.String() != "reviewed" {
					t.Fatalf("review %q: %v", output.String(), e.err)
				}
				return
			}
		case <-timer.C:
			t.Fatal("review timed out")
		}
	}
}

func TestGitAIProfileAndFallback(t *testing.T) {
	a := newApp(t.TempDir())
	a.prefs.Engine = "DSH"
	a.ai.engine = builtinEngine
	a.ai.choice = aiChoice{Model: profileID(a.prefs.Models[1])}
	prefs := a.gitAIPreferences()
	a.prefs.Models[1].Model = "changed"
	if prefs.DefaultModel != 1 || prefs.Models[1].Model == "changed" || a.prefs.DefaultModel != 0 {
		t.Fatal("profile snapshot was not isolated")
	}
	a.ai.aiSession = nil
	if p := a.gitAIPreferences(); p.Engine != "DSH" || p.choice != (aiChoice{}) {
		t.Fatal("missing global fallback")
	}
}
