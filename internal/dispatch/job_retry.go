package dispatch

import (
	"fmt"
	"os"
	"strings"

	"github.com/LeeYudok/dok3orchestrator/internal/board"
)

// RetryTask 는 failed·input-required·canceled 상태의 태스크를 즉시 working 으로 되살려 재실행한다.
func (d *Dispatcher) RetryTask(taskID string) (board.Task, error) {
	if d.Board == nil {
		return board.Task{}, fmt.Errorf("보드가 초기화되지 않았습니다")
	}
	if d.isActiveJob(taskID) {
		return board.Task{}, fmt.Errorf("%s: 이미 실행 중인 작업입니다", taskID)
	}
	task, err := d.Board.ReopenTaskForRetry(taskID, runnerID, os.Getpid())
	if err != nil {
		return board.Task{}, err
	}
	if reason := d.resumeJob(task); reason != "" {
		d.interruptJob(task.TaskID, "수동 재실행 실패: "+reason)
		return board.Task{}, fmt.Errorf("%s: %s", taskID, reason)
	}
	return task, nil
}

func wakeupResumePrompt(original, lastError string, wakeups, maxWakeups int) string {
	b := &strings.Builder{}
	fmt.Fprintf(b, "직전 실행이 실패·중단되어 자동 기상(%d/%d)으로 재실행됐다. 작업 폴더의 현재 상태와 직전 오류를 먼저 확인하고, "+
		"원인을 해결해 끝까지 완료하라. 이미 끝낸 단계는 반복하지 마라.", wakeups, maxWakeups)
	if strings.TrimSpace(lastError) != "" {
		b.WriteString("\n\n직전 오류:\n" + strings.TrimSpace(lastError))
	}
	b.WriteString("\n\n원래 요청:\n\n" + original)
	return b.String()
}
