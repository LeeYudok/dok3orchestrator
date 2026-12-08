package cli

import (
	"context"
	"flag"
	"fmt"
	"strings"
	"time"

	"github.com/LeeYudok/dok3orchestrator/internal/agents"
	"github.com/LeeYudok/dok3orchestrator/internal/board"
	"github.com/LeeYudok/dok3orchestrator/internal/dispatch"
	"github.com/LeeYudok/dok3orchestrator/internal/tui"
)

// dispatcherBoardSource adapts *dispatch.Dispatcher to tui.BoardSource so internal/tui
// remains 100% decoupled from internal/dispatch and compiles cleanly across all OS targets.
type dispatcherBoardSource struct {
	d *dispatch.Dispatcher
}

func (s dispatcherBoardSource) Snapshot(_ context.Context) (board.Snapshot, board.PoolStatus, error) {
	if s.d == nil || s.d.Board == nil {
		return board.Snapshot{}, board.PoolStatus{}, fmt.Errorf("보드가 초기화되지 않았습니다")
	}
	cards := agents.Cards()
	families := agents.Families(cards)
	return s.d.Board.SnapshotWithPool(families)
}

func (s dispatcherBoardSource) CancelTask(ctx context.Context, taskID, sessionRef string) error {
	if s.d == nil {
		return fmt.Errorf("디스패처가 초기화되지 않았습니다")
	}
	target := strings.TrimSpace(sessionRef)
	if target == "" {
		target = strings.TrimSpace(taskID)
	}
	_, err := s.d.CallTool(ctx, "acp_session_control", map[string]any{
		"action":  "cancel",
		"session": target,
	})
	return err
}

func runTUICmd(d *dispatch.Dispatcher, cwd string, rest []string) error {
	fs := flag.NewFlagSet("tui", flag.ContinueOnError)
	workspace := fs.String("workspace", cwd, "감시할 기본 워크스페이스 경로")
	endpoint := fs.String("endpoint", "", "상태 조회용 LLM API/프록시 URL (비우면 env 자동 감지)")
	gateway := fs.String("gateway", "", "--endpoint 별칭 (하위 호환)")
	upstream := fs.String("upstream", "", "업스트림 모델 서버 URL (비우면 DOK3_TUI_UPSTREAM / LLAMA_SERVER_URL 사용)")
	llama := fs.String("llama", "", "--upstream 별칭 (하위 호환)")
	logDir := fs.String("gateway-log-dir", "", "선택적 게이트웨이 JSONL 로그 디렉터리 (DOK3_TUI_GATEWAY_LOG_DIR)")
	logFile := fs.String("gateway-log-file", "", "선택적 게이트웨이 텍스트 로그 파일 (DOK3_TUI_GATEWAY_LOG_FILE)")
	ttyLogDir := fs.String("tty-log-dir", "", "선택적 실시간 TTY/stdout 로그 디렉터리 (DOK3_TUI_TTY_LOG_DIR)")
	dark := fs.Bool("dark", false, "다크 테마로 시작 (실행 중 t 키로 전환 가능)")
	interval := fs.Duration("interval", 750*time.Millisecond, "보드/라이브 세션 폴링 주기")
	if err := fs.Parse(rest); err != nil {
		return err
	}
	if *interval <= 0 {
		return fmt.Errorf("interval은 0보다 커야 합니다: %s", *interval)
	}
	epURL := *endpoint
	if epURL == "" {
		epURL = *gateway
	}
	upURL := *upstream
	if upURL == "" {
		upURL = *llama
	}
	return tui.Run(tui.Dependencies{
		Board: dispatcherBoardSource{d: d},
	}, tui.Options{
		Workspace:      *workspace,
		EndpointURL:    epURL,
		UpstreamURL:    upURL,
		GatewayLogDir:  *logDir,
		GatewayLogFile: *logFile,
		TTYLogDir:      *ttyLogDir,
		DarkTheme:      *dark,
		PollInterval:   *interval,
	})
}
