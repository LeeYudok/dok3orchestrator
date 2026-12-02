package tui

import (
	"time"

	"github.com/LeeYudok/dok3orchestrator/internal/board"
)

// Options configures the dok3orchestrator ecosystem TUI.
type Options struct {
	Workspace      string
	EndpointURL    string // Optional LLM API / proxy URL for health & model probes
	UpstreamURL    string // Optional upstream model server URL (e.g. llama-server / vLLM)
	GatewayLogDir  string // Optional JSONL gateway log directory (DOK3_TUI_GATEWAY_LOG_DIR)
	GatewayLogFile string // Optional plain gateway log file (DOK3_TUI_GATEWAY_LOG_FILE)
	TTYLogDir      string // Optional raw live TTY/stream log dir (DOK3_TUI_TTY_LOG_DIR)
	DarkTheme      bool
	PollInterval   time.Duration
}

type RoleGroup string

const (
	RoleOrchestrator RoleGroup = "orchestrator"
	RoleWorker       RoleGroup = "worker"
	RoleAuxiliary    RoleGroup = "auxiliary"
)

type AgentState string

const (
	StateWorking AgentState = "working"
	StateQueued  AgentState = "queued"
	StateDone    AgentState = "done"
	StateFailed  AgentState = "failed"
	StateIdle    AgentState = "idle"
	StateHealthy AgentState = "healthy"
	StateOffline AgentState = "offline"
)

type LiveProcess struct {
	PID     int
	RSSKB   int64
	Elapsed string
	Kind    string
	Command string
}

type GatewayCall struct {
	Timestamp string
	Status    int
	Caller    string
	Method    string
	Path      string
	Model     string
	TTFTMs    int64
	DurMs     int64
	PromptTok int64
	OutTok    int64
	Error     string
}

type InfraStatus struct {
	EndpointURL     string
	EndpointOK      bool
	EndpointErr     string
	EndpointModels  []string
	UpstreamURL     string
	UpstreamOK      bool
	UpstreamModels  []string
	LoadedModels    []string
	UpstreamErr     string
	RecentTokPerSec float64
	TotalRecentReq  int
	RecentErrCount  int
	RecentCalls     []GatewayCall
	Processes       []LiveProcess
	Pool            board.PoolStatus
	Coord           *board.CoordinatorLease
	CheckedAt       time.Time
}

// SessionEntryKind classifies a single rendered block inside the isolated Live Session box.
type SessionEntryKind string

const (
	EntryUser      SessionEntryKind = "user"
	EntryThinking  SessionEntryKind = "thinking"
	EntryToolCall  SessionEntryKind = "tool_call"
	EntryToolOut   SessionEntryKind = "tool_out"
	EntryAssistant SessionEntryKind = "assistant"
	EntryError     SessionEntryKind = "error"
	EntrySystem    SessionEntryKind = "system"
	EntryRawTTY    SessionEntryKind = "raw_tty"
)

// SessionEntry represents one chronological turn/event from an agent's real live session.
type SessionEntry struct {
	Timestamp string
	Kind      SessionEntryKind
	Title     string // e.g., tool name or role header
	Body      string // full text, args, or output preview
	IsError   bool
}

// SessionActivity holds real-time transcript entries, current status line, and token metrics
// extracted from a live worker's session file or raw TTY stream.
type SessionActivity struct {
	SourceName  string
	SessionFile string
	Model       string
	Latest      string
	Entries     []SessionEntry
	TokensIn    int64
	TokensOut   int64
	UpdatedAt   time.Time
}

type AgentCard struct {
	Key            string
	Role           RoleGroup
	ID             string // e.g., "agy", "pi", "codex", "claude", custom agent ID
	Badge          string // session_name, role badge, or short label
	State          AgentState
	Model          string
	Sandbox        string
	TaskID         string
	SessionRef     string
	SessionFile    string
	SessionSource  string
	LiveAction     string
	SessionEntries []SessionEntry
	TokensIn       int64
	TokensOut      int64
	GroupID        string
	CWD            string
	Worktree       string
	PID            int
	RSSKB          int64
	Attempts       int
	MaxAttempts    int
	CreatedAt      time.Time
	UpdatedAt      time.Time
	Subtitle       string // Concise task title or infrastructure description
	StatusLine     string // Real-time current action or live probe status
	Phase          string
	Prompt         string
	LastError      string
	Verdict        string
	Messages       []board.Message
	CanCancel      bool
	CanAttach      bool
}

type DiffSnapshot struct {
	Seq       uint64
	CardKey   string
	Dir       string
	Branch    string
	StatusOut string
	DiffStat  string
	DiffBody  string
	Err       string
	UpdatedAt time.Time
}

type BoardPollResult struct {
	Seq      uint64
	Snapshot board.Snapshot
	Pool     board.PoolStatus
	Infra    InfraStatus
	Sessions map[string]SessionActivity // taskID -> live session activity
	Err      error
}
