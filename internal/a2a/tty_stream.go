package a2a

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/LeeYudok/dok3orchestrator/internal/board"
	"github.com/LeeYudok/dok3orchestrator/internal/dispatch"
	"github.com/LeeYudok/dok3orchestrator/internal/identity"
)

const (
	ttyInitialTailBytes = 96 * 1024
	ttyPollInterval     = 250 * time.Millisecond
	ttyPingInterval     = 15 * time.Second
)

type ttySource struct {
	kind string // tty-log | pi-jsonl | codex-jsonl | claude-jsonl | board
	path string
}

func handleTTYStream(d *dispatch.Dispatcher) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if isOrdinaryAgent(r) {
			if p, ok := identity.FromContext(r.Context()); ok && d.Board != nil {
				_ = d.Board.RecordAudit(board.AuditEntry{
					Event: "authz.denied", Actor: p.AgentID, SessionID: p.SessionID,
					Target: "GET /v4/tty/stream", Outcome: "denied", Reason: "operator authentication required",
				})
			}
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "operator authentication required"})
			return
		}
		taskID := strings.TrimSpace(r.PathValue("task_id"))
		if taskID == "" || filepath.Base(taskID) != taskID || strings.ContainsAny(taskID, "/\\ \t") {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid task_id"})
			return
		}
		if d.Board == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "board unavailable"})
			return
		}
		task, err := d.Board.GetTask(taskID)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "task not found"})
			return
		}
		flusher, ok := w.(http.Flusher)
		if !ok {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "streaming unsupported"})
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		w.Header().Set("X-Accel-Buffering", "no")
		streamTaskTTY(r, w, flusher, d.Board, task)
	}
}

func streamTaskTTY(r *http.Request, w http.ResponseWriter, flusher http.Flusher, b *board.Board, initial board.Task) {
	ctx := r.Context()
	st := &ttyStreamState{w: w, flusher: flusher, board: b, task: initial, lastState: initial.State}
	_ = st.poll()
	if isTerminalTaskState(st.task.State) {
		writeSSE(w, flusher, "done", map[string]any{"state": st.task.State})
		return
	}

	ticker := time.NewTicker(ttyPollInterval)
	pinger := time.NewTicker(ttyPingInterval)
	defer ticker.Stop()
	defer pinger.Stop()
	idleAfterDone := 0

	for {
		select {
		case <-ctx.Done():
			return
		case <-pinger.C:
			_, _ = io.WriteString(w, ": ping\n\n")
			flusher.Flush()
		case <-ticker.C:
			got := st.poll()
			if isTerminalTaskState(st.task.State) {
				if got {
					idleAfterDone = 0
					continue
				}
				idleAfterDone++
				if idleAfterDone >= 4 {
					writeSSE(w, flusher, "done", map[string]any{"state": st.task.State})
					return
				}
			}
		}
	}
}

type ttyStreamState struct {
	w                 http.ResponseWriter
	flusher           http.Flusher
	board             *board.Board
	task              board.Task
	lastState         string
	curSrc            ttySource
	offset            int64
	partial           string
	sentBoardFallback bool
}

func (s *ttyStreamState) poll() bool {
	if fresh, err := s.board.GetTask(s.task.TaskID); err == nil {
		s.task = fresh
		if s.task.State != s.lastState {
			s.lastState = s.task.State
			writeSSE(s.w, s.flusher, "status", map[string]any{"state": s.task.State})
		}
	}
	src := resolveTTYSource(s.board.TTYLogDir(), s.task)
	if src.kind != s.curSrc.kind || src.path != s.curSrc.path {
		s.curSrc = src
		s.offset = 0
		s.partial = ""
		meta := map[string]any{
			"task_id":  s.task.TaskID,
			"assignee": s.task.Assignee,
			"state":    s.task.State,
			"source":   src.kind,
		}
		if src.path != "" {
			meta["file"] = filepath.Base(src.path)
		}
		writeSSE(s.w, s.flusher, "meta", meta)
	}
	if s.curSrc.path != "" {
		lines, nextOff, nextPartial := readIncrementalLines(s.curSrc.path, s.offset, s.partial)
		s.offset, s.partial = nextOff, nextPartial
		sentAny := false
		for _, raw := range lines {
			for _, out := range formatTTYLine(s.curSrc.kind, raw) {
				writeSSE(s.w, s.flusher, "line", map[string]any{"text": out})
				sentAny = true
			}
		}
		return sentAny
	}
	if !s.sentBoardFallback {
		s.sentBoardFallback = true
		for _, out := range formatBoardFallback(s.task) {
			writeSSE(s.w, s.flusher, "line", map[string]any{"text": out})
		}
	}
	return false
}

func isTerminalTaskState(state string) bool {
	return state == "completed" || state == "failed" || state == "canceled"
}

func writeSSE(w http.ResponseWriter, flusher http.Flusher, event string, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, data)
	flusher.Flush()
}

func handleTaskRetry(d *dispatch.Dispatcher) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if isOrdinaryAgent(r) {
			if p, ok := identity.FromContext(r.Context()); ok && d.Board != nil {
				_ = d.Board.RecordAudit(board.AuditEntry{
					Event: "authz.denied", Actor: p.AgentID, SessionID: p.SessionID,
					Target: "POST /v4/tasks/retry", Outcome: "denied", Reason: "operator authentication required",
				})
			}
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "operator authentication required"})
			return
		}
		taskID := strings.TrimSpace(r.PathValue("task_id"))
		if taskID == "" || filepath.Base(taskID) != taskID || strings.ContainsAny(taskID, "/\\ \t") {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid task_id"})
			return
		}
		task, err := d.RetryTask(taskID)
		if err != nil {
			status := dispatchErrorStatus(err, http.StatusBadRequest)
			if errors.Is(err, board.ErrTaskNotFound) {
				status = http.StatusNotFound
			}
			writeJSON(w, status, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"task_id": task.TaskID, "state": task.State, "assignee": task.Assignee})
	}
}
