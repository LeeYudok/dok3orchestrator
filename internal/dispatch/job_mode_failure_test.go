package dispatch

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LeeYudok/dok3orchestrator/internal/acp/acptest"
	"github.com/LeeYudok/dok3orchestrator/internal/board"
)

func TestModeFailureRetriesOnlyUncertainRejections(t *testing.T) {
	for _, tc := range []struct {
		behavior, reason   string
		attempts, requests int
	}{
		{"auto-only", "ACP 실행 모드 거절", 1, 0},
		{"-32602", "ACP 실행 모드 거절", 1, 1},
		{"-32603", "ACP 실행 모드 요청 실패", 3, 3},
	} {
		t.Run(tc.behavior, func(t *testing.T) {
			acptest.TestMode(t, tc.behavior)
			path := filepath.Join(t.TempDir(), "methods")
			acptest.LogMethods(t, path)
			d := newTestDispatcher(t, newMockPool(t))
			raw, err := d.CallTool(context.Background(), "acp_delegate_to_agy", map[string]any{
				"prompt": "review", "mode": "plan", "fallback": "none", "max_attempts": 3.0,
			})
			if err != nil {
				t.Fatal(err)
			}
			task := mustTask(t, d, raw.(AgyDelegateResult).TaskID)
			if task.State != "input-required" || task.Job.Phase != board.JobInterrupted || task.Job.Attempts != tc.attempts ||
				!strings.Contains(task.Job.LastError, tc.reason) {
				t.Fatalf("rejected mode was not recorded: %+v", task.Job)
			}
			methods := readMethodLog(t, path)
			modeRequests := 0
			for _, method := range methods {
				if method == "session/set_mode" {
					modeRequests++
				}
			}
			if slices.Contains(methods, "session/prompt") || modeRequests != tc.requests {
				t.Fatalf("unexpected requests: %v", methods)
			}
		})
	}
}

func TestPlanModeFailureFallsBackReadOnly(t *testing.T) {
	acptest.TestMode(t, "-32603")
	writeFakeCodexScript(t, `case " $* " in
  *" -s read-only "*) ;;
  *) exit 1 ;;
esac
printf '%s\n' '{"type":"thread.started","thread_id":"fixture"}' '{"type":"item.completed","item":{"type":"agent_message","text":"EVIDENCE: mock read-only execution\nDOK3_DONE"}}'`)
	d := newTestDispatcher(t, newMockPool(t))
	raw, err := d.CallTool(context.Background(), "acp_delegate_to_agy", map[string]any{
		"prompt": "review", "mode": "plan", "fallback": []any{"codex"},
	})
	if err != nil {
		t.Fatal(err)
	}
	task := mustTask(t, d, raw.(AgyDelegateResult).TaskID)
	if task.State != "completed" || task.Job.Agent != "codex" || task.Job.Sandbox != "read-only" || len(task.Job.Handoffs) != 1 {
		t.Fatalf("read-only handoff failed: %+v", task.Job)
	}
}
