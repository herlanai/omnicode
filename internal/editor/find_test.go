package editor

import (
	"fmt"
	"image/png"
	"omnicode/internal/ui"
	"os"
	"strings"
	"testing"
)

func TestSearchBarBounds(t *testing.T) {
	st := &State{Buffer: NewBuffer(strings.Repeat("redis_lock_bind_tasks = value\n", 4))}
	v := ui.NewTester(func(c *ui.Context) { View(c, st).Fill().AutoFocus() }, 800, 360)
	defer v.Close()
	v.Key(ui.Cmd, "F")
	v.Type("redis_lock_bind_tasks")
	for _, width := range []int{800, 320, 240, 180, 480} {
		v.SetSize(width, 360)
		v.Frame()
		if dir := os.Getenv("OMNICODE_FIND_PREVIEW"); dir != "" {
			f, err := os.Create(fmt.Sprintf("%s/find-%d.png", dir, width))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(f, v.Image())
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
		for _, label := range []string{"查找", "替换为", "上一个匹配项", "下一个匹配项", "关闭查找", "替换当前匹配项", "全部替换", "1 / 4"} {
			r, ok := v.Find(label)
			if !ok || r.X < 4 || r.X+r.W > float32(width)-4 || r.H < 10 || r.W < 10 {
				t.Errorf("%d %s %+v", width, label, r)
			}
		}
	}
}
func TestFindActions(t *testing.T) {
	st := &State{Buffer: NewBuffer("前 one 后 one")}
	v := ui.NewTester(func(c *ui.Context) { View(c, st).Fill().AutoFocus() }, 600, 300)
	defer v.Close()
	v.Key(ui.Cmd, "F")
	v.Type("one")
	click := func(label string) {
		t.Helper()
		if err := v.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	click("下一个匹配项")
	if st.Selection().Start() != len("前 one 后 ") {
		t.Fatal(st.Selection())
	}
	v.Key(ui.Shift, ui.KeyEnter)
	if st.Selection().Start() != len("前 ") {
		t.Fatal(st.Selection())
	}
	click("替换为")
	v.Type("新")
	click("替换当前匹配项")
	if st.Buffer.String() != "前 新 后 one" {
		t.Fatal(st.Buffer.String())
	}
	click("全部替换")
	if st.Buffer.String() != "前 新 后 新" {
		t.Fatal(st.Buffer.String())
	}
	click("关闭查找")
	if !strings.HasSuffix(v.Runtime.Surface.Focused(), "/code/input") {
		t.Fatal(v.Runtime.Surface.Focused())
	}
}

func TestNarrowReadOnlyFind(t *testing.T) {
	st := &State{Buffer: NewBuffer("测试 1 测试"), ReadOnly: true}
	v := ui.NewTester(func(c *ui.Context) { View(c, st).Fill().AutoFocus() }, 240, 300)
	defer v.Close()
	v.Key(ui.Cmd, "F")
	v.Type("测试")
	if _, ok := v.Find("替换为"); ok {
		t.Fatal("read-only replacement exposed")
	}
	v.Key(0, ui.KeyEnter)
	if st.Selection().Start() != len("测试 1 ") {
		t.Fatal(st.Selection())
	}
	v.Key(0, ui.KeyEscape)
	if st.find.Open || !strings.HasSuffix(v.Runtime.Surface.Focused(), "/code/input") {
		t.Fatal("Escape failed to return focus")
	}
}
