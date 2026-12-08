package board

import (
	"path/filepath"
	"testing"
)

func TestBuildInitialPlanAndSync(t *testing.T) {
	prompt := "## 목표\n스토리지 구축\n\n## 범위\n1. 오브젝트 스토리지 초기화\n2. 인덱스 스냅샷 연동\n3. 검색 노드 적재 및 flush\n"
	steps := BuildInitialPlan(prompt, "fallback", 100)
	if len(steps) != 3 {
		t.Fatalf("len(steps) = %d, want 3: %+v", len(steps), steps)
	}
	if steps[0].Title != "오브젝트 스토리지 초기화" || steps[2].Title != "검색 노드 적재 및 flush" {
		t.Fatalf("unexpected parsed titles: %+v", steps)
	}

	// Default 3-step fallback when prompt has no list
	def := BuildInitialPlan("단순 작업 요청", "단순 작업", 100)
	if len(def) != 3 {
		t.Fatalf("default plan len = %d, want 3", len(def))
	}

	// Working state advances plan based on sync messages
	task := Task{
		TaskID:   "task-1",
		Assignee: "pi",
		State:    "working",
		Job:      &TaskJob{Prompt: prompt, Phase: "running", Attempts: 1},
		Messages: []Message{
			{FromAgent: "pi", Intent: "sync", Content: "오브젝트 스토리지 완료"},
			{FromAgent: "pi", Intent: "sync", Content: "인덱스 스냅샷 업로드 중"},
		},
	}
	view := EnsureTaskPlanView(task)
	if view.Plan[0].Status != "done" || view.Plan[1].Status != "in_progress" || view.Plan[2].Status != "pending" {
		t.Fatalf("unexpected working plan statuses: %+v", view.Plan)
	}
	if view.LiveAction != "인덱스 스냅샷 업로드 중" {
		t.Fatalf("LiveAction = %q, want latest sync", view.LiveAction)
	}

	// Completed marks all done
	task.State = "completed"
	doneView := EnsureTaskPlanView(task)
	for i, s := range doneView.Plan {
		if s.Status != "done" {
			t.Fatalf("step %d status = %q, want done", i, s.Status)
		}
	}

	// Failed marks current step failed with last_error detail
	task.State = "failed"
	task.Job.LastError = "storage flush timeout"
	failView := EnsureTaskPlanView(task)
	if failView.Plan[2].Status != "failed" || failView.Plan[2].Detail != "storage flush timeout" {
		t.Fatalf("unexpected failed step: %+v", failView.Plan)
	}
}

func TestUpdateTaskPlanPersists(t *testing.T) {
	store := New(filepath.Join(t.TempDir(), "board.json"))
	created, err := store.UpsertTask("user", "pi", "작업 A", "working", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(created.Plan) != 3 {
		t.Fatalf("initial auto plan len = %d, want 3", len(created.Plan))
	}
	updated, err := store.UpdateTaskPlan(created.TaskID, []PlanStep{
		{ID: "p1", Title: "버킷 생성", Status: "done", Detail: "index-data 생성 완료"},
		{ID: "p2", Title: "검색 적재", Status: "in_progress", Detail: "20건 flush 중"},
	}, "20건 flush 실행 중")
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.Plan) != 2 || updated.Plan[0].Status != "done" || updated.LiveAction != "20건 flush 실행 중" {
		t.Fatalf("unexpected updated task: %+v", updated)
	}
	done, total := PlanProgress(updated)
	if done != 1 || total != 2 {
		t.Fatalf("PlanProgress = %d/%d, want 1/2", done, total)
	}
}
