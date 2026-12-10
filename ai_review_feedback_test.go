package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAIReviewFeedbackPreservesApprovalAndSnapshot(t *testing.T) {
	root := t.TempDir()
	temp := t.TempDir()
	change := aiChange{Path: "main.go", Before: &aiFile{Data: []byte("before\n"), Mode: 0644}, After: &aiFile{Data: []byte("candidate\n"), Mode: 0644}}
	if err := os.WriteFile(filepath.Join(root, change.Path), change.Before.Data, 0644); err != nil {
		t.Fatal(err)
	}
	r := &aiReview{Root: root, Temp: temp, Approval: true, Changes: []aiChange{change}}
	p := &aiSession{review: r, draft: "Existing instructions"}
	if err := stageAIReviewFeedback(p, r, change, aiFeedbackRegions(change)[0], "保留接口兼容"); err != nil {
		t.Fatal(err)
	}
	if p.review != r || len(r.Changes) != 1 || !p.pending() || p.running {
		t.Fatal("feedback changed approval or started a task")
	}
	if _, err := os.Stat(temp); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(root, change.Path)); err != nil || string(data) != "before\n" {
		t.Fatalf("original changed: %q %v", data, err)
	}
	p.discardChanges()
	for _, part := range []string{"Existing instructions", "main.go", "before", "candidate", "保留接口兼容"} {
		if !strings.Contains(p.draft, part) {
			t.Fatalf("snapshot missing %q after review removal", part)
		}
	}
	if !p.dirty || !p.focusPrompt {
		t.Fatal("draft not marked for display/persistence")
	}
}

func TestAIReviewFeedbackRejectsStaleAndInvalid(t *testing.T) {
	change := aiChange{Path: "a", After: &aiFile{Data: []byte("new")}}
	for _, test := range []string{"running", "review replaced", "file removed", "version changed", "empty", "forged region"} {
		t.Run(test, func(t *testing.T) {
			r := &aiReview{Approval: true, Changes: []aiChange{change}}
			p := &aiSession{review: r, draft: "keep"}
			region := aiFeedbackRegions(change)[0]
			feedback := "fix"
			switch test {
			case "running":
				p.running = true
			case "review replaced":
				p.review = &aiReview{}
			case "file removed":
				r.Changes = nil
			case "version changed":
				r.Changes = []aiChange{{Path: "a", After: &aiFile{Data: []byte("other")}}}
			case "empty":
				feedback = "  "
			case "forged region":
				region.NewStart = 999
			}
			if err := stageAIReviewFeedback(p, r, change, region, feedback); err == nil {
				t.Fatal("invalid feedback accepted")
			}
			if p.draft != "keep" || p.dirty {
				t.Fatal("invalid feedback changed draft")
			}
		})
	}
}

func TestAIReviewFeedbackBoundsAndRegions(t *testing.T) {
	change := aiChange{Path: "a", Before: &aiFile{Data: []byte("a\nb\nc\n")}, After: &aiFile{Data: []byte("a\nB\nc\n")}}
	regions := aiFeedbackRegions(change)
	if len(regions) != 1 || regions[0].Before != "b" || regions[0].After != "B" || regions[0].OldStart != 1 || regions[0].NewEnd != 2 {
		t.Fatalf("wrong exact hunk: %+v", regions)
	}
	change.After.Data = []byte(strings.Repeat("中文", 10000))
	regions = aiFeedbackRegions(change)
	if len(regions) == 0 || !regions[0].Truncated || len(regions[0].After) > 8192 {
		t.Fatal("unbounded large hunk")
	}
	deleted := aiFeedbackRegions(aiChange{Path: "removed", Before: &aiFile{Data: []byte("deleted\n")}})
	if len(deleted) == 0 || !strings.Contains(deleted[0].Before, "deleted") || deleted[0].After != "" {
		t.Fatalf("deleted snapshot missing: %+v", deleted)
	}
}

func TestAIReviewFeedbackKeepsConflictProtectionAndSelectedHunk(t *testing.T) {
	root := t.TempDir()
	change := aiChange{Path: "file", Before: &aiFile{Data: []byte("old\nkeep\nsecond\n"), Mode: 0644}, After: &aiFile{Data: []byte("new\nkeep\nSECOND\n"), Mode: 0644}}
	regions := aiFeedbackRegions(change)
	if len(regions) != 2 {
		t.Fatalf("expected selectable distinct hunks: %+v", regions)
	}
	r := &aiReview{Root: root, Approval: true, Changes: []aiChange{change}}
	p := &aiSession{review: r}
	if err := os.WriteFile(filepath.Join(root, "file"), []byte("external edit"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := stageAIReviewFeedback(p, r, change, regions[1], "修复第二段"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p.draft, "SECOND") || strings.Contains(p.draft, `"before": "old"`) {
		t.Fatal("wrong selected hunk snapshot")
	}
	if err := checkAIChange(root, r.Changes[0]); err == nil {
		t.Fatal("feedback bypassed original file conflict protection")
	}
	if p.running || !p.pending() {
		t.Fatal("feedback bypassed pending review gate")
	}
}
