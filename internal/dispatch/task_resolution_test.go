package dispatch

import (
	"testing"

	"github.com/LeeYudok/dok3orchestrator/internal/board"
)

func TestTaskResolutionRequiresOperatorInStrictMode(t *testing.T) {
	d := newAuthorizationDispatcher(t)
	task, err := d.Board.UpsertTask("codex", "codex", "test", "input-required", "", "")
	if err != nil {
		t.Fatal(err)
	}
	args := map[string]any{
		"task_id": task.TaskID, "from_agent": "codex",
		"resolution": map[string]any{"outcome": "canceled", "reason": "Obsolete", "evidence": "PR was merged"},
	}
	requireToolError(t, d, strictAgentContext("codex"), "a2a_task_status", args)
	raw, err := d.CallTool(strictAdminContext(), "a2a_task_status", args)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := raw.(board.Task)
	if !ok || got.State != "canceled" || got.Resolution == nil || got.Resolution.ResolvedBy != "user" {
		t.Fatalf("unexpected operator resolution: %+v", raw)
	}
}

func TestParticipantCannotReopenResolvedTask(t *testing.T) {
	d := newAuthorizationDispatcher(t)
	task, err := d.Board.UpsertTask("codex", "codex", "test", "input-required", "", "")
	if err != nil {
		t.Fatal(err)
	}
	proof := board.TaskResolution{Outcome: "completed", Reason: "Externally finished", Evidence: "Merged change", ResolvedBy: "user"}
	if _, err := d.Board.ResolveInputRequired(task.TaskID, proof); err != nil {
		t.Fatal(err)
	}
	args := map[string]any{"task_id": task.TaskID, "state": "working"}
	if _, err := d.CallTool(strictAgentContext("codex"), "a2a_task_status", args); err == nil {
		t.Fatal("participant reopened an operator-resolved task")
	}
	got, err := d.Board.GetTask(task.TaskID)
	if err != nil || got.State != "completed" || got.Resolution == nil {
		t.Fatalf("resolution changed: %+v, %v", got, err)
	}
}
