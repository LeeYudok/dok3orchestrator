package a2a

import (
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/LeeYudok/dok3orchestrator/internal/board"
	"github.com/LeeYudok/dok3orchestrator/internal/dispatch"
	"github.com/LeeYudok/dok3orchestrator/internal/identity"
)

const orchPollInterval = 500 * time.Millisecond

type orchFeedEntry struct {
	Key    string  `json:"-"`
	TS     float64 `json:"ts"`
	Time   string  `json:"time"`
	Kind   string  `json:"kind"` // coord | delegate | live | report | verdict | wakeup | error | resolve
	Actor  string  `json:"actor"`
	Target string  `json:"target,omitempty"`
	TaskID string  `json:"task_id,omitempty"`
	Badge  string  `json:"badge"`
	Text   string  `json:"text"`
}

func handleOrchestratorStream(d *dispatch.Dispatcher) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if isOrdinaryAgent(r) {
			if p, ok := identity.FromContext(r.Context()); ok && d.Board != nil {
				_ = d.Board.RecordAudit(board.AuditEntry{
					Event: "authz.denied", Actor: p.AgentID, SessionID: p.SessionID,
					Target: "GET /v4/orchestrator/stream", Outcome: "denied", Reason: "operator authentication required",
				})
			}
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "operator authentication required"})
			return
		}
		if d.Board == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "board unavailable"})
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
		streamOrchestratorFeed(r, w, flusher, d.Board)
	}
}

func streamOrchestratorFeed(r *http.Request, w http.ResponseWriter, flusher http.Flusher, b *board.Board) {
	ctx := r.Context()
	seen := make(map[string]bool)
	emit := func(initial bool) {
		entries := collectOrchEntries(b)
		if initial && len(entries) > 80 {
			entries = entries[len(entries)-80:]
		}
		for _, e := range entries {
			if seen[e.Key] {
				continue
			}
			seen[e.Key] = true
			writeSSE(w, flusher, "entry", e)
		}
	}

	writeSSE(w, flusher, "meta", map[string]any{"status": "connected"})
	emit(true)

	ticker := time.NewTicker(orchPollInterval)
	pinger := time.NewTicker(ttyPingInterval)
	defer ticker.Stop()
	defer pinger.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-pinger.C:
			_, _ = io.WriteString(w, ": ping\n\n")
			flusher.Flush()
		case <-ticker.C:
			emit(false)
		}
	}
}

func collectOrchEntries(b *board.Board) []orchFeedEntry {
	var out []orchFeedEntry
	if lease, err := b.GetCoordinator(); err == nil && lease != nil && lease.Leader != "" {
		st := board.CoordinatorStatus(lease, time.Now())
		ts := lease.UpdatedAt
		if ts <= 0 {
			ts = float64(time.Now().Unix())
		}
		out = append(out, orchFeedEntry{
			Key:   fmt.Sprintf("coord:%s:%d:%s", lease.Leader, lease.Term, st),
			TS:    ts,
			Time:  formatUnixClock(ts),
			Kind:  "coord",
			Actor: "ORCH " + lease.Leader,
			Badge: fmt.Sprintf("T%d · %s", lease.Term, st),
			Text:  fmt.Sprintf("지휘자 %s (%s)", lease.Leader, st),
		})
	}
	tasks, err := b.ListTasks(60)
	if err != nil {
		return out
	}
	for _, t := range tasks {
		tCopy := t
		if full, err := b.GetTask(t.TaskID); err == nil {
			tCopy = full
		}
		enrichOneTask(&tCopy)
		out = append(out, taskToOrchEntries(tCopy)...)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].TS < out[j].TS })
	return out
}

func taskToOrchEntries(t board.Task) []orchFeedEntry {
	var out []orchFeedEntry
	worker := workerLabel(t)
	creator := t.Creator
	if creator == "" {
		creator = "ORCH"
	}
	goal := compactRunes(t.Title, 140)
	if t.Job != nil && goal == "" {
		goal = compactRunes(t.Job.Prompt, 140)
	}
	out = append(out, orchFeedEntry{
		Key:    "task:start:" + t.TaskID,
		TS:     t.CreatedAt,
		Time:   formatUnixClock(t.CreatedAt),
		Kind:   "delegate",
		Actor:  creator,
		Target: worker,
		TaskID: t.TaskID,
		Badge:  "위임",
		Text:   goal,
	})
	for _, m := range t.Messages {
		if m.Intent == "delegate" || strings.TrimSpace(m.Content) == "" {
			continue
		}
		kind, badge := "report", "보고"
		if m.Intent == "sync" {
			badge = "진행"
		}
		out = append(out, orchFeedEntry{
			Key:    "msg:" + m.MessageID,
			TS:     m.CreatedAt,
			Time:   formatUnixClock(m.CreatedAt),
			Kind:   kind,
			Actor:  m.FromAgent,
			Target: m.ToAgent,
			TaskID: t.TaskID,
			Badge:  badge,
			Text:   compactRunes(m.Content, 200),
		})
	}
	if t.State == "working" && t.LiveAction != "" {
		nowTS := float64(time.Now().UnixNano()) / 1e9
		out = append(out, orchFeedEntry{
			Key:    "live:" + t.TaskID + ":" + t.LiveAction,
			TS:     nowTS,
			Time:   formatUnixClock(nowTS),
			Kind:   "live",
			Actor:  worker,
			TaskID: t.TaskID,
			Badge:  "실행",
			Text:   compactRunes(t.LiveAction, 180),
		})
	}
	if t.Job != nil && t.Job.Wakeups > 0 {
		out = append(out, orchFeedEntry{
			Key:    fmt.Sprintf("wakeup:%s:%d", t.TaskID, t.Job.Wakeups),
			TS:     t.UpdatedAt - 0.02,
			Time:   formatUnixClock(t.UpdatedAt),
			Kind:   "wakeup",
			Actor:  "ORCH",
			Target: worker,
			TaskID: t.TaskID,
			Badge:  fmt.Sprintf("기상 %d/%d", t.Job.Wakeups, t.Job.MaxWakeups),
			Text:   "실패·중단 자동 기상 재실행",
		})
	}
	if t.Job != nil && strings.TrimSpace(t.Job.Verdict) != "" {
		txt := t.Job.Verdict
		if strings.TrimSpace(t.Job.VerdictEvidence) != "" {
			txt += " — " + compactRunes(t.Job.VerdictEvidence, 160)
		}
		out = append(out, orchFeedEntry{
			Key:    "verdict:" + t.TaskID + ":" + t.Job.Verdict,
			TS:     t.UpdatedAt - 0.01,
			Time:   formatUnixClock(t.UpdatedAt),
			Kind:   "verdict",
			Actor:  "ORCH",
			Target: worker,
			TaskID: t.TaskID,
			Badge:  "판정",
			Text:   txt,
		})
	}
	if (t.State == "failed" || t.State == "input-required") && t.Job != nil && t.Job.LastError != "" {
		out = append(out, orchFeedEntry{
			Key:    "err:" + t.TaskID + ":" + t.State + ":" + t.Job.LastError,
			TS:     t.UpdatedAt,
			Time:   formatUnixClock(t.UpdatedAt),
			Kind:   "error",
			Actor:  worker,
			TaskID: t.TaskID,
			Badge:  t.State,
			Text:   compactRunes(t.Job.LastError, 180),
		})
	}
	if t.Resolution != nil {
		out = append(out, orchFeedEntry{
			Key:    fmt.Sprintf("resolve:%s:%.0f", t.TaskID, t.Resolution.ResolvedAt),
			TS:     t.Resolution.ResolvedAt,
			Time:   formatUnixClock(t.Resolution.ResolvedAt),
			Kind:   "resolve",
			Actor:  t.Resolution.ResolvedBy,
			Target: worker,
			TaskID: t.TaskID,
			Badge:  "종결 · " + t.Resolution.Outcome,
			Text:   compactRunes(t.Resolution.Reason+" ("+t.Resolution.Evidence+")", 180),
		})
	}
	return out
}

func workerLabel(t board.Task) string {
	if t.Job != nil && strings.TrimSpace(t.Job.SessionName) != "" {
		return t.Job.SessionName
	}
	if t.Assignee != "" {
		return t.Assignee + ":" + t.TaskID
	}
	return t.TaskID
}

func formatUnixClock(sec float64) string {
	if sec <= 0 {
		return "--:--:--"
	}
	return time.Unix(int64(sec), 0).Format("15:04:05")
}
