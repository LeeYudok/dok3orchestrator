package board

// AwaitingAssignment reports whether the scheduler can consider a task for its first assignment.
func (t Task) AwaitingAssignment() bool {
	return t.State == "submitted" && t.Queue != nil && t.Job == nil && t.Queue.DispatchCount == 0
}

// QueueBlocker describes an unmet prerequisite for automatic assignment.
type QueueBlocker struct {
	Reason string
	Detail string
}

// QueuePrerequisiteBlockers reports current approval and dependency blockers
// without scheduling work or using an earlier scheduler evaluation.
func QueuePrerequisiteBlockers(tasks []Task) map[string]QueueBlocker {
	byID := indexTasksByID(tasks)
	blockers := make(map[string]QueueBlocker)
	for _, task := range tasks {
		if !task.AwaitingAssignment() {
			continue
		}
		if !task.Queue.Approved {
			blockers[task.TaskID] = QueueBlocker{ReasonAwaitingApproval, "사용자 승인 대기 중"}
			continue
		}
		if reason, detail := evalDependencies(task.Queue.DependsOn, byID); reason != "" {
			blockers[task.TaskID] = QueueBlocker{reason, detail}
		}
	}
	return blockers
}
