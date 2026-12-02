package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

// Run starts the interactive Bubble Tea ecosystem console with the given pluggable dependencies.
func Run(deps Dependencies, opts Options) error {
	return RunWithDeps(deps, opts)
}

// RunWithDeps starts the ecosystem TUI with caller-supplied pluggable dependencies
// (BoardSource, SessionRegistry, TTYAttachRegistry, InfraProbe, DiffProvider).
func RunWithDeps(deps Dependencies, opts Options) error {
	if os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb" {
		if runtime.GOOS != "windows" || os.Getenv("WT_SESSION") != "" || os.Getenv("COLORTERM") != "" {
			lipgloss.SetColorProfile(termenv.TrueColor)
		} else {
			lipgloss.SetColorProfile(termenv.EnvColorProfile())
		}
	}
	resolveConnDefaults(&opts)
	deps = fillDefaultDeps(deps, opts)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	model := NewModelWithDeps(ctx, deps, opts)
	prog := tea.NewProgram(
		model,
		tea.WithContext(ctx),
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
	)
	if _, err := prog.Run(); err != nil {
		return fmt.Errorf("TUI 실행 실패: %w", err)
	}
	return nil
}

func fillDefaultDeps(deps Dependencies, opts Options) Dependencies {
	if deps.Sessions == nil {
		deps.Sessions = DefaultSessionRegistry(opts)
	}
	if deps.TTYAttach == nil {
		deps.TTYAttach = DefaultTTYAttachRegistry()
	}
	if deps.Infra == nil {
		deps.Infra = NewDefaultInfraProbe(opts)
	}
	if deps.Diff == nil {
		deps.Diff = GitDiffProvider{}
	}
	return deps
}

// resolveConnDefaults fills optional observability settings from flags -> standard env vars.
// Nothing is hardcoded to a specific host, port, or personal directory.
func resolveConnDefaults(opts *Options) {
	if opts.PollInterval <= 0 {
		opts.PollInterval = 750 * time.Millisecond
	}

	if opts.EndpointURL == "" {
		opts.EndpointURL = firstNonEmpty(
			os.Getenv("DOK3_TUI_ENDPOINT"),
			os.Getenv("DOK3_TUI_GATEWAY"),
			trimV1Suffix(os.Getenv("OPENAI_BASE_URL")),
			os.Getenv("OLLAMA_HOST"),
			trimV1Suffix(discoverOptionalPiEndpoint()),
		)
	} else {
		opts.EndpointURL = trimV1Suffix(opts.EndpointURL)
	}

	if opts.UpstreamURL == "" {
		opts.UpstreamURL = firstNonEmpty(
			os.Getenv("DOK3_TUI_UPSTREAM"),
			os.Getenv("DOK3_TUI_LLAMA"),
			os.Getenv("LLAMA_SERVER_URL"),
		)
	} else {
		opts.UpstreamURL = trimV1Suffix(opts.UpstreamURL)
	}

	if opts.GatewayLogDir == "" {
		opts.GatewayLogDir = strings.TrimSpace(os.Getenv("DOK3_TUI_GATEWAY_LOG_DIR"))
	}
	if opts.GatewayLogFile == "" {
		opts.GatewayLogFile = strings.TrimSpace(os.Getenv("DOK3_TUI_GATEWAY_LOG_FILE"))
	}
	if opts.TTYLogDir == "" {
		opts.TTYLogDir = strings.TrimSpace(os.Getenv("DOK3_TUI_TTY_LOG_DIR"))
	}
}

// discoverOptionalPiEndpoint reads baseUrl from ~/.pi/agent/models.json ONLY if present.
// Returns empty string cleanly on machines without Pi configured.
func discoverOptionalPiEndpoint() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	var defProvider string
	if raw, err := os.ReadFile(filepath.Join(home, ".pi", "agent", "settings.json")); err == nil {
		var st struct {
			DefaultProvider string `json:"defaultProvider"`
		}
		if json.Unmarshal(raw, &st) == nil {
			defProvider = st.DefaultProvider
		}
	}
	raw, err := os.ReadFile(filepath.Join(home, ".pi", "agent", "models.json"))
	if err != nil {
		return ""
	}
	var cfg struct {
		Providers map[string]struct {
			BaseURL string `json:"baseUrl"`
		} `json:"providers"`
	}
	if json.Unmarshal(raw, &cfg) != nil || len(cfg.Providers) == 0 {
		return ""
	}
	if defProvider != "" {
		if prov, ok := cfg.Providers[defProvider]; ok {
			return prov.BaseURL
		}
	}
	for _, prov := range cfg.Providers {
		if prov.BaseURL != "" {
			return prov.BaseURL
		}
	}
	return ""
}

func trimV1Suffix(u string) string {
	u = strings.TrimSpace(strings.TrimRight(u, "/"))
	return strings.TrimSuffix(u, "/v1")
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
