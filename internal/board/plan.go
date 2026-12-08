package board

import (
	"fmt"
	"regexp"
	"strings"
)

// PlanStep 은 서브워커가 Goal 을 달성하기 위해 순차적으로 수행하는 Todo 단계다.
type PlanStep struct {
	ID        string  `json:"id"`
	Title     string  `json:"title"`
	Status    string  `json:"status"` // pending | in_progress | done | failed | skipped
	Detail    string  `json:"detail,omitempty"`
	UpdatedAt float64 `json:"updated_at,omitempty"`
}

var (
	reNumberedStep = regexp.MustCompile(`^\s*(\d+)[\.\)]\s+(.+)$`)
	reCheckboxStep = regexp.MustCompile(`^\s*[-*]\s*\[([ xX])\]\s+(.+)$`)
)

// BuildInitialPlan 은 프롬프트·제목에서 서브워커 실행 계획(Todo)을 추출하고,
// 명시된 단계가 없으면 기본 3단계 플랜을 생성해 모든 서브워커가 항상 플랜을 갖도록 보장한다.
func BuildInitialPlan(prompt, title string, now float64) []PlanStep {
	if steps := parsePlanFromText(prompt, now); len(steps) > 0 {
		return steps
	}
	if steps := parsePlanFromText(title, now); len(steps) > 0 {
		return steps
	}
	return []PlanStep{
		{ID: "step-1", Title: "목표 분석 및 작업 준비", Status: "pending", UpdatedAt: now},
		{ID: "step-2", Title: "핵심 작업 실행", Status: "pending", UpdatedAt: now},
		{ID: "step-3", Title: "결과 검증 및 완료 보고", Status: "pending", UpdatedAt: now},
	}
}

func parsePlanFromText(text string, now float64) []PlanStep {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	lines := strings.Split(text, "\n")
	// 1. 체크박스 목록(- [ ] / - [x])이 있으면 우선 추출
	var checks []PlanStep
	for _, line := range lines {
		if m := reCheckboxStep.FindStringSubmatch(line); m != nil {
			st := "pending"
			if strings.EqualFold(m[1], "x") {
				st = "done"
			}
			title := cleanStepTitle(m[2])
			if title != "" {
				checks = append(checks, PlanStep{
					ID:        fmt.Sprintf("step-%d", len(checks)+1),
					Title:     title,
					Status:    st,
					UpdatedAt: now,
				})
			}
		}
	}
	if len(checks) >= 2 {
		return capPlanSteps(checks, 12)
	}

	// 2. ## 범위 / ## 계획 / ## Plan / ## 작업 단계 섹션의 번호 목록 우선 추출
	inPlanSection := false
	hasSectionHeader := false
	var scoped []PlanStep
	var global []PlanStep
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "##") || strings.HasPrefix(trim, "[작업 단계]") {
			lower := strings.ToLower(trim)
			if strings.Contains(lower, "범위") || strings.Contains(lower, "계획") ||
				strings.Contains(lower, "plan") || strings.Contains(lower, "todo") ||
				strings.Contains(lower, "작업 단계") || strings.Contains(lower, "단계") {
				inPlanSection = true
				hasSectionHeader = true
			} else {
				inPlanSection = false
			}
			continue
		}
		// 최상위 번호 목록(들여쓰기 0~2칸)만 스텝으로 추출
		leadingSpaces := len(line) - len(strings.TrimLeft(line, " \t"))
		if leadingSpaces > 2 {
			continue
		}
		if m := reNumberedStep.FindStringSubmatch(line); m != nil {
			title := cleanStepTitle(m[2])
			if title == "" {
				continue
			}
			step := PlanStep{
				Title:     title,
				Status:    "pending",
				UpdatedAt: now,
			}
			if inPlanSection {
				step.ID = fmt.Sprintf("step-%d", len(scoped)+1)
				scoped = append(scoped, step)
			} else {
				step.ID = fmt.Sprintf("step-%d", len(global)+1)
				global = append(global, step)
			}
		}
	}
	if hasSectionHeader && len(scoped) > 0 {
		return capPlanSteps(scoped, 12)
	}
	if len(global) >= 2 {
		return capPlanSteps(global, 12)
	}
	return nil
}

func cleanStepTitle(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimSuffix(s, ":")
	s = strings.ReplaceAll(s, "**", "")
	runes := []rune(s)
	if len(runes) > 96 {
		return string(runes[:95]) + "…"
	}
	return s
}

func capPlanSteps(steps []PlanStep, max int) []PlanStep {
	if len(steps) <= max {
		return steps
	}
	return steps[:max]
}

// EnsureTaskPlanView 는 반환용 Task 복사본에 항상 플랜(Todo)과 실시간 활동 요약(LiveAction)을 채운다.
// 이미 명시적으로 기록된 플랜이 있으면 존중하되, 태스크 상태·sync 메시지·실패 사유를 반영해 정합성을 맞춘다.
func EnsureTaskPlanView(t Task) Task {
	prompt := ""
	if t.Job != nil {
		prompt = t.Job.Prompt
	}
	if len(t.Plan) == 0 {
		t.Plan = BuildInitialPlan(prompt, t.Title, t.CreatedAt)
	} else {
		copied := make([]PlanStep, len(t.Plan))
		copy(copied, t.Plan)
		t.Plan = copied
	}

	syncMsgs := make([]Message, 0)
	for _, m := range t.Messages {
		if m.Intent == "sync" && m.FromAgent == t.Assignee {
			syncMsgs = append(syncMsgs, m)
		}
	}

	// 최신 실시간 활동(LiveAction) 채우기
	if strings.TrimSpace(t.LiveAction) == "" {
		if len(syncMsgs) > 0 {
			t.LiveAction = firstLineSummary(syncMsgs[len(syncMsgs)-1].Content, 110)
		} else if t.Job != nil {
			switch t.State {
			case "working":
				if t.Job.Phase != "" {
					t.LiveAction = fmt.Sprintf("%s 단계 실행 중 (시도 %d)", t.Job.Phase, max(1, t.Job.Attempts))
				} else {
					t.LiveAction = "서브워커 실행 중"
				}
			case "submitted":
				t.LiveAction = "실행 큐 대기 중"
			case "completed":
				t.LiveAction = "목표 달성 완료"
			case "failed":
				if t.Job.LastError != "" {
					t.LiveAction = firstLineSummary(t.Job.LastError, 110)
				} else {
					t.LiveAction = "실행 실패"
				}
			case "canceled":
				t.LiveAction = "작업 중단됨"
			}
		}
	}

	// 명시적 진행 상태가 없는 초기 pending 플랜이면 태스크 상태·sync 로그 기반으로 진행 반영
	hasExplicitProgress := false
	for _, s := range t.Plan {
		if s.Status != "" && s.Status != "pending" {
			hasExplicitProgress = true
			break
		}
	}

	n := len(t.Plan)
	if n == 0 {
		return t
	}

	switch t.State {
	case "completed":
		for i := range t.Plan {
			if t.Plan[i].Status != "skipped" {
				t.Plan[i].Status = "done"
			}
		}
	case "failed", "canceled":
		failDetail := ""
		if t.Job != nil {
			if t.Job.LastError != "" {
				failDetail = firstLineSummary(t.Job.LastError, 140)
			} else if t.Job.Verdict != "" {
				failDetail = firstLineSummary(t.Job.Verdict, 140)
			}
		}
		if failDetail == "" && t.State == "canceled" {
			failDetail = "작업 중단됨"
		}
		marked := false
		for i := range t.Plan {
			if t.Plan[i].Status == "failed" {
				marked = true
				break
			}
		}
		if !marked {
			// sync 메시지 수만큼 앞선 단계는 완료로 보고, 현재 단계를 failed 처리
			failIdx := min(len(syncMsgs), n-1)
			if !hasExplicitProgress {
				for i := 0; i < failIdx; i++ {
					t.Plan[i].Status = "done"
				}
				t.Plan[failIdx].Status = "failed"
				if failDetail != "" {
					t.Plan[failIdx].Detail = failDetail
				}
			} else {
				for i := range t.Plan {
					if t.Plan[i].Status == "in_progress" || t.Plan[i].Status == "pending" {
						t.Plan[i].Status = "failed"
						if failDetail != "" && t.Plan[i].Detail == "" {
							t.Plan[i].Detail = failDetail
						}
						break
					}
				}
			}
		}
	case "working":
		if !hasExplicitProgress {
			// sync 진행 메시지가 쌓일수록 단계 전진 (최대 마지막 단계까지 in_progress)
			doneCount := 0
			if len(syncMsgs) > 1 {
				doneCount = min(len(syncMsgs)-1, n-1)
			}
			for i := 0; i < doneCount; i++ {
				t.Plan[i].Status = "done"
				if i < len(syncMsgs) {
					t.Plan[i].Detail = firstLineSummary(syncMsgs[i].Content, 110)
				}
			}
			t.Plan[doneCount].Status = "in_progress"
			if len(syncMsgs) > 0 {
				t.Plan[doneCount].Detail = firstLineSummary(syncMsgs[len(syncMsgs)-1].Content, 110)
			}
		}
	}
	return t
}

// PlanProgress 는 플랜 전체 대비 완료된 단계 수를 반환한다.
func PlanProgress(t Task) (done int, total int) {
	view := EnsureTaskPlanView(t)
	total = len(view.Plan)
	for _, s := range view.Plan {
		if s.Status == "done" {
			done++
		}
	}
	return done, total
}

func firstLineSummary(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	if idx := strings.IndexByte(s, '\n'); idx >= 0 {
		s = strings.TrimSpace(s[:idx])
	}
	runes := []rune(s)
	if len(runes) > maxRunes {
		return string(runes[:maxRunes-1]) + "…"
	}
	return s
}

// UpdateTaskPlan 은 보드 잠금 안에서 태스크의 플랜(Todo)과 실시간 활동(LiveAction)을 갱신한다.
func (b *Board) UpdateTaskPlan(taskID string, steps []PlanStep, liveAction string) (Task, error) {
	var out Task
	err := b.withLock(func() error {
		st, err := b.load()
		if err != nil {
			return err
		}
		i := findTask(st.Tasks, taskID)
		if i < 0 {
			return fmt.Errorf("%s: 태스크를 찾을 수 없음", taskID)
		}
		now := nowSeconds()
		if len(steps) > 0 {
			norm := make([]PlanStep, 0, len(steps))
			for idx, s := range steps {
				title := strings.TrimSpace(s.Title)
				if title == "" {
					continue
				}
				id := strings.TrimSpace(s.ID)
				if id == "" {
					id = fmt.Sprintf("step-%d", idx+1)
				}
				status := strings.ToLower(strings.TrimSpace(s.Status))
				switch status {
				case "pending", "in_progress", "done", "failed", "skipped":
				default:
					status = "pending"
				}
				norm = append(norm, PlanStep{
					ID:        id,
					Title:     title,
					Status:    status,
					Detail:    strings.TrimSpace(s.Detail),
					UpdatedAt: now,
				})
			}
			if len(norm) > 0 {
				st.Tasks[i].Plan = norm
			}
		}
		if strings.TrimSpace(liveAction) != "" {
			st.Tasks[i].LiveAction = firstLineSummary(liveAction, 140)
		}
		st.Tasks[i].UpdatedAt = now
		out = attachMessages(st.Tasks[i], st.Messages)
		return b.save(st)
	})
	return out, err
}
