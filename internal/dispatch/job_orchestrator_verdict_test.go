package dispatch

import (
	"context"
	"strings"
	"testing"

	"github.com/LeeYudok/dok3orchestrator/internal/acp"
	"github.com/LeeYudok/dok3orchestrator/internal/board"
)

type stubJudgeBackend struct {
	turns []string
	idx   int
}

func (s *stubJudgeBackend) turn(_ context.Context, _ *agyTurn, _ string, _ func(string)) (jobTurn, error) {
	resp := ""
	if s.idx < len(s.turns) {
		resp = s.turns[s.idx]
	} else if len(s.turns) > 0 {
		resp = s.turns[len(s.turns)-1]
	}
	s.idx++
	return jobTurn{TurnResult: acp.TurnResult{Response: resp, StopReason: "end_turn"}}, nil
}

func (*stubJudgeBackend) reconnect(context.Context, string, string) error { return nil }
func (*stubJudgeBackend) protocol() string                                { return "stub" }

func TestEvidenceReportSkipsDoneMarkerRuleAndUsesCoordinatorJudge(t *testing.T) {
	d := newTestDispatcher(t, newMockPool(t))
	// 활성 지휘자를 agy 로 지정 (별도 judge_agents 미설정)
	if _, err := d.Board.AssignCoordinator("user", "agy", "test orchestrator", board.DefaultLeaseTTL, []string{"agy"}); err != nil {
		t.Fatalf("AssignCoordinator: %v", err)
	}
	if got := d.activeCoordinatorJudge(); got != "agy" {
		t.Fatalf("activeCoordinatorJudge() = %q, want agy", got)
	}

	// 워커 응답에 DOK3_DONE 은 없지만 구체적 EVIDENCE 가 있으면 룰베이스 재시도 없이 judgeOrComplete 로 진입
	task, err := d.Board.UpsertTask("user", "agy", "evidence report", "working", "task-orch-verdict-1", "")
	if err != nil {
		t.Fatalf("UpsertTask: %v", err)
	}
	jobSpec := board.TaskJob{
		Agent: "agy", Prompt: "산출물 생성", Cwd: t.TempDir(),
		Resume: board.ResumeSession, Phase: board.JobRunning,
		UntilDone: true, Attempts: 1, MaxAttempts: 3, Judge: judgeAuto,
		Runner: runnerID,
	}
	if _, err := d.Board.UpdateTaskJob(task.TaskID, &jobSpec, nil); err != nil {
		t.Fatalf("UpdateTaskJob: %v", err)
	}

	// stubBackend 가 DOK3_DONE 없이 EVIDENCE 만 보고 → judge(mockPool)는 VERDICT 없으므로 판정 생략 후 완료
	stub := &stubJudgeBackend{turns: []string{"구현 완료.\nEVIDENCE: internal/a2a/server.go:116 확인 및 go test 통과"}}
	r := &jobRun{
		agentID: "agy",
		backend: stub,
		prompt:  jobSpec.Prompt,
		t:       agyTurn{from: "user", cwd: jobSpec.Cwd, prompt: jobSpec.Prompt, taskID: task.TaskID},
	}
	res, oc := d.runJobTurn(context.Background(), r, jobSpec)
	if !oc.done {
		t.Fatalf("expected turn to finish via judgeOrComplete without DOK3_DONE, got continue prompt=%q", r.prompt)
	}
	if !strings.Contains(res.Response, "EVIDENCE:") {
		t.Fatalf("unexpected response: %q", res.Response)
	}
	got := mustTask(t, d, task.TaskID)
	if got.State != "completed" {
		t.Fatalf("state = %s, want completed (verdict=%q, err=%q)", got.State, got.Job.Verdict, got.Job.LastError)
	}

	// eligibleJudges 가 별도 judge_agents 없이도 활성 지휘자(agy)를 판정자로 자동 등록하는지 확인
	cands := d.eligibleJudges(r, jobSpec)
	if len(cands) != 1 || cands[0].id != "agy" {
		t.Fatalf("eligibleJudges = %+v, want [agy]", cands)
	}
}
