package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestLocalPiDiscoveryAndGit(t *testing.T) {
	a := newApp(t.TempDir())
	dir := t.TempDir()
	cli := filepath.Join(dir, "pi")
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("PI_CODING_AGENT_DIR", t.TempDir())
	a.prefs.PiPath = cli
	if slices.Contains(a.availableEngines(), piEngine) {
		t.Fatal("absent Pi advertised")
	}
	a.ai.engine = piEngine
	a.ai.draft = "keep me"
	a.sendAI()
	if a.ai.running || a.ai.draft != "keep me" || !strings.Contains(a.ai.err, "Pi") {
		t.Fatal("missing Pi consumed task")
	}
	script := `#!/bin/sh
case "$*" in
 *"--mode json --no-session --no-extensions --tools read,grep,find,ls --thinking high"*) ;;
 *) exit 1;;
esac
grep -q git-review.json || exit 2
test -s git-review.json || exit 3
echo '{"type":"message_update","assistantMessageEvent":{"type":"text_delta","delta":"feat: local Pi"}}'
`
	if err := os.WriteFile(cli, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	a.prefs.PiPath = ""
	if !slices.Contains(a.availableEngines(), piEngine) {
		t.Fatal("PATH install missing")
	}
	a.ai.choice.Effort = "high"
	prefs := a.gitAIPreferences()
	if prefs.Engine != piEngine || prefs.validate() != nil {
		t.Fatal("Pi not selected")
	}
	for _, commit := range []bool{false, true} {
		text, err := runGitSnapshotAI(context.Background(), prefs, a.root, GitReviewSnapshot{}, commit, "", func(aiEvent) {})
		if err != nil || text != "feat: local Pi" {
			t.Fatalf("commit=%v %q %v", commit, text, err)
		}
	}
	a.prefs.PiPath = filepath.Join(dir, "missing")
	if _, _, err := piCommand(a.prefs, "prompt", false); err == nil {
		t.Fatal("missing explicit path fell back to PATH")
	}
	if err := os.Chmod(cli, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := localPi(cli); err == nil {
		t.Fatal("non-executable accepted")
	}
}

func TestLocalPiIntegration(t *testing.T) {
	cli := os.Getenv("OMNICODE_TEST_PI_CLI")
	if cli == "" {
		t.Skip("optional real local Pi CLI")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer local-test-key" {
			t.Error("Pi did not use local credentials")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, `data: {"id":"test","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"role":"assistant","content":"OK"},"finish_reason":null}]}

data: {"id":"test","object":"chat.completion.chunk","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}

data: [DONE]

`)
	}))
	defer server.Close()
	dir := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PI_CODING_AGENT_DIR", dir)
	t.Setenv("PI_SKIP_VERSION_CHECK", "1")
	for name, data := range map[string]string{
		"models.json":   fmt.Sprintf(`{"providers":{"testlocal":{"baseUrl":"%s/v1","api":"openai-completions","apiKey":"local-test-key","models":[{"id":"testmodel","name":"testmodel"}]}}}`, server.URL),
		"settings.json": `{"defaultProvider":"testlocal","defaultModel":"testmodel"}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	p := defaultPreferences()
	p.Engine, p.PiPath = piEngine, cli
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out, err := runGitSnapshotAI(ctx, p, t.TempDir(), GitReviewSnapshot{}, true, "", func(aiEvent) {})
	if err != nil || strings.TrimSpace(out) != "OK" {
		t.Fatalf("Pi: %q %v", out, err)
	}
}
