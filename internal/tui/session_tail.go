package tui

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	maxSessionWalkEntries = 4000
	maxSessionTailBytes   = 512 * 1024
	maxSessionEntries     = 200
)

// SessionRegistry holds ordered SessionSource plugins so external callers can add
// arbitrary agent log/session readers without modifying core TUI code.
type SessionRegistry struct {
	mu      sync.RWMutex
	sources []SessionSource
}

func DefaultSessionRegistry(opts Options) *SessionRegistry {
	reg := &SessionRegistry{}
	if opts.TTYLogDir != "" {
		reg.Register(&TTYLogSessionSource{Dir: opts.TTYLogDir})
	}
	reg.Register(&PiSessionSource{})
	reg.Register(&CodexSessionSource{})
	reg.Register(&ClaudeSessionSource{})
	if dirs := parseSessionDirEnv(os.Getenv("DOK3_TUI_SESSION_DIRS")); len(dirs) > 0 {
		reg.Register(&GenericJSONLSessionSource{Dirs: dirs})
	}
	return reg
}

func (r *SessionRegistry) Register(src SessionSource) {
	if src == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sources = append(r.sources, src)
}

func (r *SessionRegistry) Prepend(src SessionSource) {
	if src == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sources = append([]SessionSource{src}, r.sources...)
}

// ReadActivity tries matching SessionSources in priority order and returns the first
// non-empty activity (or a zero SessionActivity if none matched).
func (r *SessionRegistry) ReadActivity(ctx context.Context, taskID, agent, sessionRef, cwd string) SessionActivity {
	if r == nil || (taskID == "" && sessionRef == "") {
		return SessionActivity{}
	}
	r.mu.RLock()
	list := append([]SessionSource(nil), r.sources...)
	r.mu.RUnlock()

	for _, src := range list {
		if ctx.Err() != nil {
			return SessionActivity{}
		}
		if !src.Match(agent) {
			continue
		}
		act := src.ReadActivity(ctx, taskID, agent, sessionRef, cwd)
		if act.SessionFile != "" || len(act.Entries) > 0 || act.Latest != "" {
			if act.SourceName == "" {
				act.SourceName = src.Name()
			}
			return act
		}
	}
	return SessionActivity{}
}

// TTYLogSessionSource reads raw live TTY/stdout log files from a user-configured directory.
// Matches <taskID>.tty, <taskID>.log, <sessionRef>.tty, <sessionRef>.log.
type TTYLogSessionSource struct {
	Dir string
}

func (s *TTYLogSessionSource) Name() string      { return "tty-log" }
func (s *TTYLogSessionSource) Match(string) bool { return s.Dir != "" }

func (s *TTYLogSessionSource) ReadActivity(ctx context.Context, taskID, _, sessionRef, _ string) SessionActivity {
	if s.Dir == "" || ctx.Err() != nil {
		return SessionActivity{}
	}
	var candidates []string
	for _, id := range []string{taskID, sessionRef} {
		if id == "" {
			continue
		}
		safe := filepath.Base(id)
		candidates = append(candidates,
			filepath.Join(s.Dir, safe+".tty"),
			filepath.Join(s.Dir, safe+".log"),
		)
	}
	for _, p := range candidates {
		st, err := os.Stat(p)
		if err != nil || st.IsDir() {
			continue
		}
		rawLines := readRawTailLines(p, 128*1024, 300)
		if len(rawLines) == 0 {
			continue
		}
		entries := make([]SessionEntry, 0, len(rawLines))
		latest := ""
		for _, line := range rawLines {
			entries = append(entries, SessionEntry{Kind: EntryRawTTY, Body: line})
			if clean := SanitizeOneLine(line); clean != "" {
				latest = FitPlain(clean, 80)
			}
		}
		return SessionActivity{
			SourceName:  "tty-log",
			SessionFile: p,
			Latest:      latest,
			Entries:     entries,
			UpdatedAt:   st.ModTime(),
		}
	}
	return SessionActivity{}
}

// PiSessionSource parses Pi coding agent JSONL transcripts.
type PiSessionSource struct {
	RootDir string // Optional override for testing or custom installations
}

func (s *PiSessionSource) Name() string { return "pi-jsonl" }

func matchAgentFamily(agent, family string) bool {
	id := strings.ToLower(strings.TrimSpace(agent))
	fam := strings.ToLower(strings.TrimSpace(family))
	if id == "" || fam == "" {
		return false
	}
	if id == fam {
		return true
	}
	for _, sep := range []string{"-", "_", ":", "/"} {
		if strings.HasPrefix(id, fam+sep) || strings.HasSuffix(id, sep+fam) {
			return true
		}
	}
	return false
}

func (s *PiSessionSource) Match(agent string) bool {
	return matchAgentFamily(agent, "pi")
}

func (s *PiSessionSource) sessionRoot() string {
	if s.RootDir != "" {
		return s.RootDir
	}
	if env := firstNonEmpty(os.Getenv("DOK3_TUI_PI_SESSION_DIR"), os.Getenv("PI_CODING_AGENT_SESSION_DIR")); env != "" {
		return env
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".pi", "agent", "sessions")
}

func (s *PiSessionSource) ReadActivity(ctx context.Context, _, _, sessionRef, _ string) SessionActivity {
	if sessionRef == "" {
		return SessionActivity{}
	}
	root := s.sessionRoot()
	if root == "" {
		return SessionActivity{}
	}
	path := findSessionFile(ctx, root, sessionRef)
	if path == "" {
		return SessionActivity{}
	}
	return parsePiSessionJSONL(path)
}

// CodexSessionSource parses Codex CLI JSONL transcripts.
type CodexSessionSource struct {
	RootDir string
}

func (s *CodexSessionSource) Name() string { return "codex-jsonl" }

func (s *CodexSessionSource) Match(agent string) bool {
	return matchAgentFamily(agent, "codex")
}

func (s *CodexSessionSource) sessionRoot() string {
	if s.RootDir != "" {
		return s.RootDir
	}
	if env := firstNonEmpty(os.Getenv("DOK3_TUI_CODEX_SESSION_DIR"), os.Getenv("CODEX_SESSION_DIR")); env != "" {
		return env
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".codex", "sessions")
}

func (s *CodexSessionSource) ReadActivity(ctx context.Context, _, _, sessionRef, _ string) SessionActivity {
	if sessionRef == "" {
		return SessionActivity{}
	}
	root := s.sessionRoot()
	if root == "" {
		return SessionActivity{}
	}
	path := findSessionFile(ctx, root, sessionRef)
	if path == "" {
		return SessionActivity{}
	}
	return parseCodexSessionJSONL(path)
}

// ClaudeSessionSource parses Claude Code CLI JSONL transcripts.
type ClaudeSessionSource struct {
	RootDir string
}

func (s *ClaudeSessionSource) Name() string { return "claude-jsonl" }

func (s *ClaudeSessionSource) Match(agent string) bool {
	return matchAgentFamily(agent, "claude")
}

func (s *ClaudeSessionSource) sessionRoot() string {
	if s.RootDir != "" {
		return s.RootDir
	}
	if env := firstNonEmpty(os.Getenv("DOK3_TUI_CLAUDE_SESSION_DIR"), os.Getenv("CLAUDE_SESSION_DIR")); env != "" {
		return env
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".claude", "projects")
}

func (s *ClaudeSessionSource) ReadActivity(ctx context.Context, _, _, sessionRef, _ string) SessionActivity {
	if sessionRef == "" {
		return SessionActivity{}
	}
	root := s.sessionRoot()
	if root == "" {
		return SessionActivity{}
	}
	path := findSessionFile(ctx, root, sessionRef)
	if path == "" {
		return SessionActivity{}
	}
	return parseClaudeSessionJSONL(path)
}

// GenericJSONLSessionSource reads arbitrary agent JSONL session files from user-configured directories.
type GenericJSONLSessionSource struct {
	Dirs []string
}

func (s *GenericJSONLSessionSource) Name() string      { return "generic-jsonl" }
func (s *GenericJSONLSessionSource) Match(string) bool { return len(s.Dirs) > 0 }

func (s *GenericJSONLSessionSource) ReadActivity(ctx context.Context, taskID, _, sessionRef, _ string) SessionActivity {
	key := nonEmpty(sessionRef, taskID)
	if key == "" {
		return SessionActivity{}
	}
	for _, dir := range s.Dirs {
		if ctx.Err() != nil {
			return SessionActivity{}
		}
		if p := findSessionFile(ctx, dir, key); p != "" {
			return parseGenericJSONL(p)
		}
	}
	return SessionActivity{}
}

func parseSessionDirEnv(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := filepath.SplitList(raw)
	if len(parts) == 1 && strings.Contains(raw, ",") {
		parts = strings.Split(raw, ",")
	}
	var out []string
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

var (
	sessionPathMu    sync.RWMutex
	sessionPathCache = map[string]string{}
)

func findSessionFile(ctx context.Context, root, sessionRef string) string {
	if root == "" || sessionRef == "" {
		return ""
	}
	cacheKey := root + "\x00" + sessionRef
	sessionPathMu.RLock()
	cached := sessionPathCache[cacheKey]
	sessionPathMu.RUnlock()
	if cached != "" && fileExists(cached) {
		return cached
	}
	if _, err := os.Stat(root); err != nil {
		return ""
	}
	var found string
	var foundMod time.Time
	visited := 0
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if ctx.Err() != nil {
			return filepath.SkipAll
		}
		if err != nil {
			return nil // ignore permission errors gracefully
		}
		visited++
		if visited > maxSessionWalkEntries {
			return filepath.SkipAll
		}
		if d.IsDir() {
			return nil
		}
		name := d.Name()
		if strings.HasSuffix(name, ".jsonl") && strings.Contains(name, sessionRef) {
			if info, err := d.Info(); err == nil {
				if found == "" || info.ModTime().After(foundMod) {
					found = path
					foundMod = info.ModTime()
				}
			} else if found == "" {
				found = path
			}
		}
		return nil
	})
	if found != "" {
		sessionPathMu.Lock()
		if len(sessionPathCache) > 512 {
			sessionPathCache = map[string]string{}
		}
		sessionPathCache[cacheKey] = found
		sessionPathMu.Unlock()
	}
	return found
}

func readTailJSONLines(path string, maxBytes int64) ([]string, time.Time) {
	f, err := os.Open(path)
	if err != nil {
		return nil, time.Time{}
	}
	defer f.Close()
	var mod time.Time
	if st, err := f.Stat(); err == nil {
		mod = st.ModTime()
		if st.Size() > maxBytes {
			_, _ = f.Seek(st.Size()-maxBytes, io.SeekStart)
		}
	}
	var lines []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "{") {
			lines = append(lines, line)
		}
	}
	return lines, mod
}

func readRawTailLines(path string, maxBytes int64, maxLines int) []string {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	if st, err := f.Stat(); err == nil && st.Size() > maxBytes {
		_, _ = f.Seek(st.Size()-maxBytes, io.SeekStart)
	}
	var lines []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	return lines
}

func parsePiSessionJSONL(path string) SessionActivity {
	act := SessionActivity{SourceName: "pi-jsonl", SessionFile: path}
	lines, mod := readTailJSONLines(path, maxSessionTailBytes)
	act.UpdatedAt = mod

	var entries []SessionEntry
	callTargets := map[string]string{} // toolCallId -> short target label
	lastTarget := ""

	for _, line := range lines {
		var row struct {
			Type      string `json:"type"`
			Timestamp string `json:"timestamp"`
			Message   struct {
				Role         string `json:"role"`
				Model        string `json:"model"`
				ToolCallID   string `json:"toolCallId"`
				ToolName     string `json:"toolName"`
				IsError      bool   `json:"isError"`
				ErrorMessage string `json:"errorMessage"`
				Usage        struct {
					Input  int64 `json:"input"`
					Output int64 `json:"output"`
				} `json:"usage"`
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal([]byte(line), &row) != nil || row.Type != "message" {
			continue
		}
		ts := shortISOClock(row.Timestamp)
		if row.Message.Model != "" {
			act.Model = row.Message.Model
		}
		if row.Message.Usage.Input > 0 {
			act.TokensIn = row.Message.Usage.Input
		}
		if row.Message.Usage.Output > 0 {
			act.TokensOut += row.Message.Usage.Output
		}
		if row.Message.ErrorMessage != "" {
			entries = append(entries, SessionEntry{
				Timestamp: ts,
				Kind:      EntryError,
				Title:     "ERROR",
				Body:      row.Message.ErrorMessage,
				IsError:   true,
			})
		}

		switch row.Message.Role {
		case "user":
			if txt := extractContentText(row.Message.Content); txt != "" {
				entries = append(entries, SessionEntry{
					Timestamp: ts,
					Kind:      EntryUser,
					Title:     "USER",
					Body:      txt,
				})
			}
		case "assistant":
			var parts []struct {
				Type      string          `json:"type"`
				ID        string          `json:"id"`
				Name      string          `json:"name"`
				Thinking  string          `json:"thinking"`
				Text      string          `json:"text"`
				Arguments json.RawMessage `json:"arguments"`
			}
			if json.Unmarshal(row.Message.Content, &parts) == nil {
				for _, pt := range parts {
					switch pt.Type {
					case "thinking":
						if th := strings.TrimSpace(pt.Thinking); th != "" {
							entries = append(entries, SessionEntry{
								Timestamp: ts,
								Kind:      EntryThinking,
								Title:     "THINKING",
								Body:      th,
							})
						}
					case "toolCall":
						argDesc := formatToolArgSummary(pt.Name, string(pt.Arguments))
						if pt.ID != "" {
							callTargets[pt.ID] = argDesc
						}
						lastTarget = argDesc
						entries = append(entries, SessionEntry{
							Timestamp: ts,
							Kind:      EntryToolCall,
							Title:     pt.Name,
							Body:      argDesc,
						})
					case "text":
						if tx := strings.TrimSpace(pt.Text); tx != "" {
							entries = append(entries, SessionEntry{
								Timestamp: ts,
								Kind:      EntryAssistant,
								Title:     "ASSISTANT",
								Body:      tx,
							})
						}
					}
				}
			}
		case "toolResult":
			outTxt := extractContentText(row.Message.Content)
			target := callTargets[row.Message.ToolCallID]
			if target == "" {
				target = lastTarget
			}
			title := row.Message.ToolName
			if target != "" {
				title = fmt.Sprintf("%s(%s)", row.Message.ToolName, FitPlain(target, 40))
			}
			entries = append(entries, SessionEntry{
				Timestamp: ts,
				Kind:      EntryToolOut,
				Title:     title,
				Body:      summarizeToolOutput(outTxt, row.Message.IsError),
				IsError:   row.Message.IsError,
			})
		}
	}

	if len(entries) > maxSessionEntries {
		entries = entries[len(entries)-maxSessionEntries:]
	}
	act.Entries = entries
	act.Latest = latestActionFromEntries(entries)
	return act
}

func parseCodexSessionJSONL(path string) SessionActivity {
	act := SessionActivity{SourceName: "codex-jsonl", SessionFile: path}
	lines, mod := readTailJSONLines(path, maxSessionTailBytes)
	act.UpdatedAt = mod

	var entries []SessionEntry
	callNames := map[string]string{}

	for _, line := range lines {
		var row struct {
			Type      string          `json:"type"`
			Timestamp string          `json:"timestamp"`
			Payload   json.RawMessage `json:"payload"`
		}
		if json.Unmarshal([]byte(line), &row) != nil {
			continue
		}
		ts := shortISOClock(row.Timestamp)
		switch row.Type {
		case "response_item":
			var p struct {
				Type      string `json:"type"`
				CallID    string `json:"call_id"`
				Name      string `json:"name"`
				Arguments string `json:"arguments"`
				Output    string `json:"output"`
				Role      string `json:"role"`
				Content   []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"content"`
			}
			if json.Unmarshal(row.Payload, &p) != nil {
				continue
			}
			switch p.Type {
			case "function_call":
				argDesc := formatToolArgSummary(p.Name, p.Arguments)
				if p.CallID != "" {
					callNames[p.CallID] = fmt.Sprintf("%s(%s)", p.Name, FitPlain(argDesc, 36))
				}
				entries = append(entries, SessionEntry{
					Timestamp: ts,
					Kind:      EntryToolCall,
					Title:     p.Name,
					Body:      argDesc,
				})
			case "function_call_output":
				title := nonEmpty(callNames[p.CallID], "tool")
				entries = append(entries, SessionEntry{
					Timestamp: ts,
					Kind:      EntryToolOut,
					Title:     title,
					Body:      summarizeToolOutput(p.Output, false),
				})
			case "message":
				var sb strings.Builder
				for _, c := range p.Content {
					if t := strings.TrimSpace(c.Text); t != "" {
						if sb.Len() > 0 {
							sb.WriteByte('\n')
						}
						sb.WriteString(t)
					}
				}
				if sb.Len() > 0 {
					kind := EntryAssistant
					title := "ASSISTANT"
					if p.Role == "user" {
						kind = EntryUser
						title = "USER"
					}
					entries = append(entries, SessionEntry{
						Timestamp: ts,
						Kind:      kind,
						Title:     title,
						Body:      sb.String(),
					})
				}
			}
		case "event_msg":
			var p struct {
				Type    string `json:"type"`
				Text    string `json:"text"`
				Message string `json:"message"`
				Info    *struct {
					TotalTokenUsage struct {
						InputTokens  int64 `json:"input_tokens"`
						OutputTokens int64 `json:"output_tokens"`
					} `json:"total_token_usage"`
				} `json:"info"`
			}
			if json.Unmarshal(row.Payload, &p) != nil {
				continue
			}
			switch p.Type {
			case "token_count":
				if p.Info != nil {
					act.TokensIn = p.Info.TotalTokenUsage.InputTokens
					act.TokensOut = p.Info.TotalTokenUsage.OutputTokens
				}
			case "agent_reasoning":
				if th := strings.TrimSpace(firstNonEmpty(p.Text, p.Message)); th != "" {
					entries = append(entries, SessionEntry{Timestamp: ts, Kind: EntryThinking, Title: "THINKING", Body: th})
				}
			case "agent_message":
				if tx := strings.TrimSpace(firstNonEmpty(p.Message, p.Text)); tx != "" {
					entries = append(entries, SessionEntry{Timestamp: ts, Kind: EntryAssistant, Title: "ASSISTANT", Body: tx})
				}
			}
		}
	}

	if len(entries) > maxSessionEntries {
		entries = entries[len(entries)-maxSessionEntries:]
	}
	act.Entries = entries
	act.Latest = latestActionFromEntries(entries)
	return act
}

func parseClaudeSessionJSONL(path string) SessionActivity {
	act := SessionActivity{SourceName: "claude-jsonl", SessionFile: path}
	lines, mod := readTailJSONLines(path, maxSessionTailBytes)
	act.UpdatedAt = mod

	var entries []SessionEntry
	callNames := map[string]string{}

	for _, line := range lines {
		var row struct {
			Type      string `json:"type"`
			Timestamp string `json:"timestamp"`
			Message   struct {
				Role    string          `json:"role"`
				Model   string          `json:"model"`
				Content json.RawMessage `json:"content"`
				Usage   struct {
					InputTokens  int64 `json:"input_tokens"`
					OutputTokens int64 `json:"output_tokens"`
				} `json:"usage"`
			} `json:"message"`
		}
		if json.Unmarshal([]byte(line), &row) != nil {
			continue
		}
		ts := shortISOClock(row.Timestamp)
		if row.Message.Model != "" {
			act.Model = row.Message.Model
		}
		if row.Message.Usage.InputTokens > 0 {
			act.TokensIn = row.Message.Usage.InputTokens
		}
		if row.Message.Usage.OutputTokens > 0 {
			act.TokensOut += row.Message.Usage.OutputTokens
		}
		role := nonEmpty(row.Message.Role, row.Type)
		switch role {
		case "user":
			var parts []struct {
				Type      string          `json:"type"`
				ToolUseID string          `json:"tool_use_id"`
				Text      string          `json:"text"`
				Content   json.RawMessage `json:"content"`
				IsError   bool            `json:"is_error"`
			}
			if json.Unmarshal(row.Message.Content, &parts) == nil && len(parts) > 0 {
				for _, pt := range parts {
					if pt.Type == "tool_result" {
						out := extractContentText(pt.Content)
						entries = append(entries, SessionEntry{
							Timestamp: ts,
							Kind:      EntryToolOut,
							Title:     nonEmpty(callNames[pt.ToolUseID], "tool"),
							Body:      summarizeToolOutput(out, pt.IsError),
							IsError:   pt.IsError,
						})
					} else if strings.TrimSpace(pt.Text) != "" {
						entries = append(entries, SessionEntry{Timestamp: ts, Kind: EntryUser, Title: "USER", Body: strings.TrimSpace(pt.Text)})
					}
				}
			} else if txt := extractContentText(row.Message.Content); txt != "" {
				entries = append(entries, SessionEntry{Timestamp: ts, Kind: EntryUser, Title: "USER", Body: txt})
			}
		case "assistant":
			var parts []struct {
				Type     string          `json:"type"`
				ID       string          `json:"id"`
				Name     string          `json:"name"`
				Thinking string          `json:"thinking"`
				Text     string          `json:"text"`
				Input    json.RawMessage `json:"input"`
			}
			if json.Unmarshal(row.Message.Content, &parts) == nil {
				for _, pt := range parts {
					switch pt.Type {
					case "thinking":
						if th := strings.TrimSpace(pt.Thinking); th != "" {
							entries = append(entries, SessionEntry{Timestamp: ts, Kind: EntryThinking, Title: "THINKING", Body: th})
						}
					case "tool_use":
						argDesc := formatToolArgSummary(pt.Name, string(pt.Input))
						if pt.ID != "" {
							callNames[pt.ID] = fmt.Sprintf("%s(%s)", pt.Name, FitPlain(argDesc, 36))
						}
						entries = append(entries, SessionEntry{Timestamp: ts, Kind: EntryToolCall, Title: pt.Name, Body: argDesc})
					case "text":
						if tx := strings.TrimSpace(pt.Text); tx != "" {
							entries = append(entries, SessionEntry{Timestamp: ts, Kind: EntryAssistant, Title: "ASSISTANT", Body: tx})
						}
					}
				}
			}
		}
	}

	if len(entries) > maxSessionEntries {
		entries = entries[len(entries)-maxSessionEntries:]
	}
	act.Entries = entries
	act.Latest = latestActionFromEntries(entries)
	return act
}

func parseGenericJSONL(path string) SessionActivity {
	act := SessionActivity{SourceName: "generic-jsonl", SessionFile: path}
	lines, mod := readTailJSONLines(path, maxSessionTailBytes)
	act.UpdatedAt = mod
	var entries []SessionEntry
	for _, line := range lines {
		var m map[string]any
		if json.Unmarshal([]byte(line), &m) != nil {
			continue
		}
		ts := shortISOClock(strField(m, "timestamp", "ts", "time"))
		role := strings.ToLower(strField(m, "role", "type", "event"))
		text := strField(m, "text", "content", "message", "output", "error")
		if text == "" {
			continue
		}
		kind := EntrySystem
		title := strings.ToUpper(nonEmpty(role, "EVENT"))
		switch {
		case strings.Contains(role, "user"):
			kind, title = EntryUser, "USER"
		case strings.Contains(role, "assist"):
			kind, title = EntryAssistant, "ASSISTANT"
		case strings.Contains(role, "think") || strings.Contains(role, "reason"):
			kind, title = EntryThinking, "THINKING"
		case strings.Contains(role, "tool"):
			kind, title = EntryToolCall, nonEmpty(strField(m, "tool", "name"), "TOOL")
		case strings.Contains(role, "err"):
			kind, title = EntryError, "ERROR"
		}
		entries = append(entries, SessionEntry{Timestamp: ts, Kind: kind, Title: title, Body: text, IsError: kind == EntryError})
	}
	if len(entries) > maxSessionEntries {
		entries = entries[len(entries)-maxSessionEntries:]
	}
	act.Entries = entries
	act.Latest = latestActionFromEntries(entries)
	return act
}

func strField(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func extractContentText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return strings.TrimSpace(s)
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &parts) == nil {
		var sb strings.Builder
		for _, p := range parts {
			if t := strings.TrimSpace(p.Text); t != "" {
				if sb.Len() > 0 {
					sb.WriteByte('\n')
				}
				sb.WriteString(t)
			}
		}
		return sb.String()
	}
	return ""
}

func summarizeToolOutput(raw string, isErr bool) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		if isErr {
			return "(오류 응답 비어 있음)"
		}
		return "(출력 없음)"
	}
	rawLines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	// Keep up to 12 non-empty lines so verbose mode can inspect output while compact mode shows 1-2 lines.
	const maxKeep = 12
	if len(rawLines) <= maxKeep {
		return raw
	}
	head := strings.Join(rawLines[:maxKeep], "\n")
	return fmt.Sprintf("%s\n… (+%d줄 더 있음)", head, len(rawLines)-maxKeep)
}

func formatToolArgSummary(name, rawArgs string) string {
	var m map[string]any
	if json.Unmarshal([]byte(rawArgs), &m) == nil {
		for _, k := range []string{"path", "file_path", "file", "filename", "filepath", "target"} {
			if v, ok := m[k].(string); ok && v != "" {
				return shortenHomePaths(v)
			}
		}
		for _, k := range []string{"cmd", "command"} {
			if v, ok := m[k].(string); ok && v != "" {
				return FitPlain(shortenHomePaths(v), 72)
			}
		}
		for _, k := range []string{"pattern", "query", "glob"} {
			if v, ok := m[k].(string); ok && v != "" {
				if p, ok := m["path"].(string); ok && p != "" {
					return fmt.Sprintf("%q in %s", FitPlain(v, 36), shortPath(p))
				}
				return fmt.Sprintf("%q", FitPlain(v, 54))
			}
		}
	}
	clean := SanitizeOneLine(rawArgs)
	if clean == "" || clean == "{}" {
		return ""
	}
	return FitPlain(shortenHomePaths(clean), 64)
}

func latestActionFromEntries(entries []SessionEntry) string {
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		switch e.Kind {
		case EntryError:
			return "✗ " + FitPlain(e.Body, 64)
		case EntryAssistant:
			return "◀ " + FitPlain(e.Body, 64)
		case EntryToolCall:
			if e.Body != "" {
				return fmt.Sprintf("⚙ %s %s", e.Title, FitPlain(e.Body, 52))
			}
			return "⚙ " + e.Title
		case EntryToolOut:
			if e.IsError {
				return fmt.Sprintf("✗ %s 실패: %s", e.Title, FitPlain(e.Body, 44))
			}
			// Show the meaningful tool+target instead of generic "toolResult"
			return fmt.Sprintf("✓ %s 완료", FitPlain(e.Title, 56))
		case EntryThinking:
			return "💭 " + FitPlain(e.Body, 64)
		case EntryRawTTY:
			if c := SanitizeOneLine(e.Body); c != "" {
				return FitPlain(c, 64)
			}
		}
	}
	return ""
}

func shortISOClock(ts string) string {
	if ts == "" {
		return ""
	}
	if t, err := time.Parse(time.RFC3339Nano, ts); err == nil {
		return t.Local().Format("15:04:05")
	}
	if len(ts) >= 19 {
		return ts[11:19]
	}
	return FitPlain(ts, 8)
}

func shortPath(p string) string {
	p = strings.TrimSpace(p)
	parts := strings.Split(filepath.ToSlash(p), "/")
	if len(parts) >= 2 {
		return parts[len(parts)-2] + "/" + parts[len(parts)-1]
	}
	return filepath.Base(p)
}

func shortenHomePaths(s string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return s
	}
	home = strings.TrimRight(filepath.ToSlash(home), "/")
	norm := filepath.ToSlash(s)
	if strings.Contains(norm, home+"/") {
		return strings.ReplaceAll(norm, home+"/", "~/")
	}
	return s
}
