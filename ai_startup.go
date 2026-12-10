package main

import (
	"context"
	"fmt"
	"os"
)

// Captured on the UI thread. The worker owns preparation and never accesses app,
// session, editor buffers or live preferences.
type aiRunRequest struct {
	Root, Prompt, PreviousTemp string
	Preferences                preferences
	ReadOnly, AutoReview       bool
	Prepare                    func(context.Context, string, string, bool) (*aiReview, error)
}

func (r aiRunRequest) execute(ctx context.Context, events chan aiEvent) {
	var review *aiReview
	var changes []aiChange
	var runErr error
	var dir string
	started := false
	defer func() {
		if ctx.Err() != nil {
			runErr = fmt.Errorf("任务已停止；已生成的修改可在变更列表中查看")
		}
		// Cleanup is also disk work; never make the UI recursively remove a copy.
		if review == nil || !review.Approval || len(changes) == 0 {
			os.RemoveAll(dir)
		}
		var snapshot *aiReview
		if review != nil {
			copy := *review
			copy.Changes = changes
			snapshot = &copy
		}
		done := aiEvent{done: true, err: runErr, scanned: started && !r.ReadOnly, changes: changes, review: snapshot}
		// Cancellation must deliver completion even when a closing window no
		// longer drains a full progress channel. Include the final review here.
		for {
			select {
			case events <- done:
				return
			default:
			}
			if ctx.Err() == nil {
				events <- done
				return
			}
			select {
			case <-events:
			default:
			}
		}
	}()
	if r.PreviousTemp != "" {
		os.RemoveAll(r.PreviousTemp)
	}
	if runErr = ctx.Err(); runErr != nil {
		return
	}
	dir, runErr = os.MkdirTemp("", "omnicode-ai-")
	if runErr != nil {
		return
	}
	review = &aiReview{Root: r.Root, Temp: dir, Work: r.Root}
	if !r.ReadOnly {
		prepare := r.Prepare
		if prepare == nil {
			prepare = prepareAIReviewContext
		}
		review, runErr = prepare(ctx, r.Root, dir, r.Preferences.AIAccess != "完全控制")
		if runErr != nil {
			return
		}
	}
	if runErr = ctx.Err(); runErr != nil {
		return
	}
	prompt := r.Prompt
	if r.ReadOnly {
		prompt += "\nAnswer this question using the captured selection. Inspect related project files if needed. The project is read-only."
	} else if review.Approval {
		prompt += "\nWork only in the current working directory, which is an isolated review copy. Do not write to original or historical absolute project paths. Changes will be reviewed before being applied to the real project."
	}
	var run func(context.Context, chan<- aiEvent) error
	if r.Preferences.Engine == builtinEngine {
		conversation, cleanup, err := builtinConversationContext(ctx, r.Preferences, review.Work, r.ReadOnly)
		if err != nil {
			runErr = err
			return
		}
		defer cleanup()
		run = func(ctx context.Context, events chan<- aiEvent) error {
			return runBuiltin(ctx, conversation, prompt, events)
		}
	} else {
		command, env, err := aiCommandForAccess(r.Preferences, prompt, dir, review.Work, r.ReadOnly)
		if err == nil && (r.ReadOnly || review.Approval) {
			var sandboxEnv []string
			command, sandboxEnv, err = sandboxAICommand(command, review, r.Preferences.Engine)
			env = append(env, sandboxEnv...)
		}
		if err != nil {
			runErr = err
			return
		}
		run = func(ctx context.Context, events chan<- aiEvent) error {
			return runAI(ctx, command, env, review.Work, events)
		}
	}
	if runErr = ctx.Err(); runErr != nil {
		return
	}
	snapshot := *review
	select {
	case events <- aiEvent{review: &snapshot, progress: "正在处理…"}:
	case <-ctx.Done():
		return
	}
	started = true
	if r.ReadOnly {
		runErr = run(ctx, events)
	} else {
		changes, runErr = observeAIRun(ctx, func() error { return run(ctx, events) }, review, events)
	}
	if r.AutoReview && runErr == nil && ctx.Err() == nil && len(changes) > 0 {
		runErr = reviewAssistantChanges(ctx, r.Preferences, review, changes, events)
	}
}
