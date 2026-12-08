package a2a

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/LeeYudok/dok3orchestrator/internal/board"
)

func resolveTTYSource(ttyDir string, t board.Task) ttySource {
	if p := findTTYLogFile(ttyDir, t.TaskID, t.SessionRef); p != "" {
		return ttySource{kind: "tty-log", path: p}
	}
	agent := strings.ToLower(strings.TrimSpace(t.Assignee))
	switch {
	case agent == "pi" || strings.HasPrefix(agent, "pi-"):
		if p := findPiSessionFile(t.SessionRef, t.CreatedAt); p != "" {
			return ttySource{kind: "pi-jsonl", path: p}
		}
	case agent == "codex" || strings.HasPrefix(agent, "codex-"):
		if p := findSessionJSONL("DOK3_TUI_CODEX_SESSION_DIR", filepath.Join(".codex", "sessions"), "*/*/*.jsonl", t.SessionRef, t.CreatedAt); p != "" {
			return ttySource{kind: "codex-jsonl", path: p}
		}
	case agent == "claude" || strings.HasPrefix(agent, "claude-"):
		if p := findSessionJSONL("DOK3_TUI_CLAUDE_SESSION_DIR", filepath.Join(".claude", "projects"), "*/*.jsonl", t.SessionRef, t.CreatedAt); p != "" {
			return ttySource{kind: "claude-jsonl", path: p}
		}
	}
	return ttySource{kind: "board"}
}

func findTTYLogFile(dir, taskID, sessionRef string) string {
	if dir == "" {
		return ""
	}
	for _, id := range []string{taskID, sessionRef} {
		if id == "" {
			continue
		}
		safe := filepath.Base(id)
		for _, ext := range []string{".tty", ".log"} {
			p := filepath.Join(dir, safe+ext)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
	}
	return ""
}

func findSessionJSONL(envKey, homeRel, globRel, sessionRef string, createdAt float64) string {
	dir := strings.TrimSpace(os.Getenv(envKey))
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return ""
		}
		dir = filepath.Join(home, homeRel)
	}
	matches, err := filepath.Glob(filepath.Join(dir, globRel))
	if err != nil || len(matches) == 0 {
		return ""
	}
	type cand struct {
		path  string
		mtime int64
	}
	cands := make([]cand, 0, len(matches))
	for _, p := range matches {
		info, err := os.Stat(p)
		if err != nil || info.IsDir() {
			continue
		}
		if sessionRef != "" && strings.Contains(filepath.Base(p), sessionRef) {
			return p
		}
		cands = append(cands, cand{path: p, mtime: info.ModTime().UnixNano()})
	}
	if len(cands) == 0 {
		return ""
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].mtime > cands[j].mtime })
	if createdAt <= 0 || float64(cands[0].mtime)/1e9 >= createdAt-60 {
		return cands[0].path
	}
	return ""
}

func readIncrementalLines(path string, offset int64, partial string) ([]string, int64, string) {
	f, err := os.Open(path)
	if err != nil {
		return nil, offset, partial
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, offset, partial
	}
	size := info.Size()
	jumped := false
	if offset == 0 && size > ttyInitialTailBytes {
		offset = size - ttyInitialTailBytes
		partial = ""
		jumped = true
	}
	if size < offset {
		offset = 0
		partial = ""
	}
	if size == offset {
		return nil, offset, partial
	}
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return nil, offset, partial
	}
	chunk, err := io.ReadAll(io.LimitReader(f, 256*1024))
	if err != nil || len(chunk) == 0 {
		return nil, offset, partial
	}
	nextOff := offset + int64(len(chunk))
	combined := partial + string(chunk)
	parts := strings.Split(combined, "\n")
	if jumped && len(parts) > 1 {
		parts = parts[1:] // tail 시작점이 줄 중간일 수 있으므로 첫 조각만 건너뛴다
	}
	nextPartial := parts[len(parts)-1]
	return parts[:len(parts)-1], nextOff, nextPartial
}

func formatTTYLine(kind, raw string) []string {
	if kind == "tty-log" {
		return []string{strings.TrimRight(raw, "\r")}
	}
	line := strings.TrimSpace(raw)
	if line == "" || line[0] != '{' {
		return nil
	}
	return formatAgentJSONLLine(line)
}

func formatAgentJSONLLine(line string) []string {
	var rec struct {
		Timestamp string `json:"timestamp"`
		Message   *struct {
			Role         string `json:"role"`
			ErrorMessage string `json:"errorMessage"`
			Content      []struct {
				Type      string         `json:"type"`
				Name      string         `json:"name"`
				Text      string         `json:"text"`
				Thinking  string         `json:"thinking"`
				Arguments map[string]any `json:"arguments"`
				Input     map[string]any `json:"input"`
			} `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal([]byte(line), &rec); err != nil || rec.Message == nil {
		return nil
	}
	ts := ""
	if len(rec.Timestamp) >= 19 {
		ts = "[" + rec.Timestamp[11:19] + "] "
	}
	out := make([]string, 0, 4)
	if rec.Message.ErrorMessage != "" {
		out = append(out, "\x1b[1;31m"+ts+"✖ "+compactRunes(rec.Message.ErrorMessage, 160)+"\x1b[0m")
	}
	role := rec.Message.Role
	for _, item := range rec.Message.Content {
		switch item.Type {
		case "toolCall", "tool_use":
			args := item.Arguments
			if len(args) == 0 {
				args = item.Input
			}
			arg := summarizeToolArg(args)
			call := item.Name + "()"
			if arg != "" {
				call = fmt.Sprintf("%s(%s)", item.Name, arg)
			}
			out = append(out, "\x1b[1;36m"+ts+"$ "+call+"\x1b[0m")
		case "thinking":
			t := compactRunes(item.Thinking+item.Text, 140)
			if t != "" {
				out = append(out, "\x1b[90m"+ts+"▸ "+t+"\x1b[0m")
			}
		case "text":
			if role == "toolResult" || role == "tool" {
				out = append(out, formatMultilinePreview(item.Text, "\x1b[90m  │ ", "\x1b[0m", 6)...)
			} else if role == "assistant" {
				out = append(out, formatMultilinePreview(item.Text, "\x1b[32m"+ts+"\x1b[0m", "", 10)...)
			}
		}
	}
	return out
}

func formatMultilinePreview(text, prefix, suffix string, maxLines int) []string {
	lines := strings.Split(strings.ReplaceAll(strings.TrimSpace(text), "\r\n", "\n"), "\n")
	out := make([]string, 0, min(len(lines), maxLines+1))
	for _, l := range lines {
		l = strings.TrimRight(l, " \t")
		if l == "" {
			continue
		}
		if len(out) >= maxLines {
			out = append(out, "\x1b[90m  … (출력 생략)\x1b[0m")
			break
		}
		out = append(out, prefix+compactRunes(l, 180)+suffix)
	}
	return out
}

func formatBoardFallback(t board.Task) []string {
	out := []string{
		fmt.Sprintf("\x1b[90m[board] task=%s assignee=%s state=%s (세션 로그 파일 대기 중)\x1b[0m", t.TaskID, t.Assignee, t.State),
	}
	if t.Job != nil && strings.TrimSpace(t.Job.Phase) != "" {
		out = append(out, "\x1b[36m[phase] "+compactRunes(t.Job.Phase, 180)+"\x1b[0m")
	}
	if strings.TrimSpace(t.LiveAction) != "" {
		out = append(out, "\x1b[36m[live] "+compactRunes(t.LiveAction, 180)+"\x1b[0m")
	}
	for _, m := range t.Messages {
		if strings.TrimSpace(m.Content) == "" {
			continue
		}
		out = append(out, fmt.Sprintf("\x1b[33m[%s→%s]\x1b[0m %s", m.FromAgent, m.ToAgent, compactRunes(m.Content, 160)))
	}
	return out
}
