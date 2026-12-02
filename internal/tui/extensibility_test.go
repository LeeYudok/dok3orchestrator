package tui

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func teaKeyRune(r rune) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}
}

type customAgentSessionSource struct{}

func (customAgentSessionSource) Name() string { return "custom-agent" }
func (customAgentSessionSource) Match(agent string) bool {
	return strings.EqualFold(agent, "my-custom-agent")
}
func (customAgentSessionSource) ReadActivity(_ context.Context, _, _, sessionRef, _ string) SessionActivity {
	return SessionActivity{
		SourceName: "custom-agent",
		Latest:     "custom live step for " + sessionRef,
		Entries: []SessionEntry{
			{Kind: EntryAssistant, Title: "CUSTOM", Body: "plugged in without editing core TUI"},
		},
	}
}

type customTTYAttacher struct{}

func (customTTYAttacher) Name() string           { return "custom-tty" }
func (customTTYAttacher) Match(c AgentCard) bool { return c.ID == "my-custom-agent" }
func (customTTYAttacher) BuildCommand(c AgentCard) (*exec.Cmd, error) {
	return exec.Command("echo", "attach", c.SessionRef), nil
}

func TestSessionRegistryExtensibilityAndParsers(t *testing.T) {
	tmp := t.TempDir()

	// 1. Pi JSONL parser
	piDir := filepath.Join(tmp, "pi")
	if err := os.MkdirAll(piDir, 0o755); err != nil {
		t.Fatal(err)
	}
	piFile := filepath.Join(piDir, "2026-01-01_sess-pi-1.jsonl")
	piData := strings.Join([]string{
		`{"type":"message","timestamp":"2026-01-01T10:00:00Z","message":{"role":"user","content":[{"type":"text","text":"Audit interfaces"}]}}`,
		`{"type":"message","timestamp":"2026-01-01T10:00:02Z","message":{"role":"assistant","model":"test-model","usage":{"input":500,"output":40},"content":[{"type":"thinking","thinking":"Checking interfaces"},{"type":"toolCall","id":"tc1","name":"read","arguments":{"path":"internal/tui/interfaces.go"}}]}}`,
		`{"type":"message","timestamp":"2026-01-01T10:00:03Z","message":{"role":"toolResult","toolCallId":"tc1","toolName":"read","isError":false,"content":[{"type":"text","text":"package tui\ntype BoardSource interface{}"}]}}`,
		`{"type":"message","timestamp":"2026-01-01T10:00:05Z","message":{"role":"assistant","model":"test-model","usage":{"input":700,"output":80},"content":[{"type":"text","text":"All interfaces are decoupled."}]}}`,
	}, "\n")
	if err := os.WriteFile(piFile, []byte(piData), 0o600); err != nil {
		t.Fatal(err)
	}

	// 2. Raw TTY log source
	ttyDir := filepath.Join(tmp, "tty")
	if err := os.MkdirAll(ttyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ttyDir, "task-tty-1.tty"), []byte("\x1b[32mLIVE TTY OUTPUT\x1b[0m\nsecond line\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	reg := &SessionRegistry{}
	reg.Register(&TTYLogSessionSource{Dir: ttyDir})
	reg.Register(&PiSessionSource{RootDir: piDir})
	reg.Register(customAgentSessionSource{})

	piAct := reg.ReadActivity(context.Background(), "t1", "pi", "sess-pi-1", tmp)
	if piAct.Model != "test-model" || piAct.TokensIn != 700 || len(piAct.Entries) != 5 {
		t.Fatalf("unexpected PiSessionSource result: %+v", piAct)
	}
	if !strings.Contains(piAct.Latest, "All interfaces are decoupled") {
		t.Fatalf("unexpected Pi latest action: %q", piAct.Latest)
	}

	ttyAct := reg.ReadActivity(context.Background(), "task-tty-1", "any-agent", "ref", tmp)
	if ttyAct.SourceName != "tty-log" || len(ttyAct.Entries) != 2 || ttyAct.Entries[0].Kind != EntryRawTTY {
		t.Fatalf("unexpected TTYLogSessionSource result: %+v", ttyAct)
	}

	customAct := reg.ReadActivity(context.Background(), "t2", "my-custom-agent", "ref-99", tmp)
	if customAct.SourceName != "custom-agent" || len(customAct.Entries) != 1 {
		t.Fatalf("unexpected custom SessionSource result: %+v", customAct)
	}
}

func TestTTYAttachRegistryCustomAndEnv(t *testing.T) {
	reg := DefaultTTYAttachRegistry()
	reg.Register(customTTYAttacher{})

	card := AgentCard{Role: RoleWorker, ID: "my-custom-agent", SessionRef: "sess-xyz", CWD: t.TempDir()}
	if !reg.CanAttach(card) {
		t.Fatal("expected custom TTY attacher to match")
	}
	cmd, err := reg.BuildCommand(card)
	if err != nil {
		t.Fatalf("BuildCommand failed: %v", err)
	}
	if got := strings.Join(cmd.Args, " "); !strings.Contains(got, "sess-xyz") {
		t.Fatalf("unexpected command args: %q", got)
	}

	// Verify env-based open attachment without Go code changes
	t.Setenv("DOK3_TUI_ATTACH_CMD_AIDER", "echo aider-attach {session} {task_id}")
	aiderCard := AgentCard{Role: RoleWorker, ID: "aider", TaskID: "task-7", SessionRef: "s-7"}
	if !reg.CanAttach(aiderCard) {
		t.Fatal("expected env-configured attacher to match")
	}
	envCmd, err := reg.BuildCommand(aiderCard)
	if err != nil {
		t.Fatalf("env BuildCommand failed: %v", err)
	}
	if got := strings.Join(envCmd.Args, " "); !strings.Contains(got, "s-7 task-7") {
		t.Fatalf("unexpected env command args: %q", got)
	}
}

func TestResolveConnDefaultsHasZeroHardcodedEndpoints(t *testing.T) {
	emptyHome := t.TempDir()
	t.Setenv("HOME", emptyHome)
	t.Setenv("USERPROFILE", emptyHome)
	t.Setenv("DOK3_TUI_ENDPOINT", "")
	t.Setenv("DOK3_TUI_GATEWAY", "")
	t.Setenv("OPENAI_BASE_URL", "")
	t.Setenv("OLLAMA_HOST", "")
	t.Setenv("DOK3_TUI_UPSTREAM", "")
	t.Setenv("DOK3_TUI_LLAMA", "")
	t.Setenv("LLAMA_SERVER_URL", "")
	t.Setenv("DOK3_TUI_GATEWAY_LOG_DIR", "")
	t.Setenv("DOK3_TUI_GATEWAY_LOG_FILE", "")
	t.Setenv("DOK3_TUI_TTY_LOG_DIR", "")

	var opts Options
	resolveConnDefaults(&opts)
	if opts.EndpointURL != "" || opts.UpstreamURL != "" || opts.GatewayLogDir != "" || opts.GatewayLogFile != "" {
		t.Fatalf("expected zero hardcoded defaults on clean machine, got %+v", opts)
	}
}

func TestMatchAgentFamilyDoesNotFalseMatchSubstrings(t *testing.T) {
	piSrc := &PiSessionSource{}
	piAttach := PiTTYAttacher{}

	for _, positive := range []string{"pi", "PI", "pi-fast", "pi_local", "local-pi", "team/pi"} {
		if !piSrc.Match(positive) {
			t.Errorf("PiSessionSource should match %q", positive)
		}
		if !piAttach.Match(AgentCard{Role: RoleWorker, ID: positive}) {
			t.Errorf("PiTTYAttacher should match %q", positive)
		}
	}
	for _, negative := range []string{"api", "copilot", "pipeline", "rapid", "spider", ""} {
		if piSrc.Match(negative) {
			t.Errorf("PiSessionSource falsely matched %q", negative)
		}
		if piAttach.Match(AgentCard{Role: RoleWorker, ID: negative}) {
			t.Errorf("PiTTYAttacher falsely matched %q", negative)
		}
	}
}

func TestDoubleAttachKeyIsGuarded(t *testing.T) {
	reg := &TTYAttachRegistry{}
	reg.Register(customTTYAttacher{})
	src := &stubBoardSource{snap: sampleTestSnapshot()}
	m := NewModelWithDeps(context.Background(), Dependencies{Board: src, TTYAttach: reg}, Options{Workspace: t.TempDir()})
	m.snap = src.snap
	m.snap.Tasks[0].Assignee = "my-custom-agent"
	m.rebuildCards()
	m.selectedIdx = 1
	m.selectedKey = m.allCards[1].Key

	// First 'a' sets attaching=true and returns prepare cmd
	next, cmd1 := m.handleKey(teaKeyRune('a'))
	m = next.(Model)
	if !m.attaching || cmd1 == nil {
		t.Fatalf("expected attaching=true and non-nil cmd on first 'a'")
	}
	// Second rapid 'a' must be ignored while attaching
	next, cmd2 := m.handleKey(teaKeyRune('a'))
	m = next.(Model)
	if cmd2 != nil {
		t.Fatalf("expected second rapid 'a' to be ignored while attaching")
	}
	// ttyAttachDoneMsg resets attaching=false
	next, _ = m.Update(ttyAttachDoneMsg{Agent: "my-custom-agent"})
	m = next.(Model)
	if m.attaching {
		t.Fatalf("expected attaching=false after ttyAttachDoneMsg")
	}
}
