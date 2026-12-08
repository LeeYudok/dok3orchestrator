package monitor

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/LeeYudok/dok3orchestrator/internal/board"
)

// OrchestrationRun 은 하나의 오케스트레이터 작업 세션(그룹·명명 세션·배치) 단위로
// 하위 서브워커 태스크와 Todo 달성률을 묶은 집계 뷰다.
type OrchestrationRun struct {
	RunID        string   `json:"run_id"`
	Label        string   `json:"label"`
	Leader       string   `json:"leader"`
	Status       string   `json:"status"` // working | attention | failed | completed | canceled | idle
	TaskIDs      []string `json:"task_ids"`
	WorkingCount int      `json:"working_count"`
	DoneCount    int      `json:"done_count"`
	FailedCount  int      `json:"failed_count"`
	PlanDone     int      `json:"plan_done"`
	PlanTotal    int      `json:"plan_total"`
	StartedAt    string   `json:"started_at,omitempty"`
	UpdatedAt    string   `json:"updated_at,omitempty"`
}

type runAccum struct {
	run     OrchestrationRun
	minTime float64
	maxTime float64
}

func buildOrchestrationRuns(tasks []board.Task, defaultLeader string) []OrchestrationRun {
	byKey := make(map[string]*runAccum)
	order := make([]string, 0)

	for _, t := range tasks {
		if t.Job == nil && t.GroupID == "" && t.State != "working" {
			continue
		}
		key, label := runKeyForTask(t)
		acc, ok := byKey[key]
		if !ok {
			leader := defaultLeader
			if leader == "" {
				leader = t.Creator
			}
			if leader == "" || leader == "user" {
				leader = t.Assignee
			}
			acc = &runAccum{
				run: OrchestrationRun{
					RunID:   key,
					Label:   label,
					Leader:  leader,
					TaskIDs: []string{},
				},
				minTime: t.CreatedAt,
				maxTime: t.UpdatedAt,
			}
			byKey[key] = acc
			order = append(order, key)
		}
		acc.run.TaskIDs = append(acc.run.TaskIDs, t.TaskID)
		if t.CreatedAt > 0 && (acc.minTime == 0 || t.CreatedAt < acc.minTime) {
			acc.minTime = t.CreatedAt
		}
		if t.UpdatedAt > acc.maxTime {
			acc.maxTime = t.UpdatedAt
		}
		switch t.State {
		case "working", "submitted":
			acc.run.WorkingCount++
		case "completed":
			acc.run.DoneCount++
		case "failed", "canceled", "input-required":
			acc.run.FailedCount++
		}
		done, total := board.PlanProgress(t)
		acc.run.PlanDone += done
		acc.run.PlanTotal += total
	}

	runs := make([]OrchestrationRun, 0, len(order))
	for _, key := range order {
		acc := byKey[key]
		acc.run.StartedAt = formatSeconds(acc.minTime)
		acc.run.UpdatedAt = formatSeconds(acc.maxTime)
		acc.run.Status = deriveRunStatus(acc.run)
		runs = append(runs, acc.run)
	}

	sort.Slice(runs, func(i, j int) bool {
		ri, rj := runStatusOrder(runs[i].Status), runStatusOrder(runs[j].Status)
		if ri != rj {
			return ri < rj
		}
		if runs[i].UpdatedAt != runs[j].UpdatedAt {
			return runs[i].UpdatedAt > runs[j].UpdatedAt
		}
		return runs[i].RunID < runs[j].RunID
	})
	return runs
}

func runKeyForTask(t board.Task) (key string, label string) {
	if g := strings.TrimSpace(t.GroupID); g != "" {
		return "group:" + g, g
	}
	if t.Job != nil {
		if s := strings.TrimSpace(t.Job.SessionName); s != "" {
			// "작업명/워커명" 계층 세션명은 상위 작업명 단위로 하나의 작업(Run)에 묶는다.
			if parent, _, ok := strings.Cut(s, "/"); ok && strings.TrimSpace(parent) != "" {
				parent = strings.TrimSpace(parent)
				return "job:" + parent, parent
			}
			return "session:" + s, s
		}
	}
	if t.Queue != nil {
		if sc := strings.TrimSpace(t.Queue.Scope); sc != "" {
			return "scope:" + sc, sc
		}
	}
	// 그룹/세션명이 없는 단독 작업은 10분 단위 시간 배치로 묶음
	bucket := int64(t.CreatedAt) / 600
	ts := time.Unix(bucket*600, 0).UTC().Format("01-02 15:04")
	return fmt.Sprintf("batch:%d", bucket), "batch-" + ts
}

func deriveRunStatus(r OrchestrationRun) string {
	if r.WorkingCount > 0 {
		return "working"
	}
	if r.FailedCount > 0 && r.DoneCount == 0 {
		return "failed"
	}
	if r.FailedCount > 0 {
		return "attention"
	}
	if r.DoneCount > 0 {
		return "completed"
	}
	return "idle"
}

func runStatusOrder(status string) int {
	switch status {
	case "working":
		return 0
	case "attention":
		return 1
	case "failed":
		return 2
	case "completed":
		return 3
	default:
		return 4
	}
}
