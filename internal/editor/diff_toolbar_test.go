package editor

import (
	"image/png"
	"os"
	"testing"

	"omnicode/internal/ui"
)

func TestDiffIconToolbar(t *testing.T) {
	st := &DiffState{Old: NewBuffer("old\n"), New: NewBuffer("new\n"), Editable: true}
	v := ui.NewTester(func(c *ui.Context) { DiffView(c, st) }, 320, 240)
	var y float32
	for i, label := range []string{"Previous", "Next", "Unified / split", "Revert hunk", "Undo"} {
		r, ok := v.Find(label)
		if !ok || r.W != 32 || r.H != 32 || r.X+r.W > 320 {
			t.Fatalf("invalid icon bounds %s: %+v", label, r)
		}
		if i == 0 {
			y = r.Y
		} else if r.Y != y {
			t.Fatal("toolbar wrapped unexpectedly")
		}
	}
	if err := v.Click("Revert hunk"); err != nil {
		t.Fatal(err)
	}
	if st.New.String() != st.Old.String() {
		t.Fatal("revert did not update text")
	}
	if err := v.Click("Undo"); err != nil {
		t.Fatal(err)
	}
	if st.New.String() != "new\n" {
		t.Fatal("undo did not restore text")
	}
	if err := v.Click("Unified / split"); err != nil {
		t.Fatal(err)
	}
	if !st.native.Unified {
		t.Fatal("layout toggle did not switch")
	}
	if os.Getenv("OMNICODE_DIFF_SCREENSHOT") != "" {
		if err := os.MkdirAll("../../artifacts", 0755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create("../../artifacts/diff-icon-toolbar.png")
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, v.Image())
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
}
