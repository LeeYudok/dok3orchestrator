package tui

import (
	"context"
	"os/exec"

	"github.com/LeeYudok/dok3orchestrator/internal/board"
)

// BoardSource abstracts board state reads and task cancellation so the TUI is
// decoupled from a local in-process Dispatcher (ready for remote HTTP/A2A or mock tests).
type BoardSource interface {
	Snapshot(ctx context.Context) (board.Snapshot, board.PoolStatus, error)
	CancelTask(ctx context.Context, taskID, sessionRef string) error
}

// SessionSource reads live transcript/stream data for an agent worker.
// Register custom implementations on SessionRegistry to support arbitrary agents.
type SessionSource interface {
	Name() string
	Match(agent string) bool
	ReadActivity(ctx context.Context, taskID, agent, sessionRef, cwd string) SessionActivity
}

// TTYAttacher builds an interactive *exec.Cmd that attaches the user's real terminal
// TTY directly to a worker's live or resumable CLI session.
type TTYAttacher interface {
	Name() string
	Match(card AgentCard) bool
	BuildCommand(card AgentCard) (*exec.Cmd, error)
}

// InfraProbe inspects optional endpoints, logs, and OS processes.
type InfraProbe interface {
	Probe(ctx context.Context, opts Options, pool board.PoolStatus, coord *board.CoordinatorLease) InfraStatus
}

// GatewayLogSource reads recent structured LLM API call records from an external log.
type GatewayLogSource interface {
	ReadRecent(ctx context.Context, maxEntries int) ([]GatewayCall, error)
}

// ProcessProbe lists running agent/orchestrator processes in an OS-safe way.
type ProcessProbe interface {
	List(ctx context.Context) ([]LiveProcess, error)
}

// DiffProvider inspects workspace/worktree VCS changes for a selected card.
type DiffProvider interface {
	Collect(ctx context.Context, seq uint64, cardKey, dir string) DiffSnapshot
}

// Dependencies bundles every pluggable service boundary used by the TUI.
// Any nil field falls back to its built-in default implementation.
type Dependencies struct {
	Board      BoardSource
	Sessions   *SessionRegistry
	TTYAttach  *TTYAttachRegistry
	Infra      InfraProbe
	Diff       DiffProvider
	AgentNames func() []string
	Now        func() int64
}
