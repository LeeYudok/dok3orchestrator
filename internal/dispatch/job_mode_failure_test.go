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

func TestModeRejectionDoesNotRetryOrPrompt(t *testing.T) {
	for _, behavior := range []string{"auto-only", "reject"} {
		t.Run(behavior, func(t *testing.T) {
			acptest.TestMode(t, behavior)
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
			if task.State != "input-required" || task.Job.Phase != board.JobInterrupted || task.Job.Attempts != 1 ||
				!strings.Contains(task.Job.LastError, "ACP 실행 모드 거절") {
				t.Fatalf("rejected mode was not recorded: %+v", task.Job)
			}
			methods := readMethodLog(t, path)
			if slices.Contains(methods, "session/prompt") || slices.Contains(methods, "session/set_mode") != (behavior == "reject") {
				t.Fatalf("unexpected requests: %v", methods)
			}
		})
	}
}

func TestPlanModeRejectionFallsBackReadOnly(t *testing.T) {
	acptest.TestMode(t, "reject")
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
