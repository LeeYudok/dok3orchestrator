package a2a

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LeeYudok/dok3orchestrator/internal/board"
	"github.com/LeeYudok/dok3orchestrator/internal/dispatch"
	"github.com/LeeYudok/dok3orchestrator/internal/identity"
)

func TestMonitorModelCatalogRequiresAuthentication(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("A2A_SERVER_TOKEN", "")
	t.Setenv("A2A_SERVER_TOKEN_FILE", "")
	handler := NewMux(nil)
	req := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusForbidden {
		t.Fatalf("unprotected request status = %d", res.Code)
	}

	req.Header.Set("Authorization", "Bearer monitor-test")
	t.Setenv("A2A_SERVER_TOKEN", "monitor-test")
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusServiceUnavailable {
		t.Fatalf("authenticated unconfigured request status = %d", res.Code)
	}

}

func TestMonitorModelCatalogAuditsOrdinaryAgentDenials(t *testing.T) {
	b := board.New(filepath.Join(privateTempDir(t), "board.json"))
	handler := NewMux(&dispatch.Dispatcher{Board: b})
	for _, path := range []string{"/v1/models", "/monitor/models"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		p := identity.Principal{AgentID: "codex", SessionID: "one", Role: identity.RoleAgent}
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req.WithContext(identity.WithPrincipal(req.Context(), p)))
		if res.Code != http.StatusForbidden {
			t.Fatalf("%s: ordinary agent request status = %d", path, res.Code)
		}
	}
	entries, err := b.ReadAudit(10)
	if err != nil || len(entries) != 2 {
		t.Fatalf("expected two audit entries, got %+v, %v", entries, err)
	}
	targets := map[string]bool{"GET /v1/models": true, "GET /monitor/models": true}
	for _, entry := range entries {
		if !targets[entry.Target] || entry.Event != "authz.denied" || entry.Actor != "codex" ||
			entry.SessionID != "one" || entry.Outcome != "denied" {
			t.Fatalf("unexpected audit entry: %+v", entry)
		}
		delete(targets, entry.Target)
	}
}

func TestRequestModelCatalogReturnsOnlyModelFields(t *testing.T) {
	const credential = "gateway-test"
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer "+credential {
			t.Error("upstream request lacks the expected path or credential")
		}
		fmt.Fprint(w, `{"data":[{"id":"mini","kind":"chat","metadata":"gateway-test"}]}`)
	}))
	defer upstream.Close()
	req, err := http.NewRequest(http.MethodGet, upstream.URL+"/v1/models", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+credential)
	out, err := requestModelCatalog(upstream.Client(), req, "Gateway")
	if err != nil || out.Object != "list" || out.Name != "Gateway" || len(out.Data) != 1 || out.Data[0] != (catalogModel{ID: "mini", Kind: "chat"}) {
		t.Fatalf("catalog = %+v, %v", out, err)
	}
	if strings.Contains(fmt.Sprint(out), credential) {
		t.Fatal("catalog exposed the gateway credential")
	}
}

func TestReadCatalogConfigRejectsRelativeTokenFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "monitor-models.json")
	if err := os.WriteFile(path, []byte(`{"name":"Gateway","base_url":"https://example.com/v1","token_file":"relative.key"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readCatalogConfig(path); err == nil {
		t.Fatal("relative credential path accepted")
	}
}
