package board

import "fmt"

// FailJobStart records a failed checkout or job setup without consuming a turn.
// An empty runner is valid only while the delegation has no job spec.
func (b *Board) FailJobStart(taskID, runner, cwd, reason string) error {
	return b.withLock(func() error {
		st, err := b.load()
		if err != nil {
			return err
		}
		i := findTask(st.Tasks, taskID)
		if i < 0 {
			return fmt.Errorf("%s: 태스크를 찾을 수 없음", taskID)
		}
		t := &st.Tasks[i]
		if terminalState(t.State) || t.NeedsOutcomeReconciliation() {
			return fmt.Errorf("%s: %w", taskID, ErrJobClosed)
		}
		switch {
		case runner == "" && t.Job != nil:
			return fmt.Errorf("%s: %w", taskID, ErrNotJobOwner)
		case runner == "":
			t.Job = &TaskJob{Agent: t.Assignee, Prompt: t.Title, Cwd: cwd}
		default:
			if err := ownedOpen(t, runner); err != nil {
				return err
			}
		}
		t.Job.LastError = reason
		if _, err := addMessageReply(&st, t.Assignee, t.Creator, reason, "reply", taskID, "failed", t.SessionRef, "", t.CreatorSession, MessageContract()); err != nil {
			return err
		}
		return b.save(st)
	})
}
