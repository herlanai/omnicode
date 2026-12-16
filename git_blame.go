package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"omnicode/internal/ui"
)

type blameRange struct {
	hash, path, previous, previousPath string
	author, date                       string
	offset                             int // original one-based line minus displayed zero-based line
}
type blameResult struct {
	lines     []*blameRange
	root, web string
	err       error
}
type blameOptions struct{ hideAuthor, hideDate, revision, ignoreSpace bool }
type blameRef struct{ root, hash string }
type documentBlame struct {
	path    string
	version uint64
	due     time.Time
	cancel  context.CancelFunc
	result  chan blameResult
	data    blameResult
	options blameOptions
	ref     blameRef // empty for the working buffer
}

func (d *document) stopBlame() {
	if d.blame != nil && d.blame.cancel != nil {
		d.blame.cancel()
	}
	d.blame = nil
	d.state.Annotations = nil
	d.state.AnnotationMenu = nil
}
func (d *document) startBlame(ref blameRef, opts blameOptions, due time.Time) {
	d.stopBlame()
	d.blame = &documentBlame{path: d.path, version: d.state.Buffer.Version(), due: due, ref: ref, options: opts}
	d.state.Annotations = []string{"正在查询…"}
}
func (d *document) renderBlame() {
	b := d.blame
	labels := make([]string, len(b.data.lines))
	var last *blameRange
	var label string
	for i, line := range b.data.lines {
		if line == nil {
			continue
		}
		if line != last {
			last = line
			var fields []string
			if !b.options.hideDate {
				fields = append(fields, line.date)
			}
			if !b.options.hideAuthor {
				fields = append(fields, line.author)
			}
			if b.options.revision {
				fields = append(fields, line.hash[:min(8, len(line.hash))])
			}
			label = strings.Join(fields, "  ")
			if line.hash == "" {
				label = "未提交"
			}
		}
		labels[i] = label
	}
	d.state.Annotations = labels
	d.state.AnnotationWidth = 0
	if b.options.revision {
		d.state.AnnotationWidth = 270
	}
}

func (a *app) bindBlame(c *ui.Context, d *document) {
	st := d.state
	st.ToggleAnnotations = nil
	if d.path == "" {
		return
	}
	st.ToggleAnnotations = func() {
		if d.blame != nil {
			d.stopBlame()
			return
		}
		d.startBlame(blameRef{}, blameOptions{}, time.Time{})
	}
	b := d.blame
	if b == nil {
		return
	}
	if b.version != st.Buffer.Version() || b.path != d.path {
		d.startBlame(blameRef{}, b.options, c.Now().Add(400*time.Millisecond))
		b = d.blame
	}
	if b.result == nil {
		if b.cancel != nil {
			return
		}
		if remaining := b.due.Sub(c.Now()); remaining > 0 {
			c.After(remaining)
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		b.cancel = cancel
		ch := make(chan blameResult, 1)
		b.result = ch
		source, ending, ignore := st.Buffer.String(), st.Buffer.LineEnding(), b.options.ignoreSpace
		go func() {
			defer cancel()
			if ending == "\r\n" {
				source = strings.ReplaceAll(source, "\n", "\r\n")
			}
			ch <- readBlame(ctx, b.path, source, b.ref, ignore)
		}()
	}
	select {
	case r := <-b.result:
		b.result = nil
		if r.err != nil {
			d.stopBlame()
			a.notice = "Git Blame 无法读取此文件的提交记录 · " + r.err.Error()
			return
		}
		b.data = r
		d.renderBlame()
		a.bindAnnotationMenu(d)
	default:
		c.After(50 * time.Millisecond)
	}
}

func readBlame(ctx context.Context, path, source string, ref blameRef, ignore bool) blameResult {
	root := ref.root
	dir, name := filepath.Dir(path), filepath.Base(path)
	if ref.hash == "" {
		raw, err := repositoryGit(ctx, dir, "rev-parse", "--show-toplevel")
		if err != nil {
			return blameResult{err: err}
		}
		root = strings.TrimSuffix(raw, "\n")
	} else {
		// A historical directory may no longer exist in the working tree.
		dir = root
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return blameResult{err: err}
		}
		name = rel
	}
	args := []string{"--literal-pathspecs", "blame", "--incremental"}
	if ignore {
		args = append(args, "-w")
	}
	if ref.hash == "" {
		args = append(args, "--contents", "-")
	} else {
		args = append(args, ref.hash)
	}
	cmd := exec.CommandContext(ctx, "git", append(args, "--", name)...)
	cmd.Dir = dir
	if ref.hash == "" {
		cmd.Stdin = strings.NewReader(source)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return blameResult{err: err}
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err = cmd.Start(); err != nil {
		return blameResult{err: err}
	}
	lines, parseErr := parseBlame(out, strings.Count(source, "\n")+1)
	out.Close()
	err = cmd.Wait()
	if ctx.Err() != nil {
		return blameResult{err: ctx.Err()}
	}
	if parseErr != nil {
		return blameResult{err: parseErr}
	}
	if err != nil {
		return blameResult{err: fmt.Errorf("%w %s", err, strings.TrimSpace(stderr.String()))}
	}
	remote, _ := repositoryGit(ctx, root, "remote", "get-url", "origin")
	web, _ := (&gitService{}).gitWebURL(remote)
	return blameResult{lines: lines, root: root, web: web}
}

func blamePath(v string) string {
	if unquoted, err := strconv.Unquote(v); err == nil {
		return unquoted
	}
	return v
}

// Incremental blame sends ranges out of order and author metadata only once per commit.
func parseBlame(r io.Reader, count int) ([]*blameRange, error) {
	lines := make([]*blameRange, count)
	commits := map[string]*blameRange{}
	s := bufio.NewScanner(r)
	for s.Scan() {
		fields := strings.Fields(s.Text())
		if len(fields) != 4 {
			return nil, fmt.Errorf("无效的 Git Blame 记录")
		}
		hash := fields[0]
		original, e0 := strconv.Atoi(fields[1])
		start, e1 := strconv.Atoi(fields[2])
		n, e2 := strconv.Atoi(fields[3])
		if e0 != nil || original < 1 || e1 != nil || e2 != nil || start < 1 || start > count || n < 1 || n > count-start+1 {
			return nil, fmt.Errorf("无效的 Git Blame 行号")
		}
		line := &blameRange{hash: hash, offset: original - start + 1}
		if first := commits[hash]; first != nil {
			line.author, line.date = first.author, first.date
		}
		var stamp, zone int64
		for {
			if !s.Scan() {
				return nil, io.ErrUnexpectedEOF
			}
			key, v, _ := strings.Cut(s.Text(), " ")
			if key == "filename" {
				line.path = blamePath(v)
				break
			}
			switch key {
			case "previous":
				prev, path, _ := strings.Cut(v, " ")
				line.previous, line.previousPath = prev, blamePath(path)
			case "author":
				line.author = v
			case "author-time":
				stamp, _ = strconv.ParseInt(v, 10, 64)
			case "author-tz":
				zone, _ = strconv.ParseInt(v, 10, 64)
			}
		}
		if strings.Trim(hash, "0") == "" {
			line.hash = ""
		} else if line.date == "" {
			line.date = time.Unix(stamp, 0).In(time.FixedZone("", int(zone/100*3600+zone%100*60))).Format("2006/1/2")
			commits[hash] = line
		}
		for i := start - 1; i < start-1+n; i++ {
			lines[i] = line
		}
	}
	return lines, s.Err()
}
