package dispatch

import (
	"context"
	"fmt"

	"github.com/LeeYudok/dok3orchestrator/internal/agents"
	"github.com/LeeYudok/dok3orchestrator/internal/board"
)

func (d *Dispatcher) callTaskResolution(ctx context.Context, args map[string]any) (any, error) {
	actor := d.PrivilegedActor(ctx)
	if actor == "" {
		actor = d.Caller
		if actor == "" {
			actor = agents.User
		}
	}
	if actor != agents.User {
		return nil, ErrToolForbidden
	}
	taskID := strArg(args, "task_id", "")
	data, _ := args["resolution"].(map[string]any)
	if taskID == "" || data == nil || strArg(args, "state", "") != "" || boolArg(args, "active_only", false) {
		return nil, fmt.Errorf("종결 처리에는 작업 ID와 resolution만 지정해야 합니다")
	}
	resolution := board.TaskResolution{
		Outcome: strArg(data, "outcome", ""), Reason: strArg(data, "reason", ""),
		Evidence: strArg(data, "evidence", ""), NextTaskID: strArg(data, "next_task_id", ""),
		ResolvedBy: actor,
	}
	task, err := d.Board.ResolveInputRequired(taskID, resolution)
	if err != nil {
		return nil, err
	}
	d.triggerSchedule()
	return task, nil
}
