package main

import (
	"bytes"
	"context"
	"fmt"
)

type aiEventStream struct {
	ctx                  context.Context
	events               chan<- aiEvent
	pi, codex, completed bool
	buddyPartial         bool
	pending              []byte
	textSeen, anyText    bool
	failure              error
}

func (s *aiEventStream) emit(e aiEvent) error {
	select {
	case s.events <- e:
		return nil
	case <-s.ctx.Done():
		return s.ctx.Err()
	}
}
func (s *aiEventStream) Write(data []byte) (int, error) {
	s.pending = append(s.pending, data...)
	for {
		i := bytes.IndexByte(s.pending, '\n')
		if i < 0 {
			break
		}
		line := s.pending[:i+1]
		s.pending = s.pending[i+1:]
		if err := s.line(line); err != nil {
			return 0, err
		}
	}
	if len(s.pending) > 16<<20 {
		return 0, fmt.Errorf("AI 事件超过大小限制")
	}
	return len(data), nil
}
func (s *aiEventStream) flush() error {
	if len(bytes.TrimSpace(s.pending)) > 0 {
		if err := s.line(s.pending); err != nil {
			return err
		}
	}
	s.pending = nil
	if s.codex && !s.completed && s.failure == nil {
		return fmt.Errorf("Codex 未完成回复，请检查 CLI 登录和模型权限")
	}
	return s.failure
}
func (s *aiEventStream) text(delta string) error {
	if delta == "" {
		return nil
	}
	if !s.textSeen && s.anyText {
		delta = "\n\n" + delta
	}
	s.textSeen = true
	s.anyText = true
	return s.emit(aiEvent{text: delta})
}
func (s *aiEventStream) line(line []byte) error {
	if len(bytes.TrimSpace(line)) == 0 {
		return nil
	}
	if s.codex {
		return s.codexLine(line)
	}
	if s.pi {
		return s.piLine(line)
	}
	return s.buddyLine(line)
}
