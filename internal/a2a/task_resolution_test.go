package a2a

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LeeYudok/dok3orchestrator/internal/board"
	"github.com/LeeYudok/dok3orchestrator/internal/dispatch"
)

func TestLegacyHTTPResolutionRequiresPrivilegedBearer(t *testing.T) {
	t.Setenv("A2A_PRIVILEGED_WRITE_TOKEN", "operator-fixture")
	store := board.New(filepath.Join(t.TempDir(), "board.json"))
	task, err := store.UpsertTask("user", "codex", "test", "input-required", "", "")
	if err != nil {
		t.Fatal(err)
	}
	d := &dispatch.Dispatcher{Board: store, Caller: "user", PoolActor: "user"}
	handler := RequireToken("shared-fixture", NewMux(d))
	body := `{"id":1,"method":"a2a_task_status","params":{"task_id":"` + task.TaskID + `","from_agent":"user","resolution":{"outcome":"completed","reason":"Implemented","evidence":"Merged change"}}}`
	for _, tc := range []struct {
		token string
		want  int
	}{
		{"", http.StatusUnauthorized},
		{"shared-fixture", http.StatusForbidden},
		{"operator-fixture", http.StatusOK},
	} {
		req := httptest.NewRequest(http.MethodPost, "/a2a", strings.NewReader(body))
		if tc.token != "" {
			req.Header.Set("Authorization", "Bearer "+tc.token)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Fatalf("status = %d, want %d: %s", rec.Code, tc.want, rec.Body)
		}
	}
	got, err := store.GetTask(task.TaskID)
	if err != nil || got.Resolution == nil || got.Resolution.ResolvedBy != "user" {
		t.Fatalf("unexpected resolution: %+v, %v", got, err)
	}
}
