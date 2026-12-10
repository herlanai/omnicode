package forma

import (
	"fmt"
	native "github.com/herlanai/omnigo/omniui/baseui"
	ui "omnicode/internal/ui"
	"strings"
	"testing"
)

func TestPromptStreamingQueueOptIn(t *testing.T) {
	for _, allow := range []bool{false, true} {
		t.Run(fmt.Sprint(allow), func(t *testing.T) {
			state := PromptInputState{Text: "queued task"}
			submits, stops := 0, 0
			view := ui.NewTester(func(c *ui.Context) {
				PromptInput(c, &state, PromptInputOptions{Status: PromptStreaming, QueueWhileStreaming: allow, OnSubmit: func(s PromptSubmission) {
					if s.Text != "queued task" {
						t.Errorf("submitted %q", s.Text)
					}
					submits++
				}, OnStop: func() { stops++ }})
			}, 500, 300)
			defer view.Close()
			if err := view.Click("Prompt text"); err != nil && allow {
				t.Fatal(err)
			}
			view.Key(0, ui.KeyEnter)
			if submits != map[bool]int{false: 0, true: 1}[allow] {
				t.Fatalf("submit count=%d", submits)
			}
			if err := view.Click("Stop response"); err != nil {
				t.Fatal(err)
			}
			if stops != 1 {
				t.Fatal("stop lost while queueing")
			}
			if !allow && view.HasText("加入任务队列") {
				t.Fatal("default busy mode exposed queue")
			}
		})
	}
}

func TestPromptManyAttachmentsKeepComposerVisible(t *testing.T) {
	state := PromptInputState{Text: "queued"}
	for i := 0; i < 12; i++ {
		state.Attachments = append(state.Attachments, PromptAttachment{ID: fmt.Sprint(i), Name: fmt.Sprintf("file-%d", i), Description: strings.Repeat("long path ", 20)})
	}
	view := ui.NewTester(func(c *ui.Context) {
		PromptInput(c, &state, PromptInputOptions{Status: PromptStreaming, QueueWhileStreaming: true})
	}, 420, 320)
	defer view.Close()
	surface := view.Runtime.Surface
	var scrollID string
	for _, node := range surface.Accessibility() {
		if strings.HasSuffix(node.ID, "/attachments") {
			scrollID = node.ID
		}
	}
	if scrollID == "" {
		t.Fatal("no attachment scroll viewport")
	}
	r, _ := surface.Bounds(scrollID)
	if r.H != 84 {
		t.Fatalf("attachment viewport height=%v", r.H)
	}
	for _, label := range []string{"Prompt text", "加入任务队列", "Stop response"} {
		r, ok := view.Find(label)
		if !ok || r.H <= 0 || r.Y+r.H > 320 || r.W <= 0 {
			t.Fatalf("%s not fully visible: %+v", label, r)
		}
	}
	before, _ := view.Find("Remove attachment file-11")
	if before.H > 0 {
		t.Fatal("all attachments unexpectedly visible")
	}
	if err := surface.Wheel(native.WheelEvent{X: r.X + r.W/2, Y: r.Y + r.H/2, DeltaY: 500}); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	after, _ := view.Find("Remove attachment file-11")
	if after.H <= 0 {
		t.Fatal("last attachment unreachable by scrolling")
	}
}
