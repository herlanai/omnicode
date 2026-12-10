package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestBrandingProfileCompatibility(t *testing.T) {
	dir := t.TempDir()
	path, err := projectStorePath(dir)
	if err != nil || path != filepath.Join(dir, "omnicode", "cache.sqlite") {
		t.Fatalf("new profile: %q %v", path, err)
	}
	legacy := filepath.Join(dir, "Omnicode", "cache.sqlite")
	if err := os.MkdirAll(filepath.Dir(legacy), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	path, err = projectStorePath(dir)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "existing" {
		t.Fatalf("legacy profile lost: %q %v", path, err)
	}
}

func TestBrandingLegacyEngineCompatibility(t *testing.T) {
	s, err := openProjectStore(filepath.Join(t.TempDir(), "cache.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	old := defaultPreferences()
	old.Engine = "Omnicode"
	old.EditorFont = "Menlo"
	data, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Execute(context.Background(), "INSERT INTO settings(key,value) VALUES('preferences', ?)", string(data)); err != nil {
		t.Fatal(err)
	}
	got, err := s.settings()
	if err != nil || got.Engine != "omnicode" || got.EditorFont != "Menlo" {
		t.Fatalf("legacy preferences: %+v %v", got, err)
	}
	p := &aiSession{}
	p.applyStoredChat(t.TempDir(), "old-chat", storedAIChat{Engine: "Omnicode", Draft: "unsent"})
	if p.engine != "omnicode" || p.draft != "unsent" {
		t.Fatal("legacy chat did not retain its engine/draft")
	}
}
