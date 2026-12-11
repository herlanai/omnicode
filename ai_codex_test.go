package main

import (
	"context"
	"omnicode/internal/ui"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCodexComposerSend(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CODEX_HOME", dir)
	if err := os.WriteFile(filepath.Join(dir, "models_cache.json"), []byte(`{"models":[{"slug":"test-model","visibility":"list","supported_reasoning_levels":[{"effort":"high"}]},{"slug":"hidden","visibility":"hide"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "codex")
	if err := os.WriteFile(path, []byte(`#!/bin/sh
case "$*" in
 *"--sandbox workspace-write --model test-model -c model_reasoning_effort=high -") ;;
 *) exit 2 ;;
esac
grep -q 'composer request' || exit 3
echo '{"type":"item.completed","item":{"type":"agent_message","text":"received test reply"}}'
echo '{"type":"turn.completed"}'
`), 0700); err != nil {
		t.Fatal(err)
	}
	a := newApp(t.TempDir())
	a.prefs.Engine = codexEngine
	a.prefs.CodexPath = path
	a.prefs.AIAccess = "完全控制"
	v := ui.NewTester(a.aiContent, 360, 620)
	defer v.Close()
	for _, pair := range [][2]string{{"选择模型", "test-model"}, {"推理强度", "高"}} {
		if err := v.Click(pair[0]); err != nil {
			t.Fatal(err)
		}
		for _, label := range v.Menu() {
			if label == "hidden" || label == "低" {
				t.Fatal(label)
			}
		}
		if err := v.ChooseMenuItem(pair[1]); err != nil {
			t.Fatal(err, v.Menu())
		}
		v.Frame()
	}
	v.Type("composer request")
	if err := v.Click("Send message"); err != nil {
		t.Fatal(err)
	}
	for until := time.Now().Add(4 * time.Second); a.ai.running && time.Now().Before(until); {
		a.drainAI()
		v.Frame()
		time.Sleep(time.Millisecond * 10)
	}
	if a.ai.err != "" || !v.HasText("received test reply") {
		t.Fatalf("%s %+v %q %+v", a.ai.err, a.ai.choice, a.ai.draft, a.ai.messages)
	}
}
func TestCodexQueueAndReadOnly(t *testing.T) {
	prefs := defaultPreferences()
	prefs.CodexPath = "/bin/echo"
	p := &aiSession{engine: codexEngine, choice: aiChoice{"example", "low"}, draft: "request"}
	q, err := captureAIQueuedRequest(p, t.TempDir(), nil, prefs)
	if err != nil {
		t.Fatal(err)
	}
	p.choice.Effort = "high"
	if err = q.validate(); err != nil {
		t.Fatal(err)
	}
	args, _, err := aiCommandForAccess(q.preferences(prefs), "task", "", "", true)
	if err != nil || !strings.Contains(strings.Join(args, " "), "--sandbox read-only --model example -c model_reasoning_effort=low") {
		t.Fatal(args, err)
	}
	s := aiEventStream{ctx: context.Background(), codex: true}
	if _, err = s.Write([]byte(`{"type":"turn.failed","error":{"message":"login required"}}`)); err != nil {
		t.Fatal(err)
	}
	if err = s.flush(); err == nil || !strings.Contains(err.Error(), "login required") {
		t.Fatal(err)
	}
}
