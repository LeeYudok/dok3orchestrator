package tui

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/LeeYudok/dok3orchestrator/internal/agents"
	"github.com/LeeYudok/dok3orchestrator/internal/board"
)

// DefaultInfraProbe inspects optional configured endpoints, gateway logs, and local processes.
type DefaultInfraProbe struct {
	HTTPClient *http.Client
	LogSource  GatewayLogSource
	ProcProbe  ProcessProbe
}

func NewDefaultInfraProbe(opts Options) *DefaultInfraProbe {
	var logSrc GatewayLogSource
	if opts.GatewayLogDir != "" || opts.GatewayLogFile != "" {
		logSrc = &FileGatewayLogSource{
			LogDir:  opts.GatewayLogDir,
			LogFile: opts.GatewayLogFile,
		}
	}
	return &DefaultInfraProbe{
		HTTPClient: &http.Client{Timeout: 2 * time.Second},
		LogSource:  logSrc,
		ProcProbe:  NewOSProcessProbe(),
	}
}

func (p *DefaultInfraProbe) Probe(ctx context.Context, opts Options, pool board.PoolStatus, coord *board.CoordinatorLease) InfraStatus {
	client := p.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 2 * time.Second}
	}
	infra := InfraStatus{
		EndpointURL: opts.EndpointURL,
		UpstreamURL: opts.UpstreamURL,
		Pool:        pool,
		Coord:       coord,
		CheckedAt:   time.Now(),
	}

	probeEndpoint(ctx, client, &infra)
	probeUpstream(ctx, client, &infra)

	if p.LogSource != nil {
		if calls, err := p.LogSource.ReadRecent(ctx, 30); err == nil {
			infra.RecentCalls = calls
			infra.RecentTokPerSec, infra.TotalRecentReq, infra.RecentErrCount = summarizeGatewayCalls(calls)
		}
	}
	if p.ProcProbe != nil {
		if procs, err := p.ProcProbe.List(ctx); err == nil {
			infra.Processes = procs
		}
	}
	return infra
}

func probeEndpoint(ctx context.Context, client *http.Client, infra *InfraStatus) {
	if infra.EndpointURL == "" {
		return
	}
	base := strings.TrimRight(infra.EndpointURL, "/")
	if ok, errMsg := httpHealthGet(ctx, client, base+"/healthz"); ok {
		infra.EndpointOK = true
		if models, _ := fetchModelIDs(ctx, client, base+"/v1/models"); len(models) > 0 {
			infra.EndpointModels = models
		}
		return
	} else if models, err := fetchModelIDs(ctx, client, base+"/v1/models"); err == nil {
		infra.EndpointOK = true
		infra.EndpointModels = models
		return
	} else {
		infra.EndpointOK = false
		infra.EndpointErr = nonEmpty(errMsg, err.Error())
	}
}

func probeUpstream(ctx context.Context, client *http.Client, infra *InfraStatus) {
	if infra.UpstreamURL == "" {
		return
	}
	base := strings.TrimRight(infra.UpstreamURL, "/")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/models", nil)
	if err != nil {
		infra.UpstreamErr = err.Error()
		return
	}
	resp, err := client.Do(req)
	if err != nil {
		// Fallback to /v1/models for OpenAI-compatible upstream servers
		if models, err2 := fetchModelIDs(ctx, client, base+"/v1/models"); err2 == nil {
			infra.UpstreamOK = true
			infra.UpstreamModels = models
			return
		}
		infra.UpstreamOK = false
		infra.UpstreamErr = err.Error()
		return
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
	if err != nil {
		infra.UpstreamOK = false
		infra.UpstreamErr = err.Error()
		return
	}
	if resp.StatusCode >= 400 {
		infra.UpstreamOK = false
		infra.UpstreamErr = fmt.Sprintf("HTTP %d", resp.StatusCode)
		return
	}
	infra.UpstreamOK = true

	var payload struct {
		Data []struct {
			ID     string `json:"id"`
			Status struct {
				Value string `json:"value"`
			} `json:"status"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &payload) == nil {
		for _, m := range payload.Data {
			if m.ID == "" {
				continue
			}
			infra.UpstreamModels = append(infra.UpstreamModels, m.ID)
			if strings.EqualFold(m.Status.Value, "loaded") {
				infra.LoadedModels = append(infra.LoadedModels, m.ID)
			}
		}
	}
}

func httpHealthGet(ctx context.Context, client *http.Client, targetURL string) (bool, string) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return false, err.Error()
	}
	resp, err := client.Do(req)
	if err != nil {
		return false, err.Error()
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 500 {
		return true, ""
	}
	return false, fmt.Sprintf("HTTP %d", resp.StatusCode)
}

func fetchModelIDs(ctx context.Context, client *http.Client, targetURL string) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 500 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var payload struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &payload) != nil {
		return nil, nil
	}
	ids := make([]string, 0, len(payload.Data))
	for _, m := range payload.Data {
		if m.ID != "" {
			ids = append(ids, m.ID)
		}
	}
	return ids, nil
}

// FileGatewayLogSource reads explicitly configured JSONL or plain-text gateway logs.
// It NEVER guesses hardcoded machine paths when unconfigured.
type FileGatewayLogSource struct {
	LogDir  string
	LogFile string
}

var gwTextLogRe = regexp.MustCompile(`^(\d{2}:\d{2}:\d{2})\s+\[(\d{3})\]\s+(\S+)\s+(\S+)\s+(\S+)\s+model=(\S+)\s+ttft=(\d+)ms\s+dur=(\d+)ms\s+tok=(\d+)/(\d+)`)

func (s *FileGatewayLogSource) ReadRecent(ctx context.Context, maxEntries int) ([]GatewayCall, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if s.LogDir != "" {
		todayFile := filepath.Join(s.LogDir, time.Now().Format("2006-01-02")+".jsonl")
		if entries := readGatewayJSONL(todayFile, maxEntries); len(entries) > 0 {
			return entries, nil
		}
	}
	if s.LogFile != "" {
		if entries := readGatewayPlainLog(s.LogFile, maxEntries); len(entries) > 0 {
			return entries, nil
		}
	}
	return nil, nil
}

func summarizeGatewayCalls(calls []GatewayCall) (tokPerSec float64, total int, errCount int) {
	var totalOut, totalDurMs int64
	for _, c := range calls {
		if c.Status >= 400 || c.Error != "" {
			errCount++
		}
		if c.OutTok > 0 && c.DurMs > 0 {
			totalOut += c.OutTok
			totalDurMs += c.DurMs
		}
	}
	if totalDurMs > 0 {
		tokPerSec = float64(totalOut) / (float64(totalDurMs) / 1000.0)
	}
	return tokPerSec, len(calls), errCount
}

func readGatewayJSONL(path string, maxEntries int) []GatewayCall {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	if st, err := f.Stat(); err == nil && st.Size() > 256*1024 {
		_, _ = f.Seek(st.Size()-256*1024, io.SeekStart)
	}
	var raw []GatewayCall
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "{") {
			continue
		}
		var rec struct {
			Timestamp      string `json:"timestamp"`
			Caller         string `json:"caller"`
			Method         string `json:"method"`
			Path           string `json:"path"`
			RequestedModel string `json:"requested_model"`
			TargetModel    string `json:"target_model"`
			StatusCode     int    `json:"status_code"`
			TTFTMs         int64  `json:"ttft_ms"`
			DurationMs     int64  `json:"duration_ms"`
			Error          string `json:"error"`
			Usage          struct {
				InputTokens  int64 `json:"input_tokens"`
				OutputTokens int64 `json:"output_tokens"`
			} `json:"usage"`
		}
		if json.Unmarshal([]byte(line), &rec) != nil {
			continue
		}
		model := nonEmpty(rec.TargetModel, rec.RequestedModel)
		raw = append(raw, GatewayCall{
			Timestamp: shortISOClock(rec.Timestamp),
			Status:    rec.StatusCode,
			Caller:    rec.Caller,
			Method:    rec.Method,
			Path:      rec.Path,
			Model:     model,
			TTFTMs:    rec.TTFTMs,
			DurMs:     rec.DurationMs,
			PromptTok: rec.Usage.InputTokens,
			OutTok:    rec.Usage.OutputTokens,
			Error:     rec.Error,
		})
	}
	if len(raw) > maxEntries {
		raw = raw[len(raw)-maxEntries:]
	}
	for i, j := 0, len(raw)-1; i < j; i, j = i+1, j-1 {
		raw[i], raw[j] = raw[j], raw[i]
	}
	return raw
}

func readGatewayPlainLog(path string, maxEntries int) []GatewayCall {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	if st, err := f.Stat(); err == nil && st.Size() > 128*1024 {
		_, _ = f.Seek(st.Size()-128*1024, io.SeekStart)
	}
	var raw []GatewayCall
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		m := gwTextLogRe.FindStringSubmatch(line)
		if len(m) != 11 {
			continue
		}
		status, _ := strconv.Atoi(m[2])
		ttft, _ := strconv.ParseInt(m[7], 10, 64)
		dur, _ := strconv.ParseInt(m[8], 10, 64)
		pTok, _ := strconv.ParseInt(m[9], 10, 64)
		oTok, _ := strconv.ParseInt(m[10], 10, 64)
		model := m[6]
		if idx := strings.Index(model, "->"); idx >= 0 {
			model = model[idx+2:]
		}
		raw = append(raw, GatewayCall{
			Timestamp: m[1],
			Status:    status,
			Caller:    m[3],
			Method:    m[4],
			Path:      m[5],
			Model:     model,
			TTFTMs:    ttft,
			DurMs:     dur,
			PromptTok: pTok,
			OutTok:    oTok,
		})
	}
	if len(raw) > maxEntries {
		raw = raw[len(raw)-maxEntries:]
	}
	for i, j := 0, len(raw)-1; i < j; i, j = i+1, j-1 {
		raw[i], raw[j] = raw[j], raw[i]
	}
	return raw
}

// OSProcessProbe discovers running orchestrator & registered agent processes safely
// across Linux, macOS, Windows, and minimal containers lacking `ps`.
type OSProcessProbe struct {
	ExtraPatterns []string
}

func NewOSProcessProbe() *OSProcessProbe {
	var extra []string
	for _, tok := range strings.Split(os.Getenv("DOK3_TUI_WATCH_PROCS"), ",") {
		if tok = strings.TrimSpace(tok); tok != "" {
			extra = append(extra, tok)
		}
	}
	return &OSProcessProbe{ExtraPatterns: extra}
}

func (p *OSProcessProbe) List(ctx context.Context) ([]LiveProcess, error) {
	if runtime.GOOS == "windows" {
		return nil, nil
	}
	psBin, err := exec.LookPath("ps")
	if err != nil {
		return nil, nil // graceful degradation in minimal containers without ps
	}
	pctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(pctx, psBin, "-eo", "pid,rss,etime,args").Output()
	if err != nil {
		return nil, nil
	}
	agentBins := discoverAgentBinaries()
	var list []LiveProcess
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	first := true
	for sc.Scan() {
		if first {
			first = false
			continue
		}
		fields := strings.Fields(sc.Text())
		if len(fields) < 4 {
			continue
		}
		cmd := strings.Join(fields[3:], " ")
		kind := classifyProcessDynamic(cmd, agentBins, p.ExtraPatterns)
		if kind == "" {
			continue
		}
		pid, _ := strconv.Atoi(fields[0])
		rss, _ := strconv.ParseInt(fields[1], 10, 64)
		list = append(list, LiveProcess{
			PID:     pid,
			RSSKB:   rss,
			Elapsed: fields[2],
			Kind:    kind,
			Command: cmd,
		})
	}
	return list, nil
}

func discoverAgentBinaries() map[string]string {
	bins := map[string]string{}
	for _, c := range agents.Cards() {
		if c.ID != "" {
			bins[strings.ToLower(c.ID)] = c.ID
		}
		if c.Executor != nil && len(c.Executor.Command) > 0 {
			b := strings.ToLower(filepath.Base(c.Executor.Command[0]))
			if b != "" {
				bins[b] = c.ID
			}
		}
	}
	return bins
}

func classifyProcessDynamic(cmd string, agentBins map[string]string, extraPatterns []string) string {
	low := strings.ToLower(strings.TrimSpace(cmd))
	if strings.Contains(low, "dok3orchestrator tui") || strings.Contains(low, "dok3orchestrator console") || strings.Contains(low, "ps -eo") {
		return ""
	}
	if strings.Contains(low, "dok3orchestrator mcp") || strings.Contains(low, "dok3orchestrator serve-a2a") {
		return "dok3-mcp"
	}
	for _, pat := range extraPatterns {
		if strings.Contains(low, strings.ToLower(pat)) {
			return pat
		}
	}
	fields := strings.Fields(cmd)
	if len(fields) > 0 {
		base := strings.ToLower(filepath.Base(fields[0]))
		if id, ok := agentBins[base]; ok {
			return id
		}
	}
	return ""
}

// GitDiffProvider collects git status & diff safely, degrading cleanly when git is absent or dir is not a repo.
type GitDiffProvider struct{}

func (GitDiffProvider) Collect(ctx context.Context, seq uint64, cardKey, dir string) DiffSnapshot {
	snap := DiffSnapshot{
		Seq:       seq,
		CardKey:   cardKey,
		Dir:       dir,
		UpdatedAt: time.Now(),
	}
	if dir == "" {
		snap.Err = "워크트리/작업 경로 없음"
		return snap
	}
	gitBin, err := exec.LookPath("git")
	if err != nil {
		snap.Err = "git CLI를 찾을 수 없습니다"
		return snap
	}
	gctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	br, err := exec.CommandContext(gctx, gitBin, "-C", dir, "branch", "--show-current").Output()
	if err != nil {
		snap.Err = "Git 저장소가 아니거나 접근 불가: " + dir
		return snap
	}
	snap.Branch = strings.TrimSpace(string(br))
	if snap.Branch == "" {
		if rev, err := exec.CommandContext(gctx, gitBin, "-C", dir, "rev-parse", "--short", "HEAD").Output(); err == nil {
			snap.Branch = "detached@" + strings.TrimSpace(string(rev))
		}
	}
	if st, err := exec.CommandContext(gctx, gitBin, "-c", "core.quotepath=false", "-C", dir, "status", "--short").Output(); err == nil {
		snap.StatusOut = strings.TrimRight(string(st), "\n")
	}
	if ds, err := exec.CommandContext(gctx, gitBin, "-c", "core.quotepath=false", "-C", dir, "diff", "--stat").Output(); err == nil {
		snap.DiffStat = strings.TrimRight(string(ds), "\n")
	}
	if db, err := exec.CommandContext(gctx, gitBin, "-c", "core.quotepath=false", "-C", dir, "diff", "--no-color").Output(); err == nil {
		lines := strings.Split(string(db), "\n")
		if len(lines) > 350 {
			lines = append(lines[:350], fmt.Sprintf("... (truncated %d more lines)", len(lines)-350))
		}
		snap.DiffBody = strings.TrimRight(strings.Join(lines, "\n"), "\n")
	}
	return snap
}

func collectBoardAndInfra(ctx context.Context, seq uint64, deps Dependencies, opts Options) BoardPollResult {
	res := BoardPollResult{
		Seq:      seq,
		Sessions: make(map[string]SessionActivity),
	}
	if deps.Board == nil {
		res.Err = fmt.Errorf("BoardSource 미설정")
		return res
	}
	snap, pool, err := deps.Board.Snapshot(ctx)
	if err != nil {
		res.Err = err
		return res
	}
	res.Snapshot = snap
	res.Pool = pool

	if deps.Infra != nil {
		res.Infra = deps.Infra.Probe(ctx, opts, pool, snap.Coordinator)
	} else {
		res.Infra = InfraStatus{
			EndpointURL: opts.EndpointURL,
			UpstreamURL: opts.UpstreamURL,
			Pool:        pool,
			Coord:       snap.Coordinator,
			CheckedAt:   time.Now(),
		}
	}

	// Read live sessions off the UI thread so Update/View remain non-blocking.
	if deps.Sessions != nil {
		// Read sessions for active tasks and the most recent completed tasks (capped for speed)
		tasks := append([]board.Task(nil), snap.Tasks...)
		sort.SliceStable(tasks, func(i, j int) bool {
			ri := stateRank(mapTaskState(tasks[i].State))
			rj := stateRank(mapTaskState(tasks[j].State))
			if ri != rj {
				return ri < rj
			}
			return tasks[i].UpdatedAt > tasks[j].UpdatedAt
		})
		readCount := 0
		for _, t := range tasks {
			if ctx.Err() != nil {
				break
			}
			st := mapTaskState(t.State)
			if st != StateWorking && st != StateQueued && readCount >= 16 {
				continue
			}
			cwd := ""
			if t.Job != nil {
				cwd = t.Job.Cwd
			}
			if t.Worktree != nil && t.Worktree.Path != "" {
				cwd = t.Worktree.Path
			}
			act := deps.Sessions.ReadActivity(ctx, t.TaskID, t.Assignee, t.SessionRef, cwd)
			if act.SessionFile != "" || len(act.Entries) > 0 || act.Latest != "" {
				res.Sessions[t.TaskID] = act
			}
			readCount++
		}
	}
	return res
}

func buildEcosystemCards(
	snap board.Snapshot,
	infra InfraStatus,
	sessions map[string]SessionActivity,
	ttyReg *TTYAttachRegistry,
	workspaceFilter string,
	onlyWorkspace bool,
	workerFilter string,
) ([]AgentCard, []AgentCard, []AgentCard) {
	sessModel := map[string]string{}
	for _, s := range snap.Sessions {
		if s.Model != "" {
			if s.Name != "" {
				sessModel[s.Name] = s.Model
			}
			if s.SessionID != "" {
				sessModel[s.SessionID] = s.Model
			}
		}
	}
	procByPID := map[int]LiveProcess{}
	for _, p := range infra.Processes {
		procByPID[p.PID] = p
	}

	msgsByTask := map[string][]board.Message{}
	for _, m := range snap.Messages {
		if m.TaskID != "" {
			msgsByTask[m.TaskID] = append(msgsByTask[m.TaskID], m)
		}
	}

	// 1. Build Worker cards from board tasks
	workers := make([]AgentCard, 0, len(snap.Tasks))
	workingCount, doneCount, failedCount := 0, 0, 0

	for _, t := range snap.Tasks {
		cwd, wt, sandbox, sessName, model, phase, lastErr, verdict := "", "", "", "", "", "", "", ""
		prompt := t.Title
		attempts, maxAttempts, pid := 0, 0, 0
		if t.Job != nil {
			cwd = t.Job.Cwd
			sandbox = t.Job.Sandbox
			if sandbox == "" && t.Job.ReadOnly {
				sandbox = "read-only"
			}
			sessName = t.Job.SessionName
			model = t.Job.Model
			if t.Job.Prompt != "" {
				prompt = t.Job.Prompt
			}
			phase = t.Job.Phase
			lastErr = t.Job.LastError
			attempts = t.Job.Attempts
			maxAttempts = t.Job.MaxAttempts
			pid = t.Job.RunnerPID
			verdict = t.Job.Verdict
		}
		if t.Worktree != nil && t.Worktree.Path != "" {
			wt = t.Worktree.Path
			if cwd == "" {
				cwd = wt
			}
		}

		// Workspace filter check
		if onlyWorkspace && workspaceFilter != "" && cwd != "" {
			cleanWS := filepath.Clean(workspaceFilter)
			cleanCWD := filepath.Clean(cwd)
			if !isSameOrSubPath(cleanCWD, cleanWS) && !strings.Contains(filepath.ToSlash(cleanCWD), "dok3orchestrator/worktrees") {
				continue
			}
		}

		st := mapTaskState(t.State)
		switch st {
		case StateWorking, StateQueued:
			workingCount++
		case StateDone:
			doneCount++
		case StateFailed:
			failedCount++
		}

		if workerFilter == "WORKING" && st != StateWorking && st != StateQueued {
			continue
		}
		if workerFilter == "FAILED" && st != StateFailed {
			continue
		}

		msgs := t.Messages
		if len(msgs) == 0 {
			msgs = msgsByTask[t.TaskID]
		}
		liveAct := sessions[t.TaskID]
		if model == "" {
			model = firstNonEmpty(liveAct.Model, sessModel[sessName], sessModel[t.SessionRef])
		}

		entries := liveAct.Entries
		if len(entries) == 0 {
			entries = entriesFromBoardTask(prompt, msgs, lastErr)
		}

		statusLine := deriveWorkerStatusLine(st, liveAct.Latest, msgs, lastErr)
		subtitle := deriveTaskSubtitle(t.Title, prompt, nonEmpty(sessName, t.TaskID))

		card := AgentCard{
			Key:            "worker:" + t.TaskID,
			Role:           RoleWorker,
			ID:             nonEmpty(t.Assignee, "worker"),
			Badge:          nonEmpty(sessName, t.TaskID),
			State:          st,
			Model:          model,
			Sandbox:        sandbox,
			TaskID:         t.TaskID,
			SessionRef:     t.SessionRef,
			SessionFile:    liveAct.SessionFile,
			SessionSource:  nonEmpty(liveAct.SourceName, "board"),
			LiveAction:     liveAct.Latest,
			SessionEntries: entries,
			TokensIn:       liveAct.TokensIn,
			TokensOut:      liveAct.TokensOut,
			GroupID:        t.GroupID,
			CWD:            cwd,
			Worktree:       wt,
			PID:            pid,
			Attempts:       attempts,
			MaxAttempts:    maxAttempts,
			CreatedAt:      unixFloatTime(t.CreatedAt),
			UpdatedAt:      unixFloatTime(t.UpdatedAt),
			Subtitle:       subtitle,
			StatusLine:     statusLine,
			Phase:          phase,
			Prompt:         prompt,
			LastError:      lastErr,
			Verdict:        verdict,
			Messages:       msgs,
			CanCancel:      st == StateWorking || st == StateQueued,
		}
		if p, ok := procByPID[pid]; ok {
			card.RSSKB = p.RSSKB
		}
		card.CanAttach = ttyReg != nil && ttyReg.CanAttach(card)
		workers = append(workers, card)
	}

	sort.SliceStable(workers, func(i, j int) bool {
		ri := stateRank(workers[i].State)
		rj := stateRank(workers[j].State)
		if ri != rj {
			return ri < rj
		}
		return workers[i].UpdatedAt.After(workers[j].UpdatedAt)
	})

	if workerFilter == "ACTIVE" && len(workers) > 0 {
		var earliestActive time.Time
		for _, w := range workers {
			if w.State == StateWorking || w.State == StateQueued {
				if !w.CreatedAt.IsZero() && (earliestActive.IsZero() || w.CreatedAt.Before(earliestActive)) {
					earliestActive = w.CreatedAt
				}
			}
		}
		filtered := make([]AgentCard, 0, len(workers))
		if !earliestActive.IsZero() {
			cutoff := earliestActive.Add(-2 * time.Minute)
			for _, w := range workers {
				if w.State == StateWorking || w.State == StateQueued || !w.UpdatedAt.Before(cutoff) {
					filtered = append(filtered, w)
				}
			}
		} else {
			cutoff := time.Now().Add(-15 * time.Minute)
			for _, w := range workers {
				if !w.UpdatedAt.Before(cutoff) {
					filtered = append(filtered, w)
				}
			}
			if len(filtered) == 0 {
				limit := 3
				if len(workers) < limit {
					limit = len(workers)
				}
				filtered = workers[:limit]
			}
		}
		workers = filtered
	}

	// 2. Build Orchestrator card
	leader := "coordinator"
	var term uint64
	leaseRem := ""
	orchState := StateIdle
	if snap.Coordinator != nil && snap.Coordinator.Leader != "" {
		leader = snap.Coordinator.Leader
		term = snap.Coordinator.Term
		rem := time.Until(unixFloatTime(snap.Coordinator.LeaseUntil))
		if rem > 0 {
			leaseRem = fmtDuration(rem)
			if workingCount > 0 {
				orchState = StateWorking
			} else {
				orchState = StateHealthy
			}
		} else {
			leaseRem = "expired"
			if workingCount > 0 {
				orchState = StateWorking
			}
		}
	} else if workingCount > 0 {
		orchState = StateWorking
	}

	orchBadge := "vacant"
	if snap.Coordinator != nil && snap.Coordinator.Leader != "" {
		orchBadge = fmt.Sprintf("leader · term %d", term)
		if leaseRem != "" {
			orchBadge += " · TTL " + leaseRem
		}
	}
	wsLabel := filepath.Base(nonEmpty(workspaceFilter, "."))
	orchSub := fmt.Sprintf("ws:%s · run %d · done %d · err %d", wsLabel, workingCount, doneCount, failedCount)
	orchStatus := "대기 중 (활성 워커 없음)"
	var orchEntries []SessionEntry
	if len(workers) > 0 {
		var liveParts []string
		for _, w := range workers {
			if w.State == StateWorking || w.State == StateQueued {
				step := fmt.Sprintf("[%s/%s] %s", w.ID, w.Badge, w.StatusLine)
				liveParts = append(liveParts, step)
				orchEntries = append(orchEntries, SessionEntry{
					Timestamp: w.UpdatedAt.Format("15:04:05"),
					Kind:      EntryToolCall,
					Title:     w.ID + "/" + w.Badge,
					Body:      w.StatusLine,
				})
			}
		}
		if len(liveParts) > 0 {
			orchStatus = liveParts[0]
		} else {
			orchStatus = fmt.Sprintf("최근 완료: [%s/%s] %s", workers[0].ID, workers[0].Badge, workers[0].StatusLine)
			orchEntries = append(orchEntries, SessionEntry{
				Timestamp: workers[0].UpdatedAt.Format("15:04:05"),
				Kind:      EntryAssistant,
				Title:     workers[0].ID + "/" + workers[0].Badge,
				Body:      workers[0].StatusLine,
			})
		}
	}
	orchCard := AgentCard{
		Key:            "orch:" + leader,
		Role:           RoleOrchestrator,
		ID:             leader,
		Badge:          orchBadge,
		State:          orchState,
		CWD:            workspaceFilter,
		UpdatedAt:      time.Now(),
		Subtitle:       orchSub,
		StatusLine:     orchStatus,
		SessionSource:  "board",
		SessionEntries: orchEntries,
	}
	if len(workers) > 0 {
		orchCard.Messages = workers[0].Messages
	}
	orchestrators := []AgentCard{orchCard}

	// 3. Build Auxiliary / Infrastructure cards (100% dynamic, ZERO hardcoded personal/vendor assumptions)
	aux := make([]AgentCard, 0, 4)
	seenAux := map[string]bool{}
	for _, p := range infra.Processes {
		if p.Kind != "dok3-mcp" && !isWatchedAuxKind(p.Kind) {
			continue
		}
		if seenAux[p.Kind] {
			continue
		}
		seenAux[p.Kind] = true
		sub, status := describeAuxProcess(p.Kind, infra)
		aux = append(aux, AgentCard{
			Key:           "aux:" + p.Kind,
			Role:          RoleAuxiliary,
			ID:            p.Kind,
			Badge:         fmt.Sprintf("PID %d · %dMB", p.PID, p.RSSKB/1024),
			State:         StateHealthy,
			PID:           p.PID,
			RSSKB:         p.RSSKB,
			UpdatedAt:     time.Now(),
			Subtitle:      sub,
			StatusLine:    status,
			Prompt:        p.Command,
			SessionSource: "probe",
			SessionEntries: []SessionEntry{
				{Kind: EntrySystem, Title: "PROCESS", Body: p.Command},
				{Kind: EntryAssistant, Title: "STATUS", Body: status},
			},
		})
	}
	if infra.EndpointURL != "" {
		st := StateOffline
		pres := "연결 불가 (" + FitPlain(infra.EndpointErr, 36) + ")"
		if infra.EndpointOK {
			st = StateHealthy
			if infra.TotalRecentReq > 0 {
				pres = fmt.Sprintf("정상 · 최근 %d건 (%.1f tok/s)", infra.TotalRecentReq, infra.RecentTokPerSec)
			} else if len(infra.EndpointModels) > 0 {
				pres = "정상 · 모델 " + FitPlain(strings.Join(infra.EndpointModels, ", "), 36)
			} else {
				pres = "정상 응답 (" + shortEndpointHost(infra.EndpointURL) + ")"
			}
		}
		aux = append(aux, AgentCard{
			Key:           "aux:endpoint",
			Role:          RoleAuxiliary,
			ID:            "llm-endpoint",
			Badge:         shortEndpointHost(infra.EndpointURL),
			State:         st,
			UpdatedAt:     infra.CheckedAt,
			Subtitle:      "설정된 LLM API 엔드포인트 (" + infra.EndpointURL + ")",
			StatusLine:    pres,
			SessionSource: "probe",
			SessionEntries: []SessionEntry{
				{Kind: EntrySystem, Title: "ENDPOINT", Body: infra.EndpointURL},
				{Kind: EntryAssistant, Title: "HEALTH", Body: pres},
			},
		})
	}
	if len(aux) == 0 {
		aux = append(aux, AgentCard{
			Key:           "aux:board",
			Role:          RoleAuxiliary,
			ID:            "dok3-board",
			Badge:         fmt.Sprintf("pool %d", infra.Pool.Running),
			State:         StateHealthy,
			UpdatedAt:     time.Now(),
			Subtitle:      "로컬 A2A 보드 스토리지 연결됨",
			StatusLine:    fmt.Sprintf("태스크 %d건 · 세션 %d건 · 풀 실행 %d", len(snap.Tasks), len(snap.Sessions), infra.Pool.Running),
			SessionSource: "board",
		})
	}

	return orchestrators, workers, aux
}

func isWatchedAuxKind(kind string) bool {
	for _, tok := range strings.Split(os.Getenv("DOK3_TUI_WATCH_PROCS"), ",") {
		if strings.EqualFold(strings.TrimSpace(tok), kind) && tok != "" {
			return true
		}
	}
	return false
}

func describeAuxProcess(kind string, infra InfraStatus) (string, string) {
	if kind == "dok3-mcp" {
		return "A2A/MCP 브릿지 및 공유 보드 서버", fmt.Sprintf("정상 가동 (running=%d · stale=%d)", infra.Pool.Running, infra.Pool.Stale)
	}
	return "사용자 지정 감시 프로세스 (" + kind + ")", "실행 중"
}

func entriesFromBoardTask(prompt string, msgs []board.Message, lastErr string) []SessionEntry {
	var entries []SessionEntry
	if prompt != "" && len(msgs) == 0 {
		entries = append(entries, SessionEntry{Kind: EntryUser, Title: "USER", Body: prompt})
	}
	for _, m := range msgs {
		ts := ""
		if m.CreatedAt > 0 {
			ts = unixFloatTime(m.CreatedAt).Format("15:04:05")
		}
		kind := EntryAssistant
		title := fmt.Sprintf("%s → %s (%s)", m.FromAgent, m.ToAgent, m.Intent)
		if strings.EqualFold(m.Intent, "delegate") {
			kind = EntryUser
		}
		entries = append(entries, SessionEntry{Timestamp: ts, Kind: kind, Title: title, Body: m.Content})
	}
	if lastErr != "" {
		entries = append(entries, SessionEntry{Kind: EntryError, Title: "ERROR", Body: lastErr, IsError: true})
	}
	return entries
}

func deriveTaskSubtitle(title, prompt, fallback string) string {
	src := nonEmpty(title, prompt)
	if src == "" {
		return fallback
	}
	for _, line := range strings.Split(src, "\n") {
		if t := SanitizeOneLine(line); t != "" {
			return FitPlain(t, 72)
		}
	}
	return fallback
}

func deriveWorkerStatusLine(st AgentState, liveLatest string, msgs []board.Message, lastErr string) string {
	switch st {
	case StateWorking:
		if liveLatest != "" {
			return liveLatest
		}
		return "세션 스트림 대기 중…"
	case StateQueued:
		return "실행 큐 대기 중"
	case StateFailed:
		if lastErr != "" {
			return "✗ " + FitPlain(lastErr, 64)
		}
		return "✗ 작업 실패 (세션/메시지 확인)"
	case StateDone:
		if liveLatest != "" {
			return liveLatest
		}
		if len(msgs) > 0 {
			return "✓ " + FitPlain(msgs[len(msgs)-1].Content, 64)
		}
		return "✓ 작업 완료"
	default:
		return "유휴 상태"
	}
}

func shortEndpointHost(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return FitPlain(raw, 16)
	}
	if port := u.Port(); port != "" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost") {
		return ":" + port
	}
	return FitPlain(u.Host, 18)
}

func isSameOrSubPath(target, base string) bool {
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return false
	}
	return rel == "." || (!strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != "..")
}

func mapTaskState(s string) AgentState {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "working", "running", "in_progress":
		return StateWorking
	case "queued", "pending", "submitted":
		return StateQueued
	case "completed", "done", "succeeded":
		return StateDone
	case "failed", "error", "canceled", "cancelled":
		return StateFailed
	default:
		return StateIdle
	}
}

func stateRank(st AgentState) int {
	switch st {
	case StateWorking:
		return 0
	case StateQueued:
		return 1
	case StateFailed:
		return 2
	case StateDone:
		return 3
	default:
		return 4
	}
}

func unixFloatTime(f float64) time.Time {
	if f <= 0 {
		return time.Time{}
	}
	sec := int64(f)
	nsec := int64((f - float64(sec)) * 1e9)
	return time.Unix(sec, nsec)
}

func nonEmpty(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return strings.TrimSpace(s)
}

func fmtDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	sec := int(d.Seconds())
	if sec < 60 {
		return fmt.Sprintf("%ds", sec)
	}
	if sec < 3600 {
		return fmt.Sprintf("%dm%02ds", sec/60, sec%60)
	}
	return fmt.Sprintf("%dh%02dm", sec/3600, (sec%3600)/60)
}
