package main

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrepareAIReviewContextCancelledBeforePreparation(t *testing.T) {
	for _, approval := range []bool{false, true} {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		temp := filepath.Join(t.TempDir(), "not-created")
		review, err := prepareAIReviewContext(ctx, t.TempDir(), temp, approval)
		if review != nil || !errors.Is(err, context.Canceled) {
			t.Fatalf("review=%v error=%v", review, err)
		}
		if _, err = os.Stat(temp); !os.IsNotExist(err) {
			t.Fatal("cancelled preparation created files", err)
		}
	}
}

type cancelAIRead struct {
	cancel         context.CancelFunc
	reads, maxRead int
}

func (r *cancelAIRead) Read(p []byte) (int, error) {
	r.reads++
	if len(p) > r.maxRead {
		r.maxRead = len(p)
	}
	for i := range p {
		p[i] = 'x'
	}
	if r.reads == 2 {
		r.cancel()
	}
	return len(p), nil
}

func TestCopyAIFileContextCancelsWithinLargeFile(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	src := &cancelAIRead{cancel: cancel}
	path := filepath.Join(t.TempDir(), "partial")
	if err := copyAIFileContext(ctx, path, src, 0600); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if src.reads != 2 || src.maxRead > 32*1024 {
		t.Fatalf("unbounded copy: %+v", src)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("partial copy retained", err)
	}
}

func TestWalkAIFilesContextStopsBetweenEntries(t *testing.T) {
	root := t.TempDir()
	put(t, filepath.Join(root, "a"), "a")
	put(t, filepath.Join(root, "b"), "b")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	visits := 0
	err := walkAIFilesContext(ctx, root, map[string]bool{}, func(_ *os.Root, _ string, _ fs.FileInfo) error { visits++; cancel(); return nil })
	if !errors.Is(err, context.Canceled) || visits != 1 {
		t.Fatalf("visits=%d error=%v", visits, err)
	}
}

func TestPrepareAIReviewContextPreservesIsolatedSnapshot(t *testing.T) {
	for _, approval := range []bool{false, true} {
		root, temp := t.TempDir(), t.TempDir()
		data := strings.Repeat("data\r\n", 12000)
		path := filepath.Join(root, "source")
		if err := os.WriteFile(path, []byte(data), 0750); err != nil {
			t.Fatal(err)
		}
		review, err := prepareAIReviewContext(context.Background(), root, temp, approval)
		if err != nil {
			t.Fatal(err)
		}
		if review.Baseline["source"].mode != 0750 {
			t.Fatal("source permissions lost")
		}
		baseline := filepath.Join(temp, "baseline", "source")
		b, err := os.ReadFile(baseline)
		if err != nil || string(b) != data {
			t.Fatal("baseline mismatch", err)
		}
		if approval {
			b, err = os.ReadFile(filepath.Join(review.Work, "source"))
			if err != nil || string(b) != data {
				t.Fatal("approval copy mismatch", err)
			}
			if review.Work == root {
				t.Fatal("approval writes original workspace")
			}
		}
		changes, err := review.scan()
		if err != nil || len(changes) != 0 {
			t.Fatal("snapshot sees phantom changes", changes, err)
		}
	}
}
