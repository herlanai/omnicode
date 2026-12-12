package main

import (
	"context"
	"fmt"
	"omnicode/internal/ui"
	"strings"
	"testing"
	"time"
)

func TestGitChangesInteraction(t *testing.T) {
	_, repo := gitTestRepo(t)
	paths := []string{"api/a.go", "api/b.go", "web/a.go"}
	for _, path := range paths {
		gitWrite(t, repo.Path, path, "original\n")
	}
	gitMust(t, repo.Path, "add", ".")
	gitMust(t, repo.Path, "commit", "-m", "base")
	for _, path := range paths {
		gitWrite(t, repo.Path, path, "changed\n")
	}
	a := newApp(repo.Path)
	p := &a.git
	p.root = repo.Path
	p.visible = true
	p.next = time.Now().Add(time.Hour)
	p.state, _ = readRepository(context.Background(), repo.Path)
	v := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.theme); a.tickGit(c); a.gitContent(c) }, 980, 720)
	defer v.Close()
	click := func(label string) {
		t.Helper()
		if err := v.Click(label); err != nil {
			t.Fatal(err, v.Texts())
		}
		for until := time.Now().Add(5 * time.Second); p.busy && time.Now().Before(until); {
			time.Sleep(10 * time.Millisecond)
			v.Frame()
		}
		if p.err != "" || p.busy {
			t.Fatalf("%s: %s busy=%v", label, p.err, p.busy)
		}
	}
	click("查看更改 api/a.go")
	click("下一个文件")
	if p.filePath != "api/b.go" || p.added != 1 || p.removed != 1 {
		t.Fatal(p.filePath, p.added, p.removed)
	}
	click("选择更改文件 api/a.go")
	click("选择更改文件 api/b.go")
	click("暂存选中的 2 项")
	if !p.staged || p.filePath != "api/b.go" || p.diff == nil {
		t.Fatal("lost preview", p.selection)
	}
	staged := func() string { return strings.TrimSpace(gitMust(t, repo.Path, "diff", "--cached", "--name-only")) }
	if got := staged(); got != "api/a.go\napi/b.go" {
		t.Fatal(got)
	}
	if err := v.RightClick("查看已暂存 api/a.go"); err != nil {
		t.Fatal(err)
	}
	if !v.HasText("取消暂存此文件") {
		t.Fatal(v.Menu())
	}
	v.CloseMenu()
	click("全部取消暂存")
	p.advanced.fileQuery = "WEB/"
	v.Frame()
	click("暂存筛选结果")
	if got := staged(); got != "web/a.go" {
		t.Fatal(got)
	}
	click("清除文件筛选")
	click("展开或折叠更改")
	if _, ok := v.Find("查看更改 api/a.go"); ok {
		t.Fatal("collapsed file remains visible")
	}
}

func TestGitLongChangesList(t *testing.T) {
	for _, width := range []int{220, 360} {
		a := newApp("")
		for i := range 80 {
			a.git.state.Files = append(a.git.state.Files, repositoryFile{Path: fmt.Sprintf("nested/long-directory-name/%03d.go", i), Index: " ", Worktree: "M"})
		}
		v := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.theme); a.gitChangesPanel(c) }, width, 580)
		a.git.filePath = a.git.state.Files[79].Path
		a.git.revealFile = true
		v.Frame()
		for _, label := range []string{"查看更改 " + a.git.filePath, "提交后推送", "AI 生成提交说明"} {
			r, ok := v.Find(label)
			if !ok || r.H <= 0 || r.W <= 0 || r.X < 0 || r.X+r.W > float32(width)+1 || r.Y+r.H > 581 {
				t.Fatalf("width %d: %s outside panel: %+v", width, label, r)
			}
		}
		v.Close()
	}
}
