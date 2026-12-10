package forma

import (
	ui "omnicode/internal/ui"
	"testing"
)

func TestPromptDraftSubmitAndStop(t *testing.T) {
	draft := ""
	running := false
	submitted := ""
	stopped := false
	view := ui.NewTester(func(c *ui.Context) {
		state := PromptInputState{Text: draft, Model: "local"}
		status := PromptReady
		if running {
			status = PromptStreaming
		}
		PromptInput(c, &state, PromptInputOptions{Models: []ModelOption{{ID: "local", Name: "Local"}}, Status: status, OnSubmit: func(s PromptSubmission) { submitted = s.Text; draft = ""; state.Text = ""; running = true }, OnStop: func() { stopped = true }})
		draft = state.Text
	}, 600, 350)
	defer view.Close()
	if err := view.Click("Prompt text"); err != nil {
		t.Fatal(err)
	}
	view.Type("保留草稿")
	if draft != "保留草稿" {
		t.Fatalf("draft lost: %q", draft)
	}
	view.Key(0, ui.KeyEnter)
	if submitted != "保留草稿" || draft != "" || !running {
		t.Fatalf("submit: %q %q %v", submitted, draft, running)
	}
	if err := view.Click("Stop response"); err != nil {
		t.Fatal(err)
	}
	if !stopped {
		t.Fatal("stop did not invoke cancellation")
	}
}
func TestMultipleFormInputsRemainIndependent(t *testing.T) {
	first, second := "one", "two"
	view := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Children(func() { Input(c, &first).Label("first"); Input(c, &second).Label("second") })
	}, 400, 200)
	defer view.Close()
	if err := view.Click("second"); err != nil {
		t.Fatal(err)
	}
	view.Key(ui.Cmd, ui.KeyA)
	view.Type("changed")
	if first != "one" || second != "changed" {
		t.Fatalf("inputs shared state: %q %q", first, second)
	}
}

func TestNativeSelectReportsChange(t *testing.T) {
	value := "one"
	changes := 0
	view := ui.NewTester(func(c *ui.Context) {
		if Select(c, &value, []string{"one", "two"}).Label("worksheet").Changed() {
			changes++
		}
	}, 400, 240)
	defer view.Close()
	if err := view.Click("worksheet"); err != nil {
		t.Fatal(err)
	}
	view.Key(0, ui.KeyDown)
	view.Key(0, ui.KeyEnter)
	if value != "two" || changes != 1 {
		t.Fatalf("selection=%q changes=%d", value, changes)
	}
	view.Frame()
	if changes != 1 {
		t.Fatal("change replayed")
	}
}
