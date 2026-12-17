package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Distinct from legacyPiEngine so existing migrations never redirect a
// previously bundled task to a newly installed CLI.
const piEngine = "Pi"
const piStream = "OMNICODE_PI_EVENT_STREAM=1"

func localPi(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		path = "pi"
	}
	cli, err := findCLI(path)
	if err != nil || !filepath.IsAbs(cli) {
		return "", fmt.Errorf("未找到本地 Pi，请先安装 Pi CLI 或在 AI 引擎设置中填写可执行文件的绝对路径")
	}
	return cli, nil
}

type piDiscovery struct {
	path      string
	checked   time.Time
	available bool
}

func (a *app) availableEngines() []string {
	d := &a.piDiscovery
	if d.path != a.prefs.PiPath || time.Since(d.checked) > 3*time.Second {
		_, err := localPi(a.prefs.PiPath)
		*d = piDiscovery{a.prefs.PiPath, time.Now(), err == nil}
	}
	if d.available {
		return append(aiEngines, piEngine)
	}
	return aiEngines
}

func piCommand(p preferences, prompt string, readOnly bool) ([]string, []string, error) {
	cli, err := localPi(p.PiPath)
	if err != nil {
		return nil, nil, err
	}
	args := []string{cli, "--print", "--mode", "json", "--no-session"}
	if readOnly {
		args = append(args, "--no-extensions", "--tools", "read,grep,find,ls")
	}
	if effort := p.choice.Effort; effort != "" {
		if !validEffort(effort) {
			return nil, nil, fmt.Errorf("无效推理强度")
		}
		args = append(args, "--thinking", effort)
	}
	// runAI moves the last argument to stdin before starting the process.
	return append(args, prompt), []string{piStream}, nil
}

func piAgentDir(home string) string {
	if dir := os.Getenv("PI_CODING_AGENT_DIR"); filepath.IsAbs(dir) {
		return dir
	}
	return filepath.Join(home, ".pi", "agent")
}

func (s *aiEventStream) piLine(line []byte) error {
	var e struct {
		Type, ToolName, ToolCallID string
		IsError                    bool
		Args                       struct{ Path, Command, Pattern string }
		AssistantMessageEvent      struct{ Type, Delta string }
		Message                    struct {
			Role, StopReason, ErrorMessage string
			Content                        []struct{ Type, Text string }
		}
	}
	if err := json.Unmarshal(line, &e); err != nil {
		return fmt.Errorf("Pi 返回了无效的事件数据")
	}
	switch e.Type {
	case "agent_start":
		return s.emit(aiEvent{progress: "正在连接模型…"})
	case "message_start":
		if e.Message.Role == "assistant" {
			s.textSeen = false
		}
	case "message_update":
		switch e.AssistantMessageEvent.Type {
		case "text_delta":
			return s.text(e.AssistantMessageEvent.Delta)
		case "thinking_start":
			return s.emit(aiEvent{progress: "正在思考…"})
		}
	case "message_end":
		if e.Message.Role != "assistant" {
			return nil
		}
		if e.Message.StopReason == "error" || e.Message.StopReason == "aborted" {
			s.failure = fmt.Errorf("Pi：%s", e.Message.ErrorMessage)
			if e.Message.ErrorMessage == "" {
				s.failure = fmt.Errorf("Pi 请求未完成：%s", e.Message.StopReason)
			}
		}
		if e.Message.StopReason != "error" && e.Message.StopReason != "aborted" {
			s.failure = nil
		}
		if !s.textSeen {
			for _, part := range e.Message.Content {
				if part.Type == "text" {
					if err := s.text(part.Text); err != nil {
						return err
					}
				}
			}
		}
	case "tool_execution_start", "tool_execution_update", "tool_execution_end":
		verb := map[string]string{"read": "读取", "write": "写入", "edit": "修改", "bash": "执行命令", "grep": "搜索", "find": "查找", "ls": "浏览"}[e.ToolName]
		if verb == "" {
			verb = e.ToolName
		}
		target := e.Args.Path
		if target == "" {
			target = e.Args.Pattern
		}
		// Command text and tool output may contain secrets; show the action only.
		label := verb
		if target != "" {
			label += " · " + target
		}
		label = strings.ReplaceAll(label, "\n", " ")
		if len([]rune(label)) > 180 {
			label = string([]rune(label)[:180]) + "…"
		}
		done := e.Type == "tool_execution_end"
		return s.emit(aiEvent{progress: label, toolID: e.ToolCallID, toolDone: done, toolFailed: e.IsError})
	}
	return nil
}
