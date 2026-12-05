package dispatch

import "github.com/LeeYudok/dok3orchestrator/internal/board"

func (d *Dispatcher) handleModeFailure(r *jobRun, job board.TaskJob, res jobTurn, reason string) turnOutcome {
	mode := acpModeFor(job, readOnlyJob(job))
	if d.failOverWithMode(r, reason, "", mode) {
		return turnOutcome{}
	}
	out, err := d.closeJob(r, res, "input-required", reason, func(j *board.TaskJob) {
		j.Phase, j.LastError = board.JobInterrupted, reason
	})
	return turnOutcome{done: true, out: out, err: err}
}

func supportsFallbackMode(backend jobBackend, requiredMode string) bool {
	if requiredMode == "" {
		return true
	}
	switch backend.(type) {
	case acpBackend:
		return true
	case codexBackend, claudeBackend, piBackend:
		return requiredMode == "plan"
	}
	return false
}
