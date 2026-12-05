package board

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// TaskResolution records an operator's disposition of an unresolved task.
// This is separate from the worker's verdict and original execution error.
type TaskResolution struct {
	Outcome    string  `json:"outcome"`
	Reason     string  `json:"reason"`
	Evidence   string  `json:"evidence"`
	NextTaskID string  `json:"next_task_id,omitempty"`
	ResolvedBy string  `json:"resolved_by"`
	ResolvedAt float64 `json:"resolved_at"`
}

func (r TaskResolution) terminalState() (string, error) {
	if r.Reason == "" || r.Evidence == "" {
		return "", fmt.Errorf("종결 사유와 근거를 모두 입력해야 합니다")
	}
	if utf8.RuneCountInString(r.Reason) > 500 || utf8.RuneCountInString(r.Evidence) > 1000 {
		return "", fmt.Errorf("종결 사유는 500자, 근거는 1000자 이내여야 합니다")
	}
	switch r.Outcome {
	case "handed-off":
		if r.NextTaskID == "" {
			return "", fmt.Errorf("이어받을 작업 ID가 필요합니다")
		}
		return "canceled", nil
	case "completed", "canceled":
		if r.NextTaskID != "" {
			return "", fmt.Errorf("이어받을 작업 ID는 인계 처리에서만 사용합니다")
		}
		return r.Outcome, nil
	default:
		return "", fmt.Errorf("처리 값은 completed, canceled, handed-off 중 하나여야 합니다")
	}
}

// NeedsOutcomeReconciliation reports a stopped job whose result is missing from the task state.
func (t Task) NeedsOutcomeReconciliation() bool {
	return t.State == "submitted" && t.Job != nil && t.Job.Phase == JobDone
}

func validateTaskStateUpdate(task Task, state string) error {
	if state == task.State {
		return nil
	}
	if task.Resolution != nil {
		return fmt.Errorf("종결 기록이 있는 작업은 상태를 바꿀 수 없습니다")
	}
	if task.NeedsOutcomeReconciliation() {
		return fmt.Errorf("종료 결과가 누락된 작업은 사유와 근거를 남겨 종결해야 합니다")
	}
	if terminalState(task.State) && task.Job != nil && task.Job.Phase == JobDone && !terminalState(state) {
		return fmt.Errorf("실행이 끝난 작업은 진행 상태로 되돌릴 수 없습니다")
	}
	return nil
}

// ResolveTask records the operator outcome for input-required tasks and stopped jobs
// with a missing outcome. The job error, checkpoint and messages remain available.
func (b *Board) ResolveTask(taskID string, resolution TaskResolution) (Task, error) {
	resolution.Reason = strings.TrimSpace(resolution.Reason)
	resolution.Evidence = strings.TrimSpace(resolution.Evidence)
	resolution.NextTaskID = strings.TrimSpace(resolution.NextTaskID)
	state, err := resolution.terminalState()
	if err != nil {
		return Task{}, err
	}

	var out Task
	err = b.withLock(func() error {
		st, err := b.load()
		if err != nil {
			return err
		}
		idx := findTask(st.Tasks, taskID)
		if idx < 0 {
			return fmt.Errorf("%s: %w", taskID, ErrTaskNotFound)
		}
		task := &st.Tasks[idx]
		if alreadyResolved(task, state, resolution) {
			out = attachMessages(*task, st.Messages)
			return nil
		}
		if task.State != "input-required" && !task.NeedsOutcomeReconciliation() {
			return fmt.Errorf("입력 필요 상태이거나 종료 결과가 누락된 작업만 종결 처리할 수 있습니다")
		}
		if err := validateResolutionSuccessor(st.Tasks, taskID, resolution.NextTaskID); err != nil {
			return err
		}
		resolution.ResolvedAt = nowSeconds()
		task.State, task.UpdatedAt, task.Resolution = state, resolution.ResolvedAt, &resolution
		if task.Job != nil {
			task.Job.Phase = JobDone
		}
		out = attachMessages(*task, st.Messages)
		return b.save(st)
	})
	return out, err
}

func alreadyResolved(task *Task, state string, resolution TaskResolution) bool {
	if task.State != state || task.Resolution == nil {
		return false
	}
	resolution.ResolvedAt = task.Resolution.ResolvedAt
	return *task.Resolution == resolution
}

func validateResolutionSuccessor(tasks []Task, sourceID, nextID string) error {
	if nextID == "" {
		return nil
	}
	idx := findTask(tasks, nextID)
	if sourceID == nextID || idx < 0 || (!tasks[idx].AwaitingAssignment() && tasks[idx].State != "working") {
		return fmt.Errorf("이어받을 작업은 별도의 대기 또는 진행 중 작업이어야 합니다")
	}
	return nil
}
