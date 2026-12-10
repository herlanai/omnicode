package main

import (
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"omnicode/internal/ui"
)

func TestTitlebarActionsStayAtRightEdge(t *testing.T) {
	for _, width := range []int{800, 1000, 1440, 1920} {
		a := newApp("")
		v := ui.NewTester(a.view, width, 780)
		ai, ok := v.Find("打开 AI 对话")
		terminal, tok := v.Find("切换终端  Ctrl+`")
		if !ok || !tok || math.Abs(float64(ai.X+ai.W-float32(width-10))) > 1 || math.Abs(float64(ai.X-terminal.X-terminal.W-4)) > 1 {
			t.Errorf("width %d: right actions not aligned: AI=%+v terminal=%+v", width, ai, terminal)
		}
		quick, _ := v.Find("快速打开")
		if quick.W > 320 || quick.X+quick.W > terminal.X {
			t.Errorf("quick-open overlaps toolbar or exceeds max: %+v", quick)
		}
		v.Close()
	}
}

func TestRecentProjectsAlignWithWelcomeActions(t *testing.T) {
	for _, width := range []int{900, 1200, 1440} {
		a := newApp("")
		path := filepath.Join(t.TempDir(), "recent-project")
		a.recent = []recentProject{{Path: path}}
		v := ui.NewTester(a.view, width, 780)
		action, ok := v.Find("新建文件")
		if !ok {
			t.Fatal("welcome action missing")
		}
		recent, ok := v.Find("打开项目 " + path)
		if !ok || math.Abs(float64(recent.X-action.X)) > 1 {
			t.Errorf("width %d: recent=%+v action=%+v", width, recent, action)
		}
		v.Close()
	}
}

func TestRecentProjectsFitNarrowWelcomePane(t *testing.T) {
	for _, width := range []int{240, 300, 400, 640} {
		a := newApp("")
		path := filepath.Join(t.TempDir(), "hello-project-with-a-long-name")
		store, err := openProjectStore(filepath.Join(t.TempDir(), "recent.sqlite"))
		if err != nil {
			t.Fatal(err)
		}
		a.projects = store
		if err := store.remember(path); err != nil {
			t.Fatal(err)
		}
		a.recent = []recentProject{{Path: path}}
		v := ui.NewTester(a.welcome, width, 500)
		for _, label := range []string{"最近项目", "打开项目 " + path, "移除最近项目记录", "新建文件"} {
			r, ok := v.Find(label)
			if !ok || r.W <= 0 || r.X < 16 || r.X+r.W > float32(width-16) {
				t.Errorf("pane width %d: %s clipped or outside content: %+v", width, label, r)
			}
		}
		head, _ := v.Find("最近项目")
		action, _ := v.Find("新建文件")
		if math.Abs(float64(head.X-action.X)) > 1 {
			t.Errorf("pane width %d: history header and actions diverged: %v %v", width, head, action)
		}
		if dir := os.Getenv("OMNICODE_LAYOUT_ARTIFACTS"); dir != "" {
			if err := os.MkdirAll(dir, 0755); err != nil {
				t.Fatal(err)
			}
			f, err := os.Create(filepath.Join(dir, fmt.Sprintf("recent-%d.png", width)))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(f, v.Image())
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
		remove, _ := v.Find("移除最近项目记录")
		if remove.W != 26 {
			t.Errorf("remove button clipped to %.1f", remove.W)
		}
		if err := v.Click("移除最近项目记录"); err != nil {
			t.Fatal(err)
		}
		if len(a.recent) != 0 {
			t.Fatal("narrow-pane removal did not execute")
		}
		v.Close()
		store.db.Close()
	}
}

func TestTableColumnHeadersAlignWithCells(t *testing.T) {
	v := ui.NewTester(func(c *ui.Context) {
		columns := []ui.TableColumn{{Title: "#", Width: 50}, {Title: "A", Width: 140}, {Title: "B", Width: 140}}
		ui.Table(c, &ui.ListState{}, columns, 1, func(row, col int) { ui.Text(c, []string{"1", "first", "second"}[col]) }).Fill()
	}, 800, 400)
	defer v.Close()
	for _, pair := range [][2]string{{"#", "1"}, {"A", "first"}, {"B", "second"}} {
		head, _ := v.Find(pair[0])
		cell, _ := v.Find(pair[1])
		if math.Abs(float64(head.X-cell.X)) > 1 {
			t.Errorf("%s header=%+v cell=%+v", pair[0], head, cell)
		}
	}
}
