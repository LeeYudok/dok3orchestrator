package tui

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/LeeYudok/dok3orchestrator/internal/board"
)

type stubBoardSource struct {
	snap       board.Snapshot
	pool       board.PoolStatus
	canceledID string
	canceledRf string
}

func (s *stubBoardSource) Snapshot(context.Context) (board.Snapshot, board.PoolStatus, error) {
	return s.snap, s.pool, nil
}

func (s *stubBoardSource) CancelTask(_ context.Context, taskID, sessionRef string) error {
	s.canceledID = taskID
	s.canceledRf = sessionRef
	return nil
}

type stubInfraProbe struct {
	status InfraStatus
}

func (s stubInfraProbe) Probe(context.Context, Options, board.PoolStatus, *board.CoordinatorLease) InfraStatus {
	return s.status
}

type stubDiffProvider struct {
	snap DiffSnapshot
}

func (s stubDiffProvider) Collect(_ context.Context, seq uint64, cardKey, dir string) DiffSnapshot {
	out := s.snap
	out.Seq = seq
	out.CardKey = cardKey
	out.Dir = dir
	return out
}

func sampleTestSnapshot() board.Snapshot {
	now := float64(time.Now().Unix())
	return board.Snapshot{
		Coordinator: &board.CoordinatorLease{
			Leader:     "coordinator-a",
			Term:       2,
			LeaseUntil: now + 3600,
		},
		Tasks: []board.Task{
			{
				TaskID:     "task-korean-1",
				Creator:    "coordinator-a",
				Assignee:   "pi",
				Title:      "다중 저장소 동기화 및 한글 규격 깨짐 방지 테스트",
				State:      "working",
				SessionRef: "sess-alpha-1",
				CreatedAt:  now - 45,
				UpdatedAt:  now - 2,
				Job: &board.TaskJob{
					Agent:       "pi",
					Prompt:      "한글과 English와 특수문자(●◎◉)가 섞여도 격리 세션 박스 경계가 깨지지 않아야 합니다.",
					Cwd:         "/tmp/example-workspace/project-a",
					Sandbox:     "workspace-write",
					SessionName: "sync-task",
					Model:       "model-a",
					Phase:       "running",
					Attempts:    1,
					MaxAttempts: 3,
				},
				Messages: []board.Message{
					{
						MessageID: "msg-1",
						TaskID:    "task-korean-1",
						FromAgent: "coordinator-a",
						ToAgent:   "pi",
						Intent:    "delegate",
						Content:   "긴 한글 메시지 테스트입니다. 여러 줄로 래핑될 때도 오른쪽 박스 선이 1칸도 밀리지 않아야 합니다.",
						CreatedAt: now - 40,
					},
				},
			},
			{
				TaskID:     "task-korean-2",
				Creator:    "coordinator-a",
				Assignee:   "codex",
				Title:      "코드 리뷰 완료",
				State:      "completed",
				SessionRef: "sess-beta-2",
				CreatedAt:  now - 120,
				UpdatedAt:  now - 10,
				Job: &board.TaskJob{
					Agent:       "codex",
					SessionName: "review-auth",
					Model:       "model-b",
				},
			},
		},
	}
}

func TestFullViewGeometryAcrossSizesTabsAndModes(t *testing.T) {
	wsDir := t.TempDir()
	snap := sampleTestSnapshot()
	deps := Dependencies{
		Board: &stubBoardSource{snap: snap},
		Infra: stubInfraProbe{status: InfraStatus{
			EndpointURL:    "http://127.0.0.1:4000",
			EndpointOK:     true,
			EndpointModels: []string{"model-a", "model-b"},
			CheckedAt:      time.Now(),
		}},
		Diff: stubDiffProvider{snap: DiffSnapshot{Branch: "main", StatusOut: " M main.go"}},
	}
	m := NewModelWithDeps(context.Background(), deps, Options{Workspace: wsDir})
	m.snap = snap
	m.infra = deps.Infra.Probe(context.Background(), Options{}, board.PoolStatus{}, snap.Coordinator)
	m.sessions = map[string]SessionActivity{
		"task-korean-1": {
			SourceName: "pi-jsonl",
			Model:      "model-a",
			Latest:     "⚙ read internal/tui/view.go",
			TokensIn:   1240,
			TokensOut:  310,
			Entries: []SessionEntry{
				{Timestamp: "21:50:01", Kind: EntryUser, Title: "USER", Body: "한글 프롬프트 및 ASCII mixed session test"},
				{Timestamp: "21:50:03", Kind: EntryThinking, Title: "THINKING", Body: "격리 박스 내부에서 사고 과정이 그대로 보여야 합니다.\n줄바꿈도 안전하게 처리됩니다."},
				{Timestamp: "21:50:05", Kind: EntryToolCall, Title: "read", Body: "internal/tui/view.go"},
				{Timestamp: "21:50:05", Kind: EntryToolOut, Title: "read(view.go)", Body: "package tui\n// line 2\n// line 3"},
				{Timestamp: "21:50:09", Kind: EntryAssistant, Title: "ASSISTANT", Body: "실제 에이전트 세션과 동일한 형태로 출력됩니다."},
			},
		},
	}
	m.rebuildCards()

	sizes := [][2]int{{40, 12}, {60, 16}, {80, 24}, {120, 36}, {160, 45}}
	for _, sz := range sizes {
		m.width, m.height = sz[0], sz[1]
		for _, dark := range []bool{false, true} {
			m.pal = NewPalette(dark)
			for _, zoom := range []bool{false, true} {
				m.zoomRight = zoom
				for tab := 0; tab < len(tabNames); tab++ {
					m.activeTab = tab
					out := m.View()
					rows := strings.Split(out, "\n")
					if len(rows) != sz[1] {
						t.Fatalf("size=%dx%d dark=%v zoom=%v tab=%d: rows=%d, want %d", sz[0], sz[1], dark, zoom, tab, len(rows), sz[1])
					}
					for i, row := range rows {
						if gotW := DisplayWidth(row); gotW != sz[0] {
							t.Errorf("size=%dx%d dark=%v zoom=%v tab=%d row=%d: DisplayWidth=%d, want %d", sz[0], sz[1], dark, zoom, tab, i, gotW, sz[0])
						}
					}
				}
			}
		}
	}
}

func TestStalePollAndDiffAreIgnored(t *testing.T) {
	deps := Dependencies{Board: &stubBoardSource{}}
	m := NewModelWithDeps(context.Background(), deps, Options{Workspace: t.TempDir()})
	m.pollSeq = 5
	m.polling = true

	// Newer poll arrives first (Seq=5)
	next, _ := m.Update(boardPolledMsg{Seq: 5, Snapshot: board.Snapshot{Tasks: []board.Task{{TaskID: "new-task", State: "working"}}}})
	m = next.(Model)
	if len(m.snap.Tasks) != 1 || m.snap.Tasks[0].TaskID != "new-task" {
		t.Fatalf("expected new-task, got %+v", m.snap.Tasks)
	}
	// Stale poll arrives late (Seq=3) — must be ignored!
	next, _ = m.Update(boardPolledMsg{Seq: 3, Snapshot: board.Snapshot{Tasks: []board.Task{{TaskID: "old-task", State: "working"}}}})
	m = next.(Model)
	if len(m.snap.Tasks) != 1 || m.snap.Tasks[0].TaskID != "new-task" {
		t.Fatalf("stale poll overwrote newer snapshot: %+v", m.snap.Tasks)
	}

	// Diff sequence guard
	next, _ = m.Update(diffLoadedMsg{Seq: 4, CardKey: "worker:1", Branch: "feat/new"})
	m = next.(Model)
	next, _ = m.Update(diffLoadedMsg{Seq: 2, CardKey: "worker:1", Branch: "feat/stale"})
	m = next.(Model)
	if got := m.diffs["worker:1"].Branch; got != "feat/new" {
		t.Fatalf("stale diff overwrote newer diff: got %q", got)
	}
}

func TestCancelPassesSessionRefToBoardSource(t *testing.T) {
	src := &stubBoardSource{snap: sampleTestSnapshot()}
	m := NewModelWithDeps(context.Background(), Dependencies{Board: src}, Options{Workspace: t.TempDir()})
	m.snap = src.snap
	m.rebuildCards()

	// Select worker card (index 1, after orchestrator)
	m.selectedIdx = 1
	m.selectedKey = m.allCards[1].Key
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	m = next.(Model)
	if m.confirmCancelTask != "task-korean-1" || m.confirmCancelRef != "sess-alpha-1" {
		t.Fatalf("confirm cancel state = (%q, %q)", m.confirmCancelTask, m.confirmCancelRef)
	}
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	m = next.(Model)
	if cmd == nil {
		t.Fatal("expected cancel cmd")
	}
	_ = cmd()
	if src.canceledID != "task-korean-1" || src.canceledRf != "sess-alpha-1" {
		t.Fatalf("CancelTask called with (%q, %q), want (task-korean-1, sess-alpha-1)", src.canceledID, src.canceledRf)
	}
}
