package a2a

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/LeeYudok/dok3orchestrator/internal/datadir"
	"github.com/LeeYudok/dok3orchestrator/internal/dispatch"
	"github.com/LeeYudok/dok3orchestrator/internal/identity"
)

type modelCatalogConfig struct {
	Name      string `json:"name"`
	BaseURL   string `json:"base_url"`
	TokenFile string `json:"token_file"`
}

type catalogModel struct {
	ID   string `json:"id"`
	Kind string `json:"kind,omitempty"`
}

type modelCatalog struct {
	Object string         `json:"object"`
	Name   string         `json:"name"`
	Data   []catalogModel `json:"data"`
}

func serveMonitorModels(d *dispatch.Dispatcher, w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !catalogAccess(r) {
		auditMonitorAuthzDenied(d, r)
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "monitor authentication required"})
		return
	}
	path, err := datadir.File("monitor-models.json")
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "catalog configuration unavailable"})
		return
	}
	config, err := readCatalogConfig(path)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "catalog configuration unavailable"})
		return
	}
	catalog, err := fetchModelCatalog(r.Context(), config)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "model gateway unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, catalog)
}

func catalogAccess(r *http.Request) bool {
	if p, ok := identity.FromContext(r.Context()); ok {
		return p.Role == identity.RoleAdmin
	}
	server, err := ServerToken()
	bearer, ok := agentBearer(r.Header)
	return err == nil && server != "" && ok && acceptedToken(server, bearer)
}

func readCatalogConfig(path string) (modelCatalogConfig, error) {
	var config modelCatalogConfig
	raw, err := os.ReadFile(path)
	if err != nil {
		return config, fmt.Errorf("read catalog configuration: %w", err)
	}
	if err := json.Unmarshal(raw, &config); err != nil {
		return config, fmt.Errorf("decode catalog configuration: %w", err)
	}
	if config.Name == "" || !filepath.IsAbs(config.TokenFile) {
		return config, errors.New("catalog name and absolute credential path required")
	}
	return config, nil
}

func fetchModelCatalog(ctx context.Context, config modelCatalogConfig) (modelCatalog, error) {
	base, err := url.Parse(config.BaseURL)
	if err != nil || base.Scheme != "https" || base.Hostname() == "" ||
		base.User != nil || base.RawQuery != "" || base.ForceQuery || base.Fragment != "" {
		return modelCatalog{}, errors.New("catalog base URL must be HTTPS")
	}
	token, err := readCatalogToken(config.TokenFile)
	if err != nil {
		return modelCatalog{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base.JoinPath("models").String(), nil)
	if err != nil {
		return modelCatalog{}, fmt.Errorf("create model request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	client := http.Client{
		Timeout:       8 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return requestModelCatalog(&client, req, config.Name)
}

func readCatalogToken(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("open gateway credential: %w", err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", fmt.Errorf("stat gateway credential: %w", err)
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 || info.Size() > 4096 {
		return "", errors.New("gateway credential must be a private regular file")
	}
	raw, err := io.ReadAll(io.LimitReader(f, 4097))
	if err != nil {
		return "", fmt.Errorf("read gateway credential: %w", err)
	}
	token := strings.TrimSpace(string(raw))
	if token == "" || len(raw) > 4096 {
		return "", errors.New("invalid gateway credential")
	}
	return token, nil
}

func requestModelCatalog(client *http.Client, req *http.Request, name string) (modelCatalog, error) {
	res, err := client.Do(req)
	if err != nil {
		return modelCatalog{}, fmt.Errorf("request model catalog: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return modelCatalog{}, fmt.Errorf("model gateway returned HTTP %d", res.StatusCode)
	}
	var result struct {
		Data *[]catalogModel `json:"data"`
	}
	const limit = 2 << 20
	raw, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return modelCatalog{}, fmt.Errorf("read model catalog: %w", err)
	}
	if len(raw) > limit {
		return modelCatalog{}, errors.New("model catalog exceeds size limit")
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return modelCatalog{}, fmt.Errorf("decode model catalog: %w", err)
	}
	if result.Data == nil {
		return modelCatalog{}, errors.New("model catalog is missing data")
	}
	return modelCatalog{Object: "list", Name: name, Data: *result.Data}, nil
}
