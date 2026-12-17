package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"omnicode/internal/ui"
)

const maxAIQueuedTasks = 20

// Queue entries contain immutable task/context/configuration, never credentials.
// Conversation history is assembled when dispatching so completed predecessors
// are available to a follow-up without changing its captured editor context.
type aiQueueComposer struct {
	Draft, Engine string
	Selection     *aiSelection
	Context       aiContext
	ContextOpen   bool
}
type aiQueuedRequest struct {
	composer  *aiQueueComposer
	Context   aiContext     `json:"context,omitempty"`
	ID        string        `json:"id"`
	Task      string        `json:"task"`
	Root      string        `json:"root"`
	Scope     string        `json:"scope,omitempty"`
	Selection *aiSelection  `json:"selection,omitempty"`
	Config    aiQueueConfig `json:"config"`
	Created   time.Time     `json:"created"`
}
type aiQueueConfig struct {
	Choice       aiChoice       `json:"choice,omitempty"`
	Engine       string         `json:"engine"`
	Access       string         `json:"access"`
	AutoReview   bool           `json:"autoReview"`
	BuddyPath    string         `json:"buddyPath,omitempty"`
	DSHPath      string         `json:"dshPath,omitempty"`
	DefaultModel int            `json:"defaultModel"`
	Models       []modelProfile `json:"models,omitempty"`
}
type aiTaskQueue struct {
	EditingID, EditDraft string
	resumeManually       map[string]bool
	Items                []aiQueuedRequest
	Paused               bool
	Reason               string
}

func cloneAIQueuedRequest(r aiQueuedRequest) aiQueuedRequest {
	r.Context = r.Context.Snapshot()
	if r.Selection != nil {
		selection := *r.Selection
		r.Selection = &selection
	}
	r.Config.Models = append([]modelProfile(nil), r.Config.Models...)
	for i := range r.Config.Models {
		r.Config.Models[i].APIKey = ""
	}
	return r
}
func (q *aiTaskQueue) snapshot() []aiQueuedRequest {
	out := make([]aiQueuedRequest, len(q.Items))
	for i, r := range q.Items {
		out[i] = cloneAIQueuedRequest(r)
	}
	return out
}
func (q *aiTaskQueue) restore(items []aiQueuedRequest) {
	q.Items = nil
	q.resumeManually = nil
	q.EditingID, q.EditDraft = "", ""
	seen := map[string]bool{}
	for _, r := range items {
		if len(q.Items) >= maxAIQueuedTasks {
			break
		}
		if r.Config.Engine == legacyPiEngine {
			r.Config.Engine = builtinEngine
			r.Config.Choice = aiChoice{}
			// A retired provider snapshot may use an incompatible protocol.
			r.Config.Models, r.Config.DefaultModel = nil, 0
		}
		if r.validate() == nil && !seen[r.ID] {
			seen[r.ID] = true
			q.Items = append(q.Items, cloneAIQueuedRequest(r))
		}
	}
	q.Paused = len(q.Items) > 0
	q.Reason = "恢复的待处理任务需要手动继续"
}
func (q *aiTaskQueue) pause(reason string) { q.Paused = true; q.Reason = reason }
func (q *aiTaskQueue) add(r aiQueuedRequest) error {
	if len(q.Items) >= maxAIQueuedTasks {
		return fmt.Errorf("最多排队 %d 个任务", maxAIQueuedTasks)
	}
	if err := r.validate(); err != nil {
		return err
	}
	if len(q.Items) == 0 {
		q.Paused = false
		q.Reason = ""
	}
	q.Items = append(q.Items, cloneAIQueuedRequest(r))
	return nil
}
func (q *aiTaskQueue) index(id string) int {
	for i := range q.Items {
		if q.Items[i].ID == id {
			return i
		}
	}
	return -1
}
func (q *aiTaskQueue) remove(id string) bool {
	i := q.index(id)
	if i < 0 {
		return false
	}
	q.Items = slices.Delete(q.Items, i, i+1)
	if q.EditingID == id {
		q.EditingID, q.EditDraft = "", ""
	}
	return true
}
func (q *aiTaskQueue) move(id string, delta int) bool {
	i := q.index(id)
	j := i + delta
	if i < 0 || j < 0 || j >= len(q.Items) {
		return false
	}
	q.Items[i], q.Items[j] = q.Items[j], q.Items[i]
	return true
}
func (q *aiTaskQueue) edit(id, text string) bool {
	i := q.index(id)
	if i < 0 || strings.TrimSpace(text) == "" || len(text) > 64<<10 {
		return false
	}
	q.Items[i].Task = strings.TrimSpace(text)
	return true
}
func captureAIQueuedRequest(p *aiSession, root string, active *document, prefs preferences) (aiQueuedRequest, error) {
	if err := p.context.Validate(); err != nil {
		return aiQueuedRequest{}, err
	}
	task := strings.TrimSpace(p.draft)
	if task == "" || root == "" || len(task) > 64<<10 {
		return aiQueuedRequest{}, errors.New("请填写任务并打开项目")
	}
	if p.root != "" && p.root != root {
		return aiQueuedRequest{}, errors.New("项目已切换，请新建 AI 会话")
	}
	var token [12]byte
	if _, err := rand.Read(token[:]); err != nil {
		return aiQueuedRequest{}, err
	}
	engine := p.engine
	if engine == "" {
		engine = prefs.Engine
	}
	prefs.Engine = engine
	prefs.choice = p.choice
	prefs.applyProfile()
	config := aiQueueConfig{p.choice, engine, prefs.AIAccess, prefs.AutoCodeReview, prefs.BuddyPath, prefs.DSHPath, prefs.DefaultModel, append([]modelProfile(nil), prefs.Models...)}
	const marker = "\nCurrent user request:\n"
	if p.selection != nil {
		active = nil
	}
	scope := strings.TrimPrefix(strings.TrimSuffix(aiPrompt(nil, "", root, active, nil), marker), strings.TrimSuffix(aiPrompt(nil, "", root, nil, nil), marker))
	r := aiQueuedRequest{Context: p.context.Snapshot(), ID: hex.EncodeToString(token[:]), Task: task, Root: root, Scope: scope, Selection: p.selection, Config: config, Created: time.Now()}
	return cloneAIQueuedRequest(r), nil
}
func (r aiQueuedRequest) prompt(history []aiMessage) string {
	prompt := aiPromptWithContext(history, r.Task, r.Root, nil, r.Selection, r.Context)
	marker := "\nCurrent user request:\n"
	at := len(prompt) - len(marker) - len(r.Task)
	if at >= 0 {
		prompt = prompt[:at] + r.Scope + prompt[at:]
	}
	return prompt
}
func (r aiQueuedRequest) preferences(current preferences) preferences {
	out := current
	c := r.Config
	out.Engine, out.AIAccess, out.AutoCodeReview = c.Engine, c.Access, c.AutoReview
	if current.AIAccess != "完全控制" {
		out.AIAccess = current.AIAccess
	}
	out.BuddyPath, out.DSHPath = c.BuddyPath, c.DSHPath
	out.choice = c.Choice
	if c.Engine == builtinEngine && len(c.Models) == 0 {
		return out
	}
	out.DefaultModel = c.DefaultModel
	out.Models = append([]modelProfile(nil), c.Models...)
	for i := range out.Models {
		out.Models[i].APIKey = ""
		for _, m := range current.Models {
			f := out.Models[i]
			if f.Name == m.Name && f.Provider == m.Provider && f.Model == m.Model && f.BaseURL == m.BaseURL && f.API == m.API && f.KeyEnv == m.KeyEnv {
				out.Models[i].APIKey = m.APIKey
				break
			}
		}
	}
	return out
}

func (a *app) enqueueAI(p *aiSession) bool {
	r, err := captureAIQueuedRequest(p, a.root, a.current(), a.prefs)
	if err != nil {
		p.err = err.Error()
		return false
	}
	if err = p.queue.add(r); err != nil {
		p.err = err.Error()
		return false
	}
	oldDraft, oldSelection := p.draft, p.selection
	oldContext := p.context.Snapshot()
	p.draft = ""
	p.selection = nil
	p.context = aiContext{}
	p.dirty = true
	if !a.saveAISession(p, true) {
		p.queue.remove(r.ID)
		p.draft, p.selection = oldDraft, oldSelection
		p.context = oldContext
		p.dirty = true
		return false
	}
	p.err = ""
	return true
}
func (a *app) continueAIQueue(p *aiSession, explicit bool) bool {
	if p.queue.EditingID != "" || p.running || p.pending() || a.git.mutating || len(p.queue.Items) == 0 || (!explicit && p.queue.Paused) {
		return false
	}
	if explicit {
		p.queue.resumeManually = nil
	}
	request := cloneAIQueuedRequest(p.queue.Items[0])
	if request.Config.Engine == piEngine {
		if _, err := localPi(a.prefs.PiPath); err != nil {
			p.queue.pause(err.Error())
			return false
		}
	}
	if p.queue.resumeManually[request.ID] {
		p.queue.pause("恢复的待处理任务需要手动继续")
		p.dirty = true
		a.saveAISession(p, true)
		return false
	}
	if err := request.validate(); err != nil {
		p.queue.pause("任务附件无效，请编辑或移除任务")
		p.err = err.Error()
		return false
	}
	if request.Root != a.root || p.root != "" && p.root != request.Root {
		p.queue.pause("项目已切换，返回原项目后继续")
		p.dirty = true
		a.saveAISession(p, true)
		return false
	}
	// A later permission reduction must not be silently undone by an old snapshot.
	if !explicit && request.Config.Access != a.prefs.AIAccess {
		p.queue.pause("修改权限已变更，请确认后继续")
		p.dirty = true
		a.saveAISession(p, true)
		return false
	}
	oldDraft, oldSelection, oldEngine := p.draft, p.selection, p.engine
	oldContext := p.context.Snapshot()
	request.composer = &aiQueueComposer{Draft: oldDraft, Engine: oldEngine, Selection: oldSelection, Context: oldContext, ContextOpen: p.contextOpen}
	pending := p.queue.snapshot()
	p.queue.remove(request.ID)
	p.queue.Paused = false
	p.queue.Reason = ""
	p.context = request.Context.Snapshot()
	p.draft, p.selection, p.engine = request.Task, request.Selection, request.Config.Engine
	p.queuedLaunch = &request
	a.sendAIFor(p, request.Root, nil, request.Config.AutoReview)
	p.queuedLaunch = nil
	p.draft, p.selection, p.engine = oldDraft, oldSelection, oldEngine
	p.context = oldContext
	if !p.running {
		p.queue.Items = pending
		p.queue.pause("任务未能启动，请检查错误后继续")
		p.dirty = true
		a.saveAISession(p, true)
		return false
	}
	return true
}
func (a *app) finishAIQueue(p *aiSession, runErr error) {
	if len(p.queue.Items) == 0 {
		return
	}
	if runErr != nil {
		p.queue.pause("上个任务停止或失败，请手动继续")
	} else if p.pending() {
		p.queue.pause("请先处理待审批修改，再继续队列")
	}
	p.dirty = true
	if !a.saveAISession(p, true) {
		p.queue.pause("队列未保存，请重试后继续")
		return
	}
	a.continueAIQueue(p, false)
}

// The list stays compact, with explicit cancellation/reordering and a deliberate
// continue action after restart, interruption or pending change approval.
func (a *app) aiQueueView(c *ui.Context, p *aiSession) {
	if len(p.queue.Items) == 0 {
		return
	}
	ui.Column(c.Key("ai-task-queue")).FillWidth().Gap(4).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, fmt.Sprintf("待处理任务 · %d", len(p.queue.Items))).FontSize(12).Grow(1)
			iconButton(c, "continue-queue", "play", "继续任务队列", func() { a.continueAIQueue(p, true) }).Size(24, 24).Padding(4).Disabled(p.running || p.pending() || p.queue.EditingID != "")
		})
		if p.queue.Paused && p.queue.Reason != "" {
			muted(c, p.queue.Reason).FontSize(11).Wrap()
		}
		ui.Scroll(c.Key("queued-items")).FillWidth().Height(float32(min(4, len(p.queue.Items)) * 32)).Children(func() {
			ui.Column(c).FillWidth().Gap(2).Children(func() {
				for i, request := range p.queue.Items {
					i, request := i, request
					ui.Row(c.Key(request.ID)).FillWidth().Height(30).AlignItems(ui.Center).Gap(2).Children(func() {
						save := func() { p.dirty = true; a.saveAISession(p, true) }
						if p.queue.EditingID == request.ID {
							ui.Input(c.Key("edit-task"), &p.queue.EditDraft).Label("编辑排队任务内容").Grow(1).MinWidth(0)
							iconButton(c, "save-edit", "check", "保存排队任务", func() {
								if p.queue.edit(request.ID, p.queue.EditDraft) {
									p.queue.EditingID, p.queue.EditDraft = "", ""
									save()
								}
							}).Size(24, 24).Padding(4)
							iconButton(c, "cancel-edit", "close", "取消编辑排队任务", func() { p.queue.EditingID, p.queue.EditDraft = "", "" }).Size(24, 24).Padding(4)
							return
						}
						ui.Text(c, request.Task).FontSize(12).Grow(1).MinWidth(0).MaxLines(1).Tooltip(request.Task + "\n" + aiEngineLabel(request.Config.Engine))
						ui.Button(c.Key("edit"), "").Label("编辑排队任务").Tooltip("编辑排队任务").Size(24, 24).Padding(4).Background(ui.Transparent).OnClick(func() {
							p.queue.EditingID, p.queue.EditDraft = request.ID, request.Task
							p.queue.pause("编辑完成后可继续队列")
							save()
						}).Children(func() { ui.Icon(c, aiQueueEditIcon).Size(16, 16) })
						iconButton(c, "up", "arrow-up", "上移排队任务", func() { p.queue.move(request.ID, -1); save() }).Size(24, 24).Padding(4).Disabled(i == 0)
						iconButton(c, "down", "arrow-down", "下移排队任务", func() { p.queue.move(request.ID, 1); save() }).Size(24, 24).Padding(4).Disabled(i == len(p.queue.Items)-1)
						iconButton(c, "remove", "close", "移除排队任务", func() { p.queue.remove(request.ID); save() }).Size(24, 24).Padding(4)
					})
				}
			})
		})
	})
}

var aiQueueEditIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="m15 5 4 4M4 20l4-1L20 7a2.8 2.8 0 0 0-4-4L4 15z"/></svg>`))

func (r aiQueuedRequest) validate() error {
	if r.ID == "" || len(r.ID) > 128 || strings.ContainsAny(r.ID, "\x00\r\n") || strings.TrimSpace(r.Task) == "" || len(r.Task) > 64<<10 || !filepath.IsAbs(r.Root) || len(r.Root) > 4096 || strings.ContainsRune(r.Root, 0) || len(r.Scope) > 256<<10 {
		return errors.New("排队任务数据无效或超过大小限制")
	}
	if err := r.Context.Validate(); err != nil {
		return err
	}
	if r.Selection != nil {
		s := r.Selection
		if s.File == "" || len(s.File) > 4096 || s.First < 1 || s.Last < s.First || len(s.Code) > 64<<10 {
			return errors.New("排队任务选区无效")
		}
	}
	if r.Config.Engine != piEngine && r.Config.Engine != codexEngine && r.Config.Engine != "CodeBuddy CLI" && r.Config.Engine != "DSH" && r.Config.Engine != builtinEngine {
		return errors.New("排队任务引擎无效")
	}
	if r.Config.Access != "修改前审批" && r.Config.Access != "完全控制" {
		return errors.New("排队任务权限无效")
	}
	if len(r.Config.Models) > 32 || r.Config.DefaultModel < 0 || len(r.Config.Models) > 0 && r.Config.DefaultModel >= len(r.Config.Models) {
		return errors.New("排队任务模型配置无效")
	}
	return nil
}
