package dispatch

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/LeeYudok/dok3orchestrator/internal/board"
)

func TestAutoWakeupFailedTaskAndManualRetry(t *testing.T) {
	d := newTestDispatcher(t, newMockPool(t))
	cwd := t.TempDir()

	// 1. failed 상태 + NotBefore 경과 → RecoverJobs() 가 자동 기상(wakeupResumePrompt)해 완료까지 실행
	task, err := d.Board.UpsertTask("user", "agy", "wakeup test", "failed", "task-wake-1", "")
	if err != nil {
		t.Fatalf("UpsertTask: %v", err)
	}
	_, err = d.Board.UpdateTaskJob(task.TaskID, &board.TaskJob{
		Agent:        "agy",
		Prompt:       "finish work",
		Cwd:          cwd,
		Resume:       board.ResumeSession,
		Phase:        board.JobDone,
		Attempts:     3,
		MaxAttempts:  3,
		Wakeups:      0,
		MaxWakeups:   2,
		NotBefore:    float64(time.Now().Add(-time.Second).UnixNano()) / 1e9,
		LastError:    "previous boom",
		SkipEvidence: true,
	}, nil)
	if err != nil {
		t.Fatalf("UpdateTaskJob: %v", err)
	}

	rep, err := d.RecoverJobs()
	if err != nil {
		t.Fatalf("RecoverJobs: %v", err)
	}
	if len(rep.Resumed) != 1 || rep.Resumed[0] != "task-wake-1" {
		t.Fatalf("RecoverJobs resumed = %+v, want [task-wake-1]", rep)
	}
	d.Wait()
	got := mustTask(t, d, "task-wake-1")
	if got.State != "completed" || got.Job.Wakeups != 1 {
		t.Fatalf("after wakeup = %s/wakeups=%d, want completed/1", got.State, got.Job.Wakeups)
	}

	// 2. canceled 상태 → d.RetryTask() 수동 재실행으로 working → completed
	_, _ = d.Board.UpsertTask("user", "agy", "manual retry", "canceled", "task-retry-1", "")
	_, err = d.Board.UpdateTaskJob("task-retry-1", &board.TaskJob{
		Agent:        "agy",
		Prompt:       "retry work",
		Cwd:          cwd,
		Resume:       board.ResumeManual,
		Phase:        board.JobDone,
		Attempts:     1,
		MaxAttempts:  2,
		LastError:    "canceled earlier",
		SkipEvidence: true,
	}, nil)
	if err != nil {
		t.Fatalf("UpdateTaskJob(retry): %v", err)
	}
	reopened, err := d.RetryTask("task-retry-1")
	if err != nil {
		t.Fatalf("RetryTask: %v", err)
	}
	if reopened.State != "working" || reopened.Job.Resume != board.ResumeSession {
		t.Fatalf("reopened = %+v, want working/resume=session", reopened)
	}
	d.Wait()
	retried := mustTask(t, d, "task-retry-1")
	if retried.State != "completed" {
		t.Fatalf("after RetryTask state = %s, want completed", retried.State)
	}
}

func TestRetryTaskErrors(t *testing.T) {
	d := &Dispatcher{Board: board.New(filepath.Join(t.TempDir(), "a2a_board.json"))}
	if _, err := d.RetryTask("task-missing"); err == nil {
		t.Fatal("expected error for missing task")
	}
}
