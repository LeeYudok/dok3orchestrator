package tui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/LeeYudok/dok3orchestrator/internal/board"
)

const (
	tabLive  = 0
	tabDiff  = 1
	tabLLM   = 2
	tabMsg   = 3
	tabInfra = 4
)

var tabNames = []string{"1:Live", "2:Diff", "3:LLM", "4:Msg", "5:Infra"}

type tickMsg time.Time
type pollTickMsg time.Time
type boardPolledMsg BoardPollResult
type diffLoadedMsg DiffSnapshot
type cancelDoneMsg struct {
	TaskID string
	Err    error
}
type ttyAttachReadyMsg struct {
	Agent      string
	SessionRef string
	Cmd        *exec.Cmd
	Err        error
}
type ttyAttachDoneMsg struct {
	Agent      string
	SessionRef string
	Err        error
}

type Model struct {
	ctx  context.Context
	deps Dependencies
	opts Options
	pal  Palette

	width  int
	height int
	tick   int

	// Concurrency guards against stale out-of-order async replies & double TTY attach
	pollSeq      uint64
	lastPollSeq  uint64
	polling      bool
	attaching    bool
	diffSeq      uint64
	diffInFlight map[string]bool

	// Ecosystem data
	snap     board.Snapshot
	infra    InfraStatus
	sessions map[string]SessionActivity
	diffs    map[string]DiffSnapshot

	orchCards   []AgentCard
	workerCards []AgentCard
	auxCards    []AgentCard
	allCards    []AgentCard // flattened in visual order: orch -> workers -> aux

	// UI state
	selectedIdx       int
	selectedKey       string
	focusRight        bool
	activeTab         int
	rightScroll       int
	followLive        bool // auto-follow newest lines in the isolated Live Session box
	verboseSession    bool // toggle full thinking & tool output details in Live Session box
	zoomRight         bool
	showHelp          bool
	workerFilter      string // "ACTIVE", "WORKING", "FAILED", "ALL"
	onlyWorkspace     bool
	confirmCancelTask string
	confirmCancelRef  string
	statusToast       string
	statusToastAt     time.Time
	lastPollErr       string
}

// NewModel constructs a fully decoupled Model with pluggable dependencies.
func NewModel(ctx context.Context, deps Dependencies, opts Options) Model {
	return NewModelWithDeps(ctx, deps, opts)
}

// NewModelWithDeps constructs a fully decoupled Model with pluggable dependencies.
func NewModelWithDeps(ctx context.Context, deps Dependencies, opts Options) Model {
	if ctx == nil {
		ctx = context.Background()
	}
	if opts.PollInterval <= 0 {
		opts.PollInterval = 750 * time.Millisecond
	}
	deps = fillDefaultDeps(deps, opts)

	onlyWS := false
	if opts.Workspace != "" {
		if _, err := os.Stat(filepath.Join(opts.Workspace, ".git")); err == nil {
			onlyWS = true
		}
	}
	return Model{
		ctx:           ctx,
		deps:          deps,
		opts:          opts,
		pal:           NewPalette(opts.DarkTheme),
		width:         120,
		height:        36,
		diffInFlight:  make(map[string]bool),
		sessions:      make(map[string]SessionActivity),
		diffs:         make(map[string]DiffSnapshot),
		followLive:    true,
		workerFilter:  "ACTIVE",
		onlyWorkspace: onlyWS,
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(
		m.pollBoardCmd(1),
		spinnerTickCmd(),
		pollTimerCmd(m.opts.PollInterval),
	)
}

func spinnerTickCmd() tea.Cmd {
	return tea.Tick(120*time.Millisecond, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func pollTimerCmd(interval time.Duration) tea.Cmd {
	return tea.Tick(interval, func(t time.Time) tea.Msg { return pollTickMsg(t) })
}

func (m Model) pollBoardCmd(seq uint64) tea.Cmd {
	ctx := m.ctx
	deps := m.deps
	opts := m.opts
	return func() tea.Msg {
		pctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		return boardPolledMsg(collectBoardAndInfra(pctx, seq, deps, opts))
	}
}

func (m Model) fetchDiffCmd(seq uint64, cardKey, dir string) tea.Cmd {
	ctx := m.ctx
	diffProv := m.deps.Diff
	return func() tea.Msg {
		if diffProv == nil {
			return diffLoadedMsg(DiffSnapshot{Seq: seq, CardKey: cardKey, Dir: dir, Err: "DiffProvider 미설정", UpdatedAt: time.Now()})
		}
		return diffLoadedMsg(diffProv.Collect(ctx, seq, cardKey, dir))
	}
}

func (m Model) cancelTaskCmd(taskID, sessionRef string) tea.Cmd {
	ctx := m.ctx
	boardSrc := m.deps.Board
	return func() tea.Msg {
		if boardSrc == nil {
			return cancelDoneMsg{TaskID: taskID, Err: fmt.Errorf("BoardSource 미설정")}
		}
		cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		err := boardSrc.CancelTask(cctx, taskID, sessionRef)
		return cancelDoneMsg{TaskID: taskID, Err: err}
	}
}

func (m Model) prepareTTYAttachCmd(card AgentCard) tea.Cmd {
	reg := m.deps.TTYAttach
	return func() tea.Msg {
		if reg == nil {
			return ttyAttachReadyMsg{Agent: card.ID, SessionRef: card.SessionRef, Err: fmt.Errorf("TTYAttacher 미설정")}
		}
		cmd, err := reg.BuildCommand(card)
		return ttyAttachReadyMsg{
			Agent:      card.ID,
			SessionRef: card.SessionRef,
			Cmd:        cmd,
			Err:        err,
		}
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tickMsg:
		m.tick++
		return m, spinnerTickCmd()

	case pollTickMsg:
		if m.polling {
			return m, pollTimerCmd(m.opts.PollInterval)
		}
		m.polling = true
		m.pollSeq++
		return m, tea.Batch(m.pollBoardCmd(m.pollSeq), pollTimerCmd(m.opts.PollInterval))

	case boardPolledMsg:
		if msg.Seq >= m.pollSeq {
			m.polling = false
		}
		if msg.Seq < m.lastPollSeq {
			return m, nil // drop stale out-of-order snapshot
		}
		m.lastPollSeq = msg.Seq
		if msg.Err != nil {
			m.lastPollErr = msg.Err.Error()
			return m, nil
		}
		m.lastPollErr = ""
		m.snap = msg.Snapshot
		m.infra = msg.Infra
		if msg.Sessions != nil {
			m.sessions = msg.Sessions
		}
		m.rebuildCards()
		return m, m.maybeFetchSelectedDiff()

	case diffLoadedMsg:
		ds := DiffSnapshot(msg)
		delete(m.diffInFlight, ds.CardKey)
		if prev, ok := m.diffs[ds.CardKey]; ok && ds.Seq < prev.Seq {
			return m, nil // drop stale out-of-order diff
		}
		m.diffs[ds.CardKey] = ds
		return m, nil

	case cancelDoneMsg:
		if msg.Err != nil {
			m.setToast("취소 실패: " + FitPlain(msg.Err.Error(), 54))
		} else {
			m.setToast("태스크 취소 요청 완료: " + msg.TaskID)
		}
		m.polling = true
		m.pollSeq++
		return m, m.pollBoardCmd(m.pollSeq)

	case ttyAttachReadyMsg:
		if msg.Err != nil || msg.Cmd == nil {
			m.attaching = false
			errText := "명령 생성 실패"
			if msg.Err != nil {
				errText = msg.Err.Error()
			}
			m.setToast("TTY 연결 불가: " + FitPlain(errText, 54))
			return m, nil
		}
		agent, ref := msg.Agent, msg.SessionRef
		return m, tea.ExecProcess(msg.Cmd, func(execErr error) tea.Msg {
			return ttyAttachDoneMsg{Agent: agent, SessionRef: ref, Err: execErr}
		})

	case ttyAttachDoneMsg:
		m.attaching = false
		if msg.Err != nil {
			m.setToast("TTY 연결 종료/오류: " + FitPlain(msg.Err.Error(), 54))
		} else {
			m.setToast("TTY 세션에서 복귀 (" + msg.Agent + ")")
		}
		m.polling = true
		m.pollSeq++
		return m, m.pollBoardCmd(m.pollSeq)

	case tea.MouseMsg:
		if msg.Action == tea.MouseActionPress {
			switch msg.Button {
			case tea.MouseButtonWheelUp:
				if m.focusRight || m.zoomRight {
					m.scrollRight(-3)
				} else {
					return m, m.moveSelection(-1)
				}
			case tea.MouseButtonWheelDown:
				if m.focusRight || m.zoomRight {
					m.scrollRight(3)
				} else {
					return m, m.moveSelection(1)
				}
			}
		}
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()

	if m.confirmCancelTask != "" {
		switch strings.ToLower(k) {
		case "y":
			tid, ref := m.confirmCancelTask, m.confirmCancelRef
			m.confirmCancelTask = ""
			m.confirmCancelRef = ""
			m.setToast("취소 요청 중: " + tid)
			return m, m.cancelTaskCmd(tid, ref)
		case "n", "esc":
			m.confirmCancelTask = ""
			m.confirmCancelRef = ""
			m.setToast("취소 안 함")
			return m, nil
		}
		return m, nil
	}

	if m.showHelp {
		if k == "?" || k == "esc" || k == "q" || k == "enter" {
			m.showHelp = false
		}
		return m, nil
	}

	switch k {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "?":
		m.showHelp = true
		return m, nil
	case "t":
		m.pal = NewPalette(!m.pal.Dark)
		if m.pal.Dark {
			m.setToast("테마 전환: Dark")
		} else {
			m.setToast("테마 전환: Light")
		}
		return m, nil
	case "r":
		m.setToast("보드·세션 새로고침...")
		if c := m.selectedCard(); c != nil {
			delete(m.diffs, c.Key)
			delete(m.diffInFlight, c.Key)
		}
		m.polling = true
		m.pollSeq++
		return m, tea.Batch(m.pollBoardCmd(m.pollSeq), m.maybeFetchSelectedDiff())
	case "a":
		if m.attaching {
			return m, nil
		}
		c := m.selectedCard()
		if c == nil || c.Role != RoleWorker {
			m.setToast("워커 카드를 선택한 뒤 a 키로 실제 에이전트 TTY에 붙을 수 있습니다")
			return m, nil
		}
		if !c.CanAttach {
			m.setToast(fmt.Sprintf("%s TTY 어태치 미지원 (DOK3_TUI_ATTACH_CMD로 지정 가능)", c.ID))
			return m, nil
		}
		m.attaching = true
		return m, m.prepareTTYAttachCmd(*c)
	case "v":
		m.verboseSession = !m.verboseSession
		if m.verboseSession {
			m.setToast("세션 뷰: 상세 모드 (Thinking/툴 출력 전체 펼침)")
		} else {
			m.setToast("세션 뷰: 컴팩트 터미널 모드")
		}
		return m, nil
	case "F":
		m.followLive = !m.followLive
		if m.followLive {
			m.setToast("라이브 세션 자동 팔로우 ON")
		} else {
			m.setToast("라이브 세션 자동 팔로우 OFF")
		}
		return m, nil
	case "tab":
		m.activeTab = (m.activeTab + 1) % len(tabNames)
		m.rightScroll = 0
		return m, m.maybeFetchSelectedDiff()
	case "shift+tab":
		m.activeTab = (m.activeTab + len(tabNames) - 1) % len(tabNames)
		m.rightScroll = 0
		return m, m.maybeFetchSelectedDiff()
	case "1":
		m.activeTab = tabLive
		m.rightScroll = 0
		return m, nil
	case "2":
		m.activeTab = tabDiff
		m.rightScroll = 0
		return m, m.maybeFetchSelectedDiff()
	case "3":
		m.activeTab = tabLLM
		m.rightScroll = 0
		return m, nil
	case "4":
		m.activeTab = tabMsg
		m.rightScroll = 0
		return m, nil
	case "5":
		m.activeTab = tabInfra
		m.rightScroll = 0
		return m, nil
	case "left", "h":
		if m.zoomRight {
			m.activeTab = (m.activeTab + len(tabNames) - 1) % len(tabNames)
			m.rightScroll = 0
			return m, m.maybeFetchSelectedDiff()
		}
		m.focusRight = false
		return m, nil
	case "right", "l":
		if m.focusRight || m.zoomRight {
			m.activeTab = (m.activeTab + 1) % len(tabNames)
			m.rightScroll = 0
			return m, m.maybeFetchSelectedDiff()
		}
		m.focusRight = true
		return m, nil
	case "up", "k":
		if m.focusRight || m.zoomRight {
			m.scrollRight(-1)
			return m, nil
		}
		return m, m.moveSelection(-1)
	case "down", "j":
		if m.focusRight || m.zoomRight {
			m.scrollRight(1)
			return m, nil
		}
		return m, m.moveSelection(1)
	case "pgup", "u":
		m.scrollRight(-m.pageStep())
		return m, nil
	case "pgdown", "d":
		m.scrollRight(m.pageStep())
		return m, nil
	case "home", "g":
		if m.focusRight || m.zoomRight {
			m.followLive = false
			m.rightScroll = 0
		} else if len(m.allCards) > 0 {
			m.selectedIdx = 0
			m.selectedKey = m.allCards[0].Key
			m.rightScroll = 0
			m.followLive = true
			return m, m.maybeFetchSelectedDiff()
		}
		return m, nil
	case "end", "G":
		if m.focusRight || m.zoomRight {
			m.rightScroll = m.currentRightMaxScroll()
			if m.activeTab == tabLive {
				m.followLive = true
			}
		} else if len(m.allCards) > 0 {
			m.selectedIdx = len(m.allCards) - 1
			m.selectedKey = m.allCards[m.selectedIdx].Key
			m.rightScroll = 0
			m.followLive = true
			return m, m.maybeFetchSelectedDiff()
		}
		return m, nil
	case "z", "enter":
		m.zoomRight = !m.zoomRight
		return m, nil
	case "esc":
		if m.zoomRight {
			m.zoomRight = false
		} else if m.focusRight {
			m.focusRight = false
		}
		return m, nil
	case "f":
		switch m.workerFilter {
		case "ACTIVE":
			m.workerFilter = "WORKING"
		case "WORKING":
			m.workerFilter = "FAILED"
		case "FAILED":
			m.workerFilter = "ALL"
		default:
			m.workerFilter = "ACTIVE"
		}
		m.rebuildCards()
		m.setToast("워커 필터: " + m.workerFilter)
		return m, nil
	case "w":
		m.onlyWorkspace = !m.onlyWorkspace
		m.rebuildCards()
		if m.onlyWorkspace {
			m.setToast("범위: 현재 워크스페이스 (" + filepath.Base(m.opts.Workspace) + ")")
		} else {
			m.setToast("범위: 전체 워크스페이스 (ALL)")
		}
		return m, nil
	case "x":
		if c := m.selectedCard(); c != nil && c.CanCancel && c.TaskID != "" {
			m.confirmCancelTask = c.TaskID
			m.confirmCancelRef = c.SessionRef
		} else {
			m.setToast("현재 실행 중인 워커 태스크만 취소(x) 가능합니다")
		}
		return m, nil
	}
	return m, nil
}

func (m *Model) rebuildCards() {
	m.orchCards, m.workerCards, m.auxCards = buildEcosystemCards(
		m.snap, m.infra, m.sessions, m.deps.TTYAttach,
		m.opts.Workspace, m.onlyWorkspace, m.workerFilter,
	)
	m.allCards = make([]AgentCard, 0, len(m.orchCards)+len(m.workerCards)+len(m.auxCards))
	m.allCards = append(m.allCards, m.orchCards...)
	m.allCards = append(m.allCards, m.workerCards...)
	m.allCards = append(m.allCards, m.auxCards...)

	if len(m.allCards) == 0 {
		m.selectedIdx = 0
		m.selectedKey = ""
		return
	}
	if m.selectedKey != "" {
		for i, c := range m.allCards {
			if c.Key == m.selectedKey {
				m.selectedIdx = i
				return
			}
		}
	}
	if m.selectedIdx >= len(m.allCards) {
		m.selectedIdx = len(m.allCards) - 1
	}
	if m.selectedIdx < 0 {
		m.selectedIdx = 0
	}
	m.selectedKey = m.allCards[m.selectedIdx].Key
}

func (m *Model) moveSelection(delta int) tea.Cmd {
	if len(m.allCards) == 0 {
		return nil
	}
	m.selectedIdx += delta
	if m.selectedIdx < 0 {
		m.selectedIdx = 0
	}
	if m.selectedIdx >= len(m.allCards) {
		m.selectedIdx = len(m.allCards) - 1
	}
	m.selectedKey = m.allCards[m.selectedIdx].Key
	m.rightScroll = 0
	m.followLive = true
	return m.maybeFetchSelectedDiff()
}

func (m *Model) selectedCard() *AgentCard {
	if len(m.allCards) == 0 || m.selectedIdx < 0 || m.selectedIdx >= len(m.allCards) {
		return nil
	}
	return &m.allCards[m.selectedIdx]
}

func (m *Model) maybeFetchSelectedDiff() tea.Cmd {
	c := m.selectedCard()
	if c == nil || (c.Worktree == "" && c.CWD == "") {
		return nil
	}
	dir := nonEmpty(c.Worktree, c.CWD)
	if m.diffInFlight[c.Key] {
		return nil
	}
	if ds, ok := m.diffs[c.Key]; ok && ds.Dir == dir && time.Since(ds.UpdatedAt) < 5*time.Second {
		return nil
	}
	m.diffSeq++
	m.diffInFlight[c.Key] = true
	return m.fetchDiffCmd(m.diffSeq, c.Key, dir)
}

func (m *Model) scrollRight(delta int) {
	maxS := m.currentRightMaxScroll()
	if m.activeTab == tabLive && m.followLive {
		m.rightScroll = maxS
	}
	m.rightScroll += delta
	if m.rightScroll < 0 {
		m.rightScroll = 0
	}
	if m.rightScroll > maxS {
		m.rightScroll = maxS
	}
	if m.activeTab == tabLive {
		m.followLive = m.rightScroll >= maxS
	}
}

func (m Model) pageStep() int {
	step := m.height - 12
	if step < 5 {
		step = 5
	}
	return step
}

func (m *Model) setToast(msg string) {
	m.statusToast = msg
	m.statusToastAt = time.Now()
}
