package main

import (
	"encoding/json"
	"fmt"
	"omnicode/internal/ui"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const codexEngine = "Codex"
const codexStream = "OMNICODE_CODEX_EVENT_STREAM=1"

type aiChoice struct {
	Model  string `json:"model,omitempty"`
	Effort string `json:"effort,omitempty"`
}
type codexModel struct {
	Slug, Visibility string
	Levels           []struct{ Effort string } `json:"supported_reasoning_levels"`
}
type codexCatalog struct{ Models []codexModel }

var codexID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/+-]{0,127}$`)

func codexHome() string {
	if dir := os.Getenv("CODEX_HOME"); dir != "" {
		return dir
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".codex")
}
func loadCodexCatalog() *codexCatalog {
	var cache codexCatalog
	data, err := os.ReadFile(filepath.Join(codexHome(), "models_cache.json"))
	if err != nil || json.Unmarshal(data, &cache) != nil {
		return &codexCatalog{}
	}
	return &cache
}
func validEffort(v string) bool { return v == "low" || v == "medium" || v == "high" }
func (m codexModel) supports(v string) bool {
	if len(m.Levels) == 0 {
		return true
	}
	for _, level := range m.Levels {
		if level.Effort == v {
			return true
		}
	}
	return false
}
func profileID(m modelProfile) string { return m.Provider + "/" + m.Model + " · " + m.Name }
func (p *preferences) applyProfile() {
	if p.choice.Model == "" || p.Engine != builtinEngine {
		return
	}
	p.DefaultModel = -1
	for i, m := range p.Models {
		if profileID(m) == p.choice.Model {
			p.DefaultModel = i
			return
		}
	}
}

func (a *app) aiModelControls(c *ui.Context, p *aiSession, engine string) {
	if engine != piEngine && engine != codexEngine && engine != builtinEngine {
		return
	}
	var current codexModel
	label := "默认模型"
	if engine == codexEngine {
		if a.ai.catalog == nil {
			a.ai.catalog = loadCodexCatalog()
		}
		if p.choice.Model != "" {
			label = p.choice.Model
		}
		for _, m := range a.ai.catalog.Models {
			if m.Slug == p.choice.Model {
				current = m
			}
		}
	} else if engine == builtinEngine {
		prefs := a.prefs
		prefs.Engine = engine
		prefs.choice = p.choice
		prefs.applyProfile()
		if i := prefs.DefaultModel; i >= 0 && i < len(prefs.Models) {
			label = prefs.Models[i].Model
		} else if p.choice.Model != "" {
			label = "请重新选择模型"
		}
	}
	changed := func() { p.dirty = true; p.focusPrompt = true }
	ui.Row(c).FillWidth().Gap(4).AlignItems(ui.Center).Children(func() {
		if engine != piEngine {
			action(c, "ai-profile", label+" ⌄", nil).MaxWidth(185).MinWidth(0).FontSize(12).Padding(0, 6).Label("选择模型").Tooltip("选择模型 · " + label).Menu(func(menu *ui.Menu) {
				pick := func(id, name string, model codexModel) {
					if menu.Item(name).Checked(p.choice.Model == id).Chosen() {
						p.choice.Model = id
						if !model.supports(p.choice.Effort) {
							p.choice.Effort = ""
						}
						changed()
					}
				}
				pick("", "默认模型", codexModel{})
				if engine == codexEngine {
					for _, m := range a.ai.catalog.Models {
						if m.Visibility == "list" && codexID.MatchString(m.Slug) {
							pick(m.Slug, m.Slug, m)
						}
					}
					menu.Separator()
					if menu.Item("刷新模型列表").Chosen() {
						a.ai.catalog = loadCodexCatalog()
						p.focusPrompt = true
						if len(a.ai.catalog.Models) == 0 {
							a.notice = "请先登录 Codex 并运行一次，再刷新模型列表"
						}
					}
				} else {
					for _, m := range a.prefs.Models {
						pick(profileID(m), m.Name+" · "+m.Provider+"/"+m.Model, codexModel{})
					}
				}
			})
		}
		if engine == builtinEngine {
			return
		}
		levels := []struct{ id, name string }{{"", "默认"}, {"low", "低"}, {"medium", "中"}, {"high", "高"}}
		name := "默认"
		for _, v := range levels {
			if v.id == p.choice.Effort {
				name = v.name
			}
		}
		action(c, "ai-effort", "推理 · "+name+" ⌄", nil).FontSize(12).Padding(0, 6).Label("推理强度").Tooltip("选择推理强度").Menu(func(menu *ui.Menu) {
			for _, v := range levels {
				if v.id != "" && !current.supports(v.id) {
					continue
				}
				if menu.Item(v.name).Checked(p.choice.Effort == v.id).Chosen() {
					p.choice.Effort = v.id
					changed()
				}
			}
		})
	})
}

func codexCommand(p preferences, prompt string, readOnly bool) ([]string, []string, error) {
	path := strings.TrimSpace(p.CodexPath)
	if path == "" {
		path = "codex"
	}
	exe, err := findCLI(path)
	if err != nil {
		return nil, nil, err
	}
	mode := "workspace-write"
	if readOnly {
		mode = "read-only"
	}
	args := []string{exe, "exec", "--json", "--ephemeral", "--skip-git-repo-check", "--sandbox", mode}
	if id := p.choice.Model; id != "" {
		if !codexID.MatchString(id) {
			return nil, nil, fmt.Errorf("无效的 Codex 模型")
		}
		args = append(args, "--model", id)
	}
	if effort := p.choice.Effort; effort != "" {
		if !validEffort(effort) {
			return nil, nil, fmt.Errorf("无效推理强度")
		}
		args = append(args, "-c", "model_reasoning_effort="+effort)
	}
	// runAI moves the last value to stdin before starting the process.
	return append(args, prompt), []string{codexStream}, nil
}

func (s *aiEventStream) codexLine(line []byte) error {
	var e struct {
		Type, Message string
		Error         struct{ Message string }
		Item          struct{ ID, Type, Text, Status string }
	}
	if json.Unmarshal(line, &e) != nil {
		return fmt.Errorf("Codex 事件格式无效")
	}
	switch e.Type {
	case "turn.completed":
		s.completed = true
		s.failure = nil
	case "error", "turn.failed":
		msg := e.Error.Message
		if msg == "" {
			msg = e.Message
		}
		if msg == "" {
			msg = "任务失败"
		}
		s.failure = fmt.Errorf("Codex：%s", msg)
	case "item.started", "item.completed":
		item := e.Item
		if item.Type == "agent_message" && e.Type == "item.completed" {
			s.textSeen = false
			return s.text(item.Text)
		}
		label := map[string]string{"command_execution": "执行命令", "file_change": "修改文件", "mcp_tool_call": "调用工具", "web_search": "搜索网页"}[item.Type]
		if label != "" {
			return s.emit(aiEvent{toolID: item.ID, progress: label, toolDone: e.Type == "item.completed", toolFailed: item.Status == "failed"})
		}
	}
	return nil
}
