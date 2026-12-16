package main

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"omnicode/internal/ui"
)

func TestGlobalSearchResultsLayout(t *testing.T) {
	const query = "user_member_upgrade"
	a := newApp(t.TempDir())
	defer a.closeGit()
	defer a.closeIntelligence()
	name := "services/members/handlers/" + strings.Repeat("long_package/", 6) + "upgrade.py"
	path := filepath.Join(a.root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	var src strings.Builder
	for i := 1; i <= 120; i++ {
		if i == 1 {
			src.WriteString("await user_member_upgrade(member_id, level=1)  # " + strings.Repeat("更新会员信息", 30) + "\n")
			continue
		}
		fmt.Fprintf(&src, "await user_member_upgrade(member_id, level=%d)\n", i)
	}
	put(t, path, src.String())
	a.openGlobalSearch()
	v := ui.NewTester(a.view, 800, 680)
	defer v.Close()
	v.Type(query)
	for end := time.Now().Add(5 * time.Second); a.contentSearch.busy && time.Now().Before(end); {
		time.Sleep(15 * time.Millisecond)
		v.Frame()
	}
	if len(a.contentSearch.hits) != 100 {
		t.Fatalf("results=%d query=%q", len(a.contentSearch.hits), a.query)
	}
	if dest := os.Getenv("OMNICODE_SEARCH_PREVIEW"); dest != "" {
		f, err := os.Create(dest)
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, v.Image())
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, w := range []int{1100, 800, 1440} {
		v.SetSize(w, 680)
		first := a.contentSearch.hits[0]
		row, ok := v.Find(contentHitLabel(first))
		snippet, visible := v.Find(first.Snippet)
		if !ok || row.H < 44 || !visible || snippet.H < 24 || snippet.Y < row.Y || snippet.Y+snippet.H > row.Y+row.H+1 {
			t.Fatalf("width %d row=%+v snippet=%+v", w, row, snippet)
		}
	}
	last := a.contentSearch.hits[99]
	v.Scroll(560, 380, 0, 20000)
	r, ok := v.Find(last.Snippet)
	if !ok || r.H < 12 {
		t.Fatalf("last hit not visible: %+v", r)
	}
	v.ClickAt(r.X+6, r.Y+r.H/2)
	waitForOpens(t, a)
	if a.current() == nil || a.current().state.SelectedText() != query || a.current().state.Selection().Start() != last.Start {
		t.Fatal("wrong selection after clicking last match")
	}
}
