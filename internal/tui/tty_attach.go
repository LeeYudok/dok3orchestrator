package tui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/LeeYudok/dok3orchestrator/internal/agents"
)

// TTYAttachRegistry resolves an interactive CLI command to attach the user's real TTY
// directly to a selected agent session. External callers can Register custom attachers
// without modifying core TUI code.
type TTYAttachRegistry struct {
	mu        sync.RWMutex
	attachers []TTYAttacher
}

func DefaultTTYAttachRegistry() *TTYAttachRegistry {
	reg := &TTYAttachRegistry{}
	reg.Register(CustomEnvTTYAttacher{})
	reg.Register(PiTTYAttacher{})
	reg.Register(CodexTTYAttacher{})
	reg.Register(ClaudeTTYAttacher{})
	return reg
}

func (r *TTYAttachRegistry) Register(a TTYAttacher) {
	if a == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.attachers = append(r.attachers, a)
}

// Prepend adds a high-priority attacher ahead of built-in defaults.
func (r *TTYAttachRegistry) Prepend(a TTYAttacher) {
	if a == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.attachers = append([]TTYAttacher{a}, r.attachers...)
}

func (r *TTYAttachRegistry) CanAttach(card AgentCard) bool {
	if r == nil || card.Role != RoleWorker {
		return false
	}
	r.mu.RLock()
	list := append([]TTYAttacher(nil), r.attachers...)
	r.mu.RUnlock()
	for _, a := range list {
		if a.Match(card) {
			return true
		}
	}
	return false
}

func (r *TTYAttachRegistry) BuildCommand(card AgentCard) (*exec.Cmd, error) {
	if r == nil {
		return nil, fmt.Errorf("TTY attacher registry가 초기화되지 않았습니다")
	}
	r.mu.RLock()
	list := append([]TTYAttacher(nil), r.attachers...)
	r.mu.RUnlock()
	for _, a := range list {
		if a.Match(card) {
			return a.BuildCommand(card)
		}
	}
	return nil, fmt.Errorf("에이전트 %q에 대한 TTY 어태처가 없습니다 (DOK3_TUI_ATTACH_CMD로 설정 가능)", card.ID)
}

// CustomEnvTTYAttacher enables ANY external agent or wrapper (tmux, zellij, docker, custom CLI)
// via DOK3_TUI_ATTACH_CMD_<AGENT> or DOK3_TUI_ATTACH_CMD.
// Placeholders: {agent}, {session}, {session_file}, {cwd}, {task_id}
type CustomEnvTTYAttacher struct{}

func (CustomEnvTTYAttacher) Name() string { return "custom-env" }

func (CustomEnvTTYAttacher) resolveTemplate(agent string) string {
	norm := strings.ToUpper(strings.NewReplacer("-", "_", ".", "_", " ", "_").Replace(agent))
	if norm != "" {
		if v := strings.TrimSpace(os.Getenv("DOK3_TUI_ATTACH_CMD_" + norm)); v != "" {
			return v
		}
	}
	return strings.TrimSpace(os.Getenv("DOK3_TUI_ATTACH_CMD"))
}

func (a CustomEnvTTYAttacher) Match(card AgentCard) bool {
	return card.Role == RoleWorker && a.resolveTemplate(card.ID) != ""
}

func (a CustomEnvTTYAttacher) BuildCommand(card AgentCard) (*exec.Cmd, error) {
	tmpl := a.resolveTemplate(card.ID)
	if tmpl == "" {
		return nil, fmt.Errorf("DOK3_TUI_ATTACH_CMD 미설정")
	}
	repl := strings.NewReplacer(
		"{agent}", card.ID,
		"{session}", card.SessionRef,
		"{session_file}", card.SessionFile,
		"{cwd}", nonEmpty(card.Worktree, card.CWD),
		"{task_id}", card.TaskID,
	)
	fields := strings.Fields(repl.Replace(tmpl))
	if len(fields) == 0 {
		return nil, fmt.Errorf("빈 TTY 어태치 명령")
	}
	bin, err := exec.LookPath(fields[0])
	if err != nil {
		return nil, fmt.Errorf("명령을 찾을 수 없음: %s", fields[0])
	}
	cmd := exec.Command(bin, fields[1:]...)
	if dir := validDir(nonEmpty(card.Worktree, card.CWD)); dir != "" {
		cmd.Dir = dir
	}
	return cmd, nil
}

// PiTTYAttacher attaches directly to Pi's real interactive TTY for a worker session.
type PiTTYAttacher struct{}

func (PiTTYAttacher) Name() string { return "pi" }

func (PiTTYAttacher) Match(card AgentCard) bool {
	return card.Role == RoleWorker && matchAgentFamily(card.ID, "pi")
}

func (PiTTYAttacher) BuildCommand(card AgentCard) (*exec.Cmd, error) {
	bin, baseArgs := resolveAgentBinary(card.ID, "A2A_PI_COMMAND", "pi")
	resolved, err := exec.LookPath(bin)
	if err != nil {
		return nil, fmt.Errorf("pi CLI를 찾을 수 없습니다: %w", err)
	}
	args := append([]string{}, baseArgs...)
	switch {
	case card.SessionFile != "" && fileExists(card.SessionFile):
		args = append(args, "--session", card.SessionFile)
	case card.SessionRef != "":
		args = append(args, "--session-id", card.SessionRef)
	default:
		args = append(args, "--continue")
	}
	cmd := exec.Command(resolved, args...)
	if dir := validDir(nonEmpty(card.Worktree, card.CWD)); dir != "" {
		cmd.Dir = dir
	}
	return cmd, nil
}

// CodexTTYAttacher attaches directly to Codex's real interactive TTY session.
type CodexTTYAttacher struct{}

func (CodexTTYAttacher) Name() string { return "codex" }

func (CodexTTYAttacher) Match(card AgentCard) bool {
	return card.Role == RoleWorker && matchAgentFamily(card.ID, "codex")
}

func (CodexTTYAttacher) BuildCommand(card AgentCard) (*exec.Cmd, error) {
	bin, baseArgs := resolveAgentBinary(card.ID, "A2A_CODEX_COMMAND", "codex")
	resolved, err := exec.LookPath(bin)
	if err != nil {
		return nil, fmt.Errorf("codex CLI를 찾을 수 없습니다: %w", err)
	}
	args := append([]string{}, baseArgs...)
	if card.SessionRef != "" {
		args = append(args, "resume", card.SessionRef)
	}
	cmd := exec.Command(resolved, args...)
	if dir := validDir(nonEmpty(card.Worktree, card.CWD)); dir != "" {
		cmd.Dir = dir
	}
	return cmd, nil
}

// ClaudeTTYAttacher attaches directly to Claude Code's real interactive TTY session.
type ClaudeTTYAttacher struct{}

func (ClaudeTTYAttacher) Name() string { return "claude" }

func (ClaudeTTYAttacher) Match(card AgentCard) bool {
	return card.Role == RoleWorker && matchAgentFamily(card.ID, "claude")
}

func (ClaudeTTYAttacher) BuildCommand(card AgentCard) (*exec.Cmd, error) {
	bin, baseArgs := resolveAgentBinary(card.ID, "A2A_CLAUDE_COMMAND", "claude")
	resolved, err := exec.LookPath(bin)
	if err != nil {
		return nil, fmt.Errorf("claude CLI를 찾을 수 없습니다: %w", err)
	}
	args := append([]string{}, baseArgs...)
	if card.SessionRef != "" {
		args = append(args, "--resume", card.SessionRef)
	}
	cmd := exec.Command(resolved, args...)
	if dir := validDir(nonEmpty(card.Worktree, card.CWD)); dir != "" {
		cmd.Dir = dir
	}
	return cmd, nil
}

func resolveAgentBinary(agentID, envKey, fallback string) (string, []string) {
	if envKey != "" {
		if parts := strings.Fields(os.Getenv(envKey)); len(parts) > 0 {
			return parts[0], parts[1:]
		}
	}
	for _, c := range agents.Cards() {
		if strings.EqualFold(c.ID, agentID) && c.Executor != nil && len(c.Executor.Command) > 0 {
			return c.Executor.Command[0], c.Executor.Command[1:]
		}
	}
	return fallback, nil
}

func fileExists(p string) bool {
	if p == "" {
		return false
	}
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func validDir(dir string) string {
	if dir == "" {
		return ""
	}
	clean := filepath.Clean(dir)
	if st, err := os.Stat(clean); err == nil && st.IsDir() {
		return clean
	}
	return ""
}
