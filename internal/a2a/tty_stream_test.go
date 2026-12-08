package a2a

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LeeYudok/dok3orchestrator/internal/board"
	"github.com/LeeYudok/dok3orchestrator/internal/dispatch"
	"github.com/LeeYudok/dok3orchestrator/internal/identity"
)

func TestTTYStreamRawLogAndDone(t *testing.T) {
	dir := t.TempDir()
	b := board.New(filepath.Join(dir, "a2a_board.json"))
	task, err := b.UpsertTask("user", "pi", "tty test", "completed", "task-tty-1", "")
	if err != nil {
		t.Fatalf("UpsertTask: %v", err)
	}
	ttyDir := b.TTYLogDir()
	if err := os.MkdirAll(ttyDir, 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	logPath := filepath.Join(ttyDir, task.TaskID+".log")
	if err := os.WriteFile(logPath, []byte("\x1b[32mhello tty\x1b[0m\nsecond line\n"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	mux := NewMux(&dispatch.Dispatcher{Board: b})
	req := httptest.NewRequest(http.MethodGet, "/v4/tty/"+task.TaskID+"/stream", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
		t.Fatalf("Content-Type = %q, want text/event-stream", ct)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"event: meta",
		`"source":"tty-log"`,
		"event: line",
		"hello tty",
		"second line",
		"event: done",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("SSE body missing %q:\n%s", want, body)
		}
	}
}

func TestTTYStreamPiJSONLIncremental(t *testing.T) {
	dir := t.TempDir()
	piDir := filepath.Join(dir, "pi-sessions", "proj")
	if err := os.MkdirAll(piDir, 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	t.Setenv("DOK3_TUI_PI_SESSION_DIR", filepath.Join(dir, "pi-sessions"))
	t.Setenv("DOK3_TTY_LOG_DIR", filepath.Join(dir, "empty-tty"))

	b := board.New(filepath.Join(dir, "a2a_board.json"))
	task, err := b.UpsertTask("user", "pi", "pi live", "working", "task-pi-live-1", "sess-live-1")
	if err != nil {
		t.Fatalf("UpsertTask: %v", err)
	}
	jsonlPath := filepath.Join(piDir, "2026-12-08_sess-live-1.jsonl")
	line1 := `{"timestamp":"2026-12-08T09:30:01Z","message":{"role":"assistant","content":[{"type":"toolCall","name":"bash","arguments":{"command":"go test ./..."}}]}}` + "\n"
	if err := os.WriteFile(jsonlPath, []byte(line1), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	mux := NewMux(&dispatch.Dispatcher{Board: b})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req := httptest.NewRequest(http.MethodGet, "/v4/tty/"+task.TaskID+"/stream", nil).WithContext(ctx)
	rec := httptest.NewRecorder()

	done := make(chan struct{})
	go func() {
		defer close(done)
		mux.ServeHTTP(rec, req)
	}()

	time.Sleep(150 * time.Millisecond)
	line2 := `{"timestamp":"2026-12-08T09:30:02Z","message":{"role":"toolResult","content":[{"type":"text","text":"ok internal/a2a 0.42s"}]}}` + "\n"
	f, err := os.OpenFile(jsonlPath, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	_, _ = f.WriteString(line2)
	_ = f.Close()

	time.Sleep(400 * time.Millisecond)
	cancel()
	<-done

	body := rec.Body.String()
	for _, want := range []string{`"source":"pi-jsonl"`, "bash(go test ./...)", "ok internal/a2a 0.42s"} {
		if !strings.Contains(body, want) {
			t.Fatalf("incremental SSE missing %q:\n%s", want, body)
		}
	}
}

func TestTTYStreamAuthAndNotFound(t *testing.T) {
	b := board.New(filepath.Join(t.TempDir(), "a2a_board.json"))
	mux := NewMux(&dispatch.Dispatcher{Board: b})

	// 없는 태스크 → 404
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v4/tty/task-missing/stream", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing task status = %d, want 404", rec.Code)
	}

	// 일반 에이전트 → 403
	req := httptest.NewRequest(http.MethodGet, "/v4/tty/task-missing/stream", nil)
	req = req.WithContext(identity.WithPrincipal(req.Context(), identity.Principal{AgentID: "codex"}))
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("ordinary agent status = %d, want 403", rec.Code)
	}

	// POST /v4/tasks/{id}/retry 일반 에이전트 → 403
	rreq := httptest.NewRequest(http.MethodPost, "/v4/tasks/task-missing/retry", nil)
	rreq = rreq.WithContext(identity.WithPrincipal(rreq.Context(), identity.Principal{AgentID: "codex"}))
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, rreq)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("ordinary agent retry status = %d, want 403", rec.Code)
	}

	// POST /v4/tasks/{id}/retry 존재하지 않는 태스크 → 404
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v4/tasks/task-missing/retry", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing task retry status = %d, want 404 (body=%s)", rec.Code, rec.Body.String())
	}
}

func TestTTYStreamBoardFallbackAndCodexJSONL(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DOK3_TTY_LOG_DIR", filepath.Join(dir, "empty-tty"))
	t.Setenv("DOK3_TUI_PI_SESSION_DIR", filepath.Join(dir, "empty-pi"))
	codexDir := filepath.Join(dir, "codex", "2026", "12")
	if err := os.MkdirAll(codexDir, 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	t.Setenv("DOK3_TUI_CODEX_SESSION_DIR", filepath.Join(dir, "codex"))

	b := board.New(filepath.Join(dir, "a2a_board.json"))
	// 1. 세션 파일 없는 태스크 → board fallback 출력
	t1, _ := b.UpsertTask("user", "pi", "board fallback", "completed", "task-fb-1", "")
	_, _ = b.UpdateTaskJob(t1.TaskID, &board.TaskJob{Agent: "pi", Phase: board.JobRunning}, func(tk *board.Task) error {
		tk.LiveAction = "running check"
		return nil
	})
	_, _ = b.SendMessage("user", "pi", "check logs", "delegate", t1.TaskID)

	mux := NewMux(&dispatch.Dispatcher{Board: b})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v4/tty/"+t1.TaskID+"/stream", nil))
	body := rec.Body.String()
	for _, want := range []string{`"source":"board"`, "[phase] running", "[live] running check", "check logs"} {
		if !strings.Contains(body, want) {
			t.Fatalf("board fallback SSE missing %q:\n%s", want, body)
		}
	}

	// 2. codex JSONL 세션 탐색(findSessionJSONL) + 에러/thinking 포맷 검증
	codexFile := filepath.Join(codexDir, "rollout-codex-sess-9.jsonl")
	jsonl := `{"timestamp":"2026-12-08T10:00:01Z","message":{"role":"assistant","errorMessage":"rate limit","content":[{"type":"thinking","thinking":"analyzing"},{"type":"text","text":"done line"}]}}` + "\n"
	if err := os.WriteFile(codexFile, []byte(jsonl), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	t2, _ := b.UpsertTask("user", "codex", "codex live", "completed", "task-cx-1", "codex-sess-9")
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/v4/tty/"+t2.TaskID+"/stream", nil))
	body2 := rec2.Body.String()
	for _, want := range []string{`"source":"codex-jsonl"`, "rate limit", "analyzing", "done line"} {
		if !strings.Contains(body2, want) {
			t.Fatalf("codex JSONL SSE missing %q:\n%s", want, body2)
		}
	}
}

func TestHandleTaskRetrySuccess(t *testing.T) {
	dir := t.TempDir()
	agentsFile := filepath.Join(dir, "agents.json")
	agentsJSON := `[{"id":"echo-bot","name":"Echo","executor":{"type":"command","command":["/bin/echo","DOK3_DONE"]}}]`
	if err := os.WriteFile(agentsFile, []byte(agentsJSON), 0o600); err != nil {
		t.Fatalf("WriteFile agents.json: %v", err)
	}
	t.Setenv("A2A_AGENTS_FILE", agentsFile)

	b := board.New(filepath.Join(dir, "a2a_board.json"))
	d := &dispatch.Dispatcher{Board: b, DefaultCwd: dir}
	defer d.Close()

	_, err := b.UpsertTask("user", "echo-bot", "retry me", "failed", "task-http-retry-1", "")
	if err != nil {
		t.Fatalf("UpsertTask: %v", err)
	}
	_, err = b.UpdateTaskJob("task-http-retry-1", &board.TaskJob{
		Agent: "echo-bot", Prompt: "hello", Cwd: dir, Resume: board.ResumeSession,
		Phase: board.JobDone, Attempts: 1, MaxAttempts: 2, SkipEvidence: true,
	}, nil)
	if err != nil {
		t.Fatalf("UpdateTaskJob: %v", err)
	}

	mux := NewMux(d)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v4/tasks/task-http-retry-1/retry", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("POST retry status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"state":"working"`) {
		t.Fatalf("POST retry body = %s, want working", rec.Body.String())
	}
	d.Wait()
}

func TestOrchestratorStreamFeedAndAuth(t *testing.T) {
	dir := t.TempDir()
	b := board.New(filepath.Join(dir, "a2a_board.json"))
	_, _ = b.AssignCoordinator("user", "pi", "test orch", board.DefaultLeaseTTL, []string{"pi"})
	tk, _ := b.UpsertTask("user", "pi", "build parser", "completed", "task-orch-1", "")
	_, _ = b.UpdateTaskJob(tk.TaskID, &board.TaskJob{
		Agent: "pi", SessionName: "proj:w1", Verdict: "pi: DONE", VerdictEvidence: "go test ok",
	}, nil)
	_, _ = b.SendMessage("pi", "user", "EVIDENCE: go test passed", "reply", tk.TaskID)

	mux := NewMux(&dispatch.Dispatcher{Board: b})

	// 일반 에이전트 → 403
	req403 := httptest.NewRequest(http.MethodGet, "/v4/orchestrator/stream", nil)
	req403 = req403.WithContext(identity.WithPrincipal(req403.Context(), identity.Principal{AgentID: "codex"}))
	rec403 := httptest.NewRecorder()
	mux.ServeHTTP(rec403, req403)
	if rec403.Code != http.StatusForbidden {
		t.Fatalf("ordinary agent orch stream = %d, want 403", rec403.Code)
	}

	// 운영자 연결 → coord / delegate / report / verdict 이벤트 수신
	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodGet, "/v4/orchestrator/stream", nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		defer close(done)
		mux.ServeHTTP(rec, req)
	}()
	time.Sleep(150 * time.Millisecond)
	cancel()
	<-done

	body := rec.Body.String()
	for _, want := range []string{`"kind":"coord"`, `"kind":"delegate"`, `"kind":"report"`, `"kind":"verdict"`, "pi: DONE"} {
		if !strings.Contains(body, want) {
			t.Fatalf("orchestrator SSE missing %q:\n%s", want, body)
		}
	}
}
