package main

import (
	"strings"
	"testing"
)

func TestReadTextBytesHandlesChangesAfterStat(t *testing.T) {
	for _, tc := range []struct {
		text string
		size int64
	}{{"hello", 5}, {"short", 100}, {"grew after stat", 2}, {"", 0}, {"created", 0}} {
		got, err := readTextBytes(strings.NewReader(tc.text), tc.size)
		if err != nil || string(got) != tc.text {
			t.Fatalf("size=%d got=%q err=%v", tc.size, got, err)
		}
	}
	got, err := readTextBytes(strings.NewReader(strings.Repeat("x", maxFileSize+100)), 1)
	if err != nil || len(got) != maxFileSize+1 {
		t.Fatalf("growth bypassed limit: %d %v", len(got), err)
	}
}
