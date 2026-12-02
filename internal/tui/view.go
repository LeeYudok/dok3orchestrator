package tui

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

const (
	minTermWidth  = 60
	minTermHeight = 16
)

func (m Model) View() string {
	w := m.width
	h := m.height
	if w <= 0 {
		w = 120
	}
	if h <= 0 {
		h = 36
	}
	// If actual terminal is genuinely smaller than our minimum split layout, render
	// a clean single-box hint sized to the REAL terminal width so borders never wrap.
	if w < minTermWidth || h < minTermHeight {
		msg := []string{
			m.pal.Warn.Render("터미널 창이 너무 작습니다"),
			m.pal.Dim.Render(fmt.Sprintf("현재: %dx%d · 최소: %dx%d", w, h, minTermWidth, minTermHeight)),
			m.pal.Dim.Render("창 크기를 키우거나 q 키로 종료하세요."),
		}
		boxW := w
		if boxW < 10 {
			boxW = 10
		}
		boxH := h
		if boxH < 5 {
			boxH = 5
		}
		return RenderBox("DOK3 TUI", "", msg, boxW, boxH, m.pal.FocusBorder, m.pal.SectionHdr, m.pal.CardMeta)
	}

	header := m.renderHeader(w)
	footer := m.renderFooter(w)
	bodyH := h - 2

	if m.showHelp {
		return strings.Join([]string{header, m.renderHelpOverlay(w, bodyH), footer}, "\n")
	}

	if m.zoomRight {
		rightBox := m.renderRightInspector(w, bodyH)
		return strings.Join([]string{header, rightBox, footer}, "\n")
	}

	leftW, rightW, gap := m.splitWidths(w)
	leftCol := m.renderLeftEcosystem(leftW, bodyH)
	rightCol := m.renderRightInspector(rightW, bodyH)
	body := JoinColumns(leftCol, rightCol, leftW, rightW, gap)
	return strings.Join([]string{header, body, footer}, "\n")
}

func (m Model) splitWidths(w int) (leftW, rightW, gap int) {
	gap = 1
	// Give right live-session pane generous room (~58% width) so agent sessions read cleanly!
	leftW = int(float64(w) * 0.42)
	if leftW < 38 {
		leftW = 38
	}
	if leftW > w-38 {
		leftW = w - 38
	}
	rightW = w - leftW - gap
	if rightW < 24 {
		rightW = 24
	}
	return leftW, rightW, gap
}

func (m Model) currentRightMaxScroll() int {
	w := m.width
	h := m.height
	if w < minTermWidth {
		w = minTermWidth
	}
	if h < minTermHeight {
		h = minTermHeight
	}
	bodyH := h - 2
	rightW := w
	if !m.zoomRight {
		_, rightW, _ = m.splitWidths(w)
	}
	innerW := rightW - 4
	innerH := bodyH - 2
	if m.activeTab == tabLive {
		sessBoxW := innerW
		sessBoxH := innerH - 5 // tabBar + div + 2 meta lines + div
		if sessBoxH < 5 {
			sessBoxH = 5
		}
		lines := m.buildLiveSessionLines(sessBoxW - 4)
		viewH := sessBoxH - 2
		if viewH < 1 {
			viewH = 1
		}
		if len(lines) > viewH {
			return len(lines) - viewH
		}
		return 0
	}
	var rawBody []string
	switch m.activeTab {
	case tabDiff:
		rawBody = m.buildDiffTab(innerW)
	case tabLLM:
		rawBody = m.buildLLMTab(innerW)
	case tabMsg:
		rawBody = m.buildMsgTab(innerW)
	case tabInfra:
		rawBody = m.buildInfraTab(innerW)
	}
	viewH := innerH - 2
	if viewH < 1 {
		viewH = 1
	}
	if len(rawBody) > viewH {
		return len(rawBody) - viewH
	}
	return 0
}

func (m Model) renderHeader(w int) string {
	p := m.pal
	wsName := filepath.Base(nonEmpty(m.opts.Workspace, "."))
	scopeTag := "ALL"
	if m.onlyWorkspace {
		scopeTag = wsName
	}

	parts := []string{
		p.HeaderBrand.Render("DOK3 ECOSYSTEM"),
		p.HeaderBar.Render(" ws:" + FitPlain(scopeTag, 16) + " "),
	}

	if m.infra.EndpointURL != "" {
		hostTag := shortEndpointHost(m.infra.EndpointURL)
		if m.infra.EndpointOK {
			parts = append(parts, p.OK.Render("●API"+hostTag))
		} else {
			parts = append(parts, p.Err.Render("●API:OFF"))
		}
	}

	if m.infra.UpstreamURL != "" {
		if m.infra.UpstreamOK {
			modelTag := "ready"
			if len(m.infra.LoadedModels) > 0 {
				modelTag = FitPlain(m.infra.LoadedModels[0], 16)
			} else if len(m.infra.UpstreamModels) > 0 {
				modelTag = FitPlain(m.infra.UpstreamModels[0], 14)
			}
			parts = append(parts, p.OK.Render("●"+modelTag))
		} else {
			parts = append(parts, p.Err.Render("●UPSTREAM:OFF"))
		}
	}

	runN := 0
	for _, c := range m.workerCards {
		if c.State == StateWorking || c.State == StateQueued {
			runN++
		}
	}
	parts = append(parts, p.Accent.Render(fmt.Sprintf("workers:%d(%d run)", len(m.workerCards), runN)))

	if m.infra.TotalRecentReq > 0 {
		parts = append(parts, p.Metric.Render(fmt.Sprintf("%dreq %.0ft/s", m.infra.TotalRecentReq, m.infra.RecentTokPerSec)))
	}

	themeTag := "LIGHT"
	if p.Dark {
		themeTag = "DARK"
	}
	parts = append(parts, p.Dim.Render("["+themeTag+"]"))

	line := strings.Join(parts, p.HeaderBar.Render(" │ "))
	return FitStyled(line, w)
}

func (m Model) renderFooter(w int) string {
	p := m.pal
	if m.confirmCancelTask != "" {
		bar := p.ConfirmBar.Render(fmt.Sprintf(" 태스크 %s 정말 취소할까요? [y] 확인 / [n] 취소 ", m.confirmCancelTask))
		return FitStyled(bar, w)
	}
	if m.lastPollErr != "" {
		return FitStyled(p.Err.Render(" 보드 조회 오류: "+FitPlain(m.lastPollErr, w-18)), w)
	}
	if m.statusToast != "" && time.Since(m.statusToastAt) < 4*time.Second {
		return FitStyled(p.Accent.Render(" ● "+FitPlain(m.statusToast, w-6)), w)
	}

	keys := []struct{ k, v string }{
		{"↑↓", "선택"},
		{"←→", "패널"},
		{"a", "TTY붙기"},
		{"v", "상세"},
		{"z", "줌"},
		{"1-5", "탭"},
		{"f", "필터:" + m.workerFilter},
		{"w", "범위"},
		{"x", "취소"},
		{"t", "테마"},
		{"?", "도움말"},
		{"q", "종료"},
	}
	var segs []string
	for _, kv := range keys {
		segs = append(segs, p.FooterKey.Render(kv.k)+p.FooterBar.Render(" "+kv.v))
	}
	return FitStyled(" "+strings.Join(segs, p.FooterBar.Render(" · ")), w)
}

func (m Model) renderLeftEcosystem(w, totalH int) string {
	p := m.pal
	orchH := 5
	auxH := len(m.auxCards) + 2
	if auxH < 3 {
		auxH = 3
	}
	if auxH > 5 {
		auxH = 5
	}
	workersH := totalH - orchH - auxH
	if workersH < 6 {
		workersH = 6
		auxH = totalH - orchH - workersH
		if auxH < 3 {
			auxH = 3
			orchH = totalH - workersH - auxH
		}
	}

	innerW := w - 4

	// 1. [ORCHESTRATOR] Box
	orchLines := make([]string, 0, 3)
	orchBadge := "standby"
	if len(m.orchCards) > 0 {
		c := m.orchCards[0]
		orchBadge = c.Badge
		selected := !m.focusRight && m.selectedKey == c.Key
		orchLines = append(orchLines, m.renderFullCard(c, innerW, selected)...)
	}
	orchBdr := p.OrchBorder
	if !m.focusRight && len(m.orchCards) > 0 && m.selectedKey == m.orchCards[0].Key {
		orchBdr = p.FocusBorder
	}
	orchBox := RenderBox("ORCHESTRATOR", orchBadge, orchLines, w, orchH, orchBdr, p.OrchTitle, p.CardMeta)

	// 2. [WORKERS] Box
	runningN, doneN, failN := 0, 0, 0
	for _, c := range m.workerCards {
		switch c.State {
		case StateWorking, StateQueued:
			runningN++
		case StateDone:
			doneN++
		case StateFailed:
			failN++
		}
	}
	workerBadge := fmt.Sprintf("%d run · %d ok", runningN, doneN)
	if failN > 0 {
		workerBadge += fmt.Sprintf(" · %d err", failN)
	}
	if m.workerFilter != "ALL" {
		workerBadge = "[" + m.workerFilter + "] " + workerBadge
	}

	workerInnerH := workersH - 2
	const cardHeight = 3
	maxVisibleCards := workerInnerH / cardHeight
	if maxVisibleCards < 1 {
		maxVisibleCards = 1
	}

	selWorkerIdx := -1
	for i, c := range m.workerCards {
		if c.Key == m.selectedKey {
			selWorkerIdx = i
			break
		}
	}
	startIdx := 0
	if selWorkerIdx >= maxVisibleCards {
		startIdx = selWorkerIdx - maxVisibleCards + 1
	}
	if startIdx+maxVisibleCards > len(m.workerCards) {
		startIdx = len(m.workerCards) - maxVisibleCards
		if startIdx < 0 {
			startIdx = 0
		}
	}

	workerLines := make([]string, 0, workerInnerH)
	if len(m.workerCards) == 0 {
		workerLines = append(workerLines, p.Dim.Render("  표시할 워커 태스크가 없습니다 (f: 필터, w: 범위)"))
	} else {
		endIdx := startIdx + maxVisibleCards
		if endIdx > len(m.workerCards) {
			endIdx = len(m.workerCards)
		}
		for i := startIdx; i < endIdx; i++ {
			c := m.workerCards[i]
			selected := !m.focusRight && m.selectedKey == c.Key
			workerLines = append(workerLines, m.renderFullCard(c, innerW, selected)...)
		}
		if len(m.workerCards) > maxVisibleCards {
			workerBadge = fmt.Sprintf("%d-%d/%d · %s", startIdx+1, endIdx, len(m.workerCards), workerBadge)
		}
	}
	workerBdr := p.WorkerBorder
	if !m.focusRight && selWorkerIdx >= 0 {
		workerBdr = p.FocusBorder
	}
	workerBox := RenderBox("WORKERS", workerBadge, workerLines, w, workersH, workerBdr, p.WorkerTitle, p.CardMeta)

	// 3. [INFRA / AUX] Box
	auxInnerH := auxH - 2
	selAuxIdx := -1
	for i, c := range m.auxCards {
		if c.Key == m.selectedKey {
			selAuxIdx = i
			break
		}
	}
	auxStart := 0
	if selAuxIdx >= auxInnerH && auxInnerH > 0 {
		auxStart = selAuxIdx - auxInnerH + 1
	}
	auxLines := make([]string, 0, auxInnerH)
	for i := auxStart; i < len(m.auxCards) && len(auxLines) < auxInnerH; i++ {
		c := m.auxCards[i]
		selected := !m.focusRight && m.selectedKey == c.Key
		auxLines = append(auxLines, m.renderCompactAuxCard(c, innerW, selected))
	}
	auxBdr := p.AuxBorder
	if !m.focusRight && selAuxIdx >= 0 {
		auxBdr = p.FocusBorder
	}
	auxBadge := fmt.Sprintf("%d active", len(m.auxCards))
	auxBox := RenderBox("INFRA / AUX", auxBadge, auxLines, w, auxH, auxBdr, p.AuxTitle, p.CardMeta)

	return strings.Join([]string{orchBox, workerBox, auxBox}, "\n")
}

// renderFullCard renders 3 crisp CJK-safe lines using real board & session data only:
//
//	Line 1: <dot> <agent> [<session>]  <model>·<tok>·<elapsed>  <STATE>
//	Line 2:   ▸ <task subtitle>
//	Line 3:   ↳ <live current session action / status>
func (m Model) renderFullCard(c AgentCard, width int, selected bool) []string {
	p := m.pal
	dot := p.StateDot(c.State, m.tick)

	elapsed := ""
	if c.State == StateWorking && !c.CreatedAt.IsZero() {
		elapsed = fmtDuration(time.Since(c.CreatedAt))
	} else if !c.UpdatedAt.IsZero() && c.Role == RoleWorker {
		elapsed = c.UpdatedAt.Format("15:04")
	}
	metaParts := make([]string, 0, 3)
	if c.Model != "" {
		metaParts = append(metaParts, FitPlain(c.Model, 12))
	}
	if c.TokensIn > 0 {
		metaParts = append(metaParts, fmt.Sprintf("%.1fk", float64(c.TokensIn)/1000.0))
	}
	if elapsed != "" {
		metaParts = append(metaParts, elapsed)
	}
	metaPlain := strings.Join(metaParts, "·")

	var line1 string
	if selected {
		prefix := "▸ " + ansiStripDot(c.State, m.tick) + " " + c.ID
		if c.Badge != "" {
			prefix += " [" + FitPlain(c.Badge, 16) + "]"
		}
		right := strings.ToUpper(string(c.State))
		if metaPlain != "" {
			right = metaPlain + " " + right
		}
		gapW := width - DisplayWidth(prefix) - DisplayWidth(right)
		if gapW < 1 {
			prefix = FitPlain(prefix, width-DisplayWidth(right)-1)
			gapW = width - DisplayWidth(prefix) - DisplayWidth(right)
			if gapW < 1 {
				gapW = 1
			}
		}
		line1 = p.SelectedRow.Render(PadPlain(prefix+strings.Repeat(" ", gapW)+right, width))
	} else {
		left := dot + " " + p.CardTitle.Render(c.ID)
		if c.Badge != "" {
			left += " " + p.CardMeta.Render("["+FitPlain(c.Badge, 16)+"]")
		}
		right := p.StateText(c.State)
		if metaPlain != "" {
			right = p.CardMeta.Render(metaPlain+" ") + right
		}
		lw := DisplayWidth(left)
		rw := DisplayWidth(right)
		if lw+rw+1 > width {
			avail := width - rw - 1
			if avail < 6 {
				avail = 6
			}
			left = FitStyled(left, avail)
			lw = DisplayWidth(left)
		}
		gap := width - lw - rw
		if gap < 1 {
			gap = 1
		}
		line1 = left + strings.Repeat(" ", gap) + right
	}

	subTag := "  " + p.SubLabel.Render("▸ ")
	line2 := subTag + p.SubText.Render(FitPlain(nonEmpty(c.Subtitle, "-"), width-DisplayWidth(subTag)))

	actTag := "  " + p.ActLabel.Render("↳ ")
	line3 := actTag + p.ActText.Render(FitPlain(nonEmpty(c.StatusLine, "-"), width-DisplayWidth(actTag)))

	return []string{line1, line2, line3}
}

func (m Model) renderCompactAuxCard(c AgentCard, width int, selected bool) string {
	p := m.pal
	if selected {
		text := fmt.Sprintf("▸ %s %s (%s) · %s", ansiStripDot(c.State, m.tick), c.ID, FitPlain(c.Badge, 14), c.StatusLine)
		return p.SelectedRow.Render(PadPlain(text, width))
	}
	dot := p.StateDot(c.State, m.tick)
	head := dot + " " + p.CardTitle.Render(c.ID)
	if c.Badge != "" {
		head += " " + p.CardMeta.Render("("+FitPlain(c.Badge, 14)+")")
	}
	sep := p.Dim.Render(" · ")
	avail := width - DisplayWidth(head) - DisplayWidth(sep)
	if avail < 4 {
		return FitStyled(head, width)
	}
	return head + sep + p.ActText.Render(FitPlain(c.StatusLine, avail))
}

func ansiStripDot(st AgentState, tick int) string {
	switch st {
	case StateWorking:
		return spinnerFrames[tick%len(spinnerFrames)]
	case StateQueued:
		return queuedFrames[tick%len(queuedFrames)]
	case StateDone:
		return "✓"
	case StateFailed:
		return "✗"
	case StateHealthy, StateOffline:
		return "●"
	default:
		return "○"
	}
}

func (m Model) renderRightInspector(w, h int) string {
	p := m.pal
	innerW := w - 4
	innerH := h - 2

	// Tab bar
	tabs := make([]string, 0, len(tabNames))
	for i, name := range tabNames {
		if i == m.activeTab {
			tabs = append(tabs, p.TabActive.Render(name))
		} else {
			tabs = append(tabs, p.TabIdle.Render(name))
		}
	}
	tabBar := strings.Join(tabs, " ")
	divider := p.DimBorder.Render(strings.Repeat("─", innerW))

	title := "INSPECTOR"
	if c := m.selectedCard(); c != nil {
		title = fmt.Sprintf("%s · %s", strings.ToUpper(string(c.Role)), c.ID)
		if c.Badge != "" {
			title += " [" + FitPlain(c.Badge, 20) + "]"
		}
	}

	bdr := p.RightBorder
	if m.focusRight || m.zoomRight {
		bdr = p.FocusBorder
	}

	// Tab 1 (Live): Dedicated compact meta strip + divider + TALL ISOLATED AGENT SESSION BOX
	if m.activeTab == tabLive {
		return m.renderLiveSessionInspector(w, h, innerW, innerH, tabBar, divider, title)
	}

	// Tabs 2..5: Scrollable detail views
	var rawBody []string
	switch m.activeTab {
	case tabDiff:
		rawBody = m.buildDiffTab(innerW)
	case tabLLM:
		rawBody = m.buildLLMTab(innerW)
	case tabMsg:
		rawBody = m.buildMsgTab(innerW)
	case tabInfra:
		rawBody = m.buildInfraTab(innerW)
	}

	viewH := innerH - 2
	if viewH < 1 {
		viewH = 1
	}
	maxScroll := len(rawBody) - viewH
	if maxScroll < 0 {
		maxScroll = 0
	}
	scroll := m.rightScroll
	if scroll > maxScroll {
		scroll = maxScroll
	}
	if scroll < 0 {
		scroll = 0
	}
	end := scroll + viewH
	if end > len(rawBody) {
		end = len(rawBody)
	}
	visible := rawBody[scroll:end]

	lines := make([]string, 0, innerH)
	lines = append(lines, tabBar, divider)
	lines = append(lines, visible...)

	badge := fmt.Sprintf("L %d-%d/%d", scroll+1, end, len(rawBody))
	if len(rawBody) == 0 {
		badge = "empty"
	}
	if m.zoomRight {
		badge = "ZOOM · " + badge
	}
	return RenderBox(title, badge, lines, w, h, bdr, p.SectionHdr, p.CardMeta)
}

// renderLiveSessionInspector renders Tab 1 with:
//   - Compact 2-line worker metadata & TTY attach hint
//   - Horizontal divider line
//   - Tall isolated bordered session box rendering the real agent session transcript verbatim
func (m Model) renderLiveSessionInspector(w, h, innerW, innerH int, tabBar, divider, title string) string {
	p := m.pal
	c := m.selectedCard()

	metaLine1 := p.Dim.Render("  선택된 에이전트 카드가 없습니다.")
	metaLine2 := p.Dim.Render("  [a] 실제 TTY 붙기 · [v] 상세 토글 · [F] 팔로우 · [z] 전체화면")
	sessTitle := "AGENT SESSION"
	sessBadge := "EMPTY"

	if c != nil {
		workParts := []string{
			p.StateDot(c.State, m.tick) + " " + p.StateText(c.State),
			p.CardTitle.Render(c.ID),
		}
		if c.Badge != "" {
			workParts = append(workParts, p.Accent.Render(FitPlain(c.Badge, 18)))
		}
		if c.Model != "" {
			workParts = append(workParts, p.Label.Render(FitPlain(c.Model, 16)))
		}
		if c.TokensIn > 0 || c.TokensOut > 0 {
			workParts = append(workParts, p.Metric.Render(fmt.Sprintf("%.1fk/%.1fk tok", float64(c.TokensIn)/1000.0, float64(c.TokensOut)/1000.0)))
		}
		if c.State == StateWorking && !c.CreatedAt.IsZero() {
			workParts = append(workParts, p.CardMeta.Render(fmtDuration(time.Since(c.CreatedAt))))
		}
		if c.Sandbox != "" {
			workParts = append(workParts, p.Dim.Render(FitPlain(c.Sandbox, 16)))
		}
		metaLine1 = " " + strings.Join(workParts, p.Dim.Render(" · "))

		cwdStr := shortenHomePaths(nonEmpty(c.Worktree, c.CWD))
		attachHint := p.Dim.Render("[a] TTY 미지원")
		if c.CanAttach {
			attachHint = p.FooterKey.Render("[a] 실제 TTY 붙기")
		}
		if cwdStr != "" {
			availCwd := innerW - DisplayWidth(attachHint) - 10
			if availCwd < 10 {
				availCwd = 10
			}
			metaLine2 = " " + p.Dim.Render("cwd: "+FitPlain(cwdStr, availCwd)) + "   " + attachHint
		} else {
			metaLine2 = " " + attachHint
		}

		refTag := nonEmpty(c.SessionRef, c.TaskID)
		if refTag != "" {
			sessTitle = fmt.Sprintf("LIVE SESSION · %s (%s)", c.ID, FitPlain(refTag, 20))
		} else {
			sessTitle = fmt.Sprintf("LIVE SESSION · %s", c.ID)
		}
	}

	// Tall isolated box height: consume all remaining rows below tabBar + divider + 2 meta lines + divider
	sessBoxH := innerH - 5
	if sessBoxH < 5 {
		sessBoxH = 5
	}
	sessInnerW := innerW - 4
	if sessInnerW < 12 {
		sessInnerW = 12
	}
	sessViewH := sessBoxH - 2
	if sessViewH < 1 {
		sessViewH = 1
	}

	sessLines := m.buildLiveSessionLines(sessInnerW)
	maxScroll := len(sessLines) - sessViewH
	if maxScroll < 0 {
		maxScroll = 0
	}
	scroll := m.rightScroll
	if m.followLive {
		scroll = maxScroll
	}
	if scroll > maxScroll {
		scroll = maxScroll
	}
	if scroll < 0 {
		scroll = 0
	}
	end := scroll + sessViewH
	if end > len(sessLines) {
		end = len(sessLines)
	}
	visible := sessLines[scroll:end]

	if c != nil {
		modeTag := "PAUSED"
		if m.followLive {
			modeTag = "FOLLOW"
		}
		srcTag := strings.ToUpper(nonEmpty(c.SessionSource, "LIVE"))
		if c.State == StateWorking {
			sessBadge = fmt.Sprintf("%s %s · %s · %d/%d", spinnerFrames[m.tick%len(spinnerFrames)], srcTag, modeTag, end, len(sessLines))
		} else {
			sessBadge = fmt.Sprintf("%s · %s · %d/%d", srcTag, modeTag, end, len(sessLines))
		}
	}

	sessBdr := p.SessionBorder
	if m.focusRight || m.zoomRight {
		sessBdr = p.FocusBorder
	}
	isolatedBox := RenderBox(sessTitle, sessBadge, visible, innerW, sessBoxH, sessBdr, p.SessionTitle, p.CardMeta)

	lines := make([]string, 0, innerH)
	lines = append(lines, tabBar, divider, metaLine1, metaLine2, divider)
	lines = append(lines, strings.Split(isolatedBox, "\n")...)

	outerBadge := fmt.Sprintf("L %d-%d/%d", scroll+1, end, len(sessLines))
	if len(sessLines) == 0 {
		outerBadge = "empty"
	}
	if m.followLive {
		outerBadge = "LIVE · " + outerBadge
	}
	if m.zoomRight {
		outerBadge = "ZOOM · " + outerBadge
	}
	outerBorder := p.RightBorder
	if m.focusRight || m.zoomRight {
		outerBorder = p.FocusBorder
	}
	return RenderBox(title, outerBadge, lines, w, h, outerBorder, p.SectionHdr, p.CardMeta)
}

// buildLiveSessionLines formats the real agent session entries verbatim in an authentic
// CLI agent terminal layout (User prompt -> Thinking -> Tool Calls & Outputs -> Assistant stream).
func (m Model) buildLiveSessionLines(w int) []string {
	p := m.pal
	c := m.selectedCard()
	if c == nil {
		return []string{p.Dim.Render("표시할 세션이 없습니다.")}
	}
	if len(c.SessionEntries) == 0 {
		out := []string{
			p.Dim.Render("아직 기록된 세션 출력이 없습니다."),
		}
		if c.Prompt != "" {
			out = append(out, "", p.SessUser.Render("▶ USER"))
			for _, wl := range WrapPlain(c.Prompt, w-2) {
				out = append(out, "  "+p.SessText.Render(wl))
			}
		}
		if c.CanAttach {
			out = append(out, "", p.Accent.Render("  [a] 키를 누르면 이 에이전트의 실제 인터랙티브 TTY에 바로 연결합니다."))
		}
		return out
	}

	lines := make([]string, 0, len(c.SessionEntries)*3)
	wrapW := w - 4
	if wrapW < 8 {
		wrapW = 8
	}

	for idx, e := range c.SessionEntries {
		ts := ""
		if e.Timestamp != "" {
			ts = p.Dim.Render(e.Timestamp) + " "
		}
		switch e.Kind {
		case EntryRawTTY:
			lines = append(lines, FitStyled(e.Body, w))

		case EntryUser:
			if idx > 0 {
				lines = append(lines, "")
			}
			lines = append(lines, ts+p.SessUser.Render("▶ "+nonEmpty(e.Title, "USER")))
			bodyLines := WrapPlain(e.Body, wrapW)
			limit := len(bodyLines)
			if !m.verboseSession && limit > 6 {
				limit = 6
			}
			for i := 0; i < limit; i++ {
				lines = append(lines, "  "+p.SessText.Render(bodyLines[i]))
			}
			if limit < len(bodyLines) {
				lines = append(lines, "  "+p.Dim.Render(fmt.Sprintf("… (+%d줄, v 키로 전체 펼침)", len(bodyLines)-limit)))
			}

		case EntryThinking:
			lines = append(lines, ts+p.SessThinking.Render("💭 THINKING"))
			bodyLines := WrapPlain(e.Body, wrapW)
			limit := len(bodyLines)
			if !m.verboseSession && limit > 4 {
				limit = 4
			}
			for i := 0; i < limit; i++ {
				lines = append(lines, "  "+p.SessThinking.Render(bodyLines[i]))
			}
			if limit < len(bodyLines) {
				lines = append(lines, "  "+p.Dim.Render(fmt.Sprintf("… (+%d줄, v 키로 펼침)", len(bodyLines)-limit)))
			}

		case EntryToolCall:
			head := ts + p.SessTool.Render("● "+e.Title)
			if e.Body != "" {
				avail := w - DisplayWidth(head) - 2
				if avail > 6 {
					head += " " + p.SessToolArg.Render("("+FitPlain(e.Body, avail)+")")
				}
			}
			lines = append(lines, head)

		case EntryToolOut:
			outLines := WrapPlain(e.Body, wrapW-2)
			limit := len(outLines)
			if !m.verboseSession && limit > 2 {
				limit = 2
			}
			st := p.SessToolOut
			prefix := "  ⎿ "
			if e.IsError {
				st = p.Err
				prefix = "  ✗ "
			}
			for i := 0; i < limit; i++ {
				if i == 0 {
					lines = append(lines, st.Render(prefix+outLines[i]))
				} else {
					lines = append(lines, "    "+st.Render(outLines[i]))
				}
			}
			if limit < len(outLines) {
				lines = append(lines, "    "+p.Dim.Render(fmt.Sprintf("… (+%d줄, v 키로 펼침)", len(outLines)-limit)))
			}

		case EntryAssistant:
			if idx > 0 {
				lines = append(lines, "")
			}
			lines = append(lines, ts+p.SessAssist.Render("◀ "+nonEmpty(e.Title, "ASSISTANT")))
			for _, wl := range WrapPlain(e.Body, wrapW) {
				lines = append(lines, "  "+p.SessText.Render(wl))
			}

		case EntryError:
			lines = append(lines, "", ts+p.Err.Render("✗ "+nonEmpty(e.Title, "ERROR")))
			for _, wl := range WrapPlain(e.Body, wrapW) {
				lines = append(lines, "  "+p.Err.Render(wl))
			}

		default:
			lines = append(lines, ts+p.Dim.Render("· "+nonEmpty(e.Title, "INFO")))
			for _, wl := range WrapPlain(e.Body, wrapW) {
				lines = append(lines, "  "+p.Dim.Render(wl))
			}
		}
	}

	if c.State == StateWorking {
		lines = append(lines, "", p.DotWorking.Render(spinnerFrames[m.tick%len(spinnerFrames)]+" 에이전트 실행 중 (실시간 스트림 수신 중)…"))
	}
	return lines
}

func (m Model) buildDiffTab(w int) []string {
	p := m.pal
	c := m.selectedCard()
	if c == nil {
		return []string{p.Dim.Render("선택된 카드가 없습니다.")}
	}
	ds, ok := m.diffs[c.Key]
	if !ok {
		return []string{p.Dim.Render("Git diff 로딩 중... (r 키로 재조회)")}
	}
	lines := make([]string, 0, 64)
	lines = append(lines, p.SectionHdr.Render("▸ Git Worktree / Diff"))
	lines = append(lines, fmt.Sprintf("  %s %s   %s %s",
		p.Label.Render("Dir"), FitPlain(ds.Dir, w-28),
		p.Label.Render("Branch"), p.Accent.Render(nonEmpty(ds.Branch, "-")),
	))
	if ds.Err != "" {
		lines = append(lines, "", "  "+p.Warn.Render(ds.Err))
		return lines
	}
	if ds.StatusOut == "" && ds.DiffBody == "" {
		lines = append(lines, "", "  "+p.OK.Render("✓ Working tree clean (변경사항 없음)"))
		return lines
	}
	if ds.StatusOut != "" {
		lines = append(lines, "", p.SectionHdr.Render("▸ git status --short"))
		for _, l := range strings.Split(ds.StatusOut, "\n") {
			lines = append(lines, "  "+p.DiffMeta.Render(l))
		}
	}
	if ds.DiffStat != "" {
		lines = append(lines, "", p.SectionHdr.Render("▸ git diff --stat"))
		for _, l := range strings.Split(ds.DiffStat, "\n") {
			lines = append(lines, "  "+l)
		}
	}
	if ds.DiffBody != "" {
		lines = append(lines, "", p.SectionHdr.Render("▸ git diff"))
		for _, raw := range strings.Split(ds.DiffBody, "\n") {
			for _, wl := range WrapPlain(raw, w-2) {
				switch {
				case strings.HasPrefix(wl, "+++") || strings.HasPrefix(wl, "---") || strings.HasPrefix(wl, "diff --git"):
					lines = append(lines, " "+p.DiffMeta.Render(wl))
				case strings.HasPrefix(wl, "@@"):
					lines = append(lines, " "+p.DiffHunk.Render(wl))
				case strings.HasPrefix(wl, "+"):
					lines = append(lines, " "+p.DiffAdd.Render(wl))
				case strings.HasPrefix(wl, "-"):
					lines = append(lines, " "+p.DiffDel.Render(wl))
				default:
					lines = append(lines, " "+wl)
				}
			}
		}
	}
	return lines
}

func (m Model) buildLLMTab(w int) []string {
	p := m.pal
	lines := make([]string, 0, 48)
	lines = append(lines, p.SectionHdr.Render("▸ LLM 엔드포인트 & 호출 계측"))

	if m.infra.EndpointURL == "" {
		lines = append(lines, "  "+p.Dim.Render("Endpoint : 미설정 (--endpoint 또는 DOK3_TUI_ENDPOINT로 지정)"))
	} else {
		epSt := p.Err.Render("OFFLINE (" + FitPlain(m.infra.EndpointErr, 36) + ")")
		if m.infra.EndpointOK {
			epSt = p.OK.Render("ONLINE")
		}
		lines = append(lines, fmt.Sprintf("  %s %s  (%s)", p.Label.Render("Endpoint :"), epSt, m.infra.EndpointURL))
	}

	if m.infra.UpstreamURL != "" {
		upSt := p.Err.Render("OFFLINE (" + FitPlain(m.infra.UpstreamErr, 36) + ")")
		if m.infra.UpstreamOK {
			upSt = p.OK.Render("ONLINE")
		}
		lines = append(lines, fmt.Sprintf("  %s %s  (%s)", p.Label.Render("Upstream :"), upSt, m.infra.UpstreamURL))
	}

	models := m.infra.UpstreamModels
	if len(models) == 0 {
		models = m.infra.EndpointModels
	}
	if len(models) > 0 {
		loadedSet := map[string]bool{}
		for _, lm := range m.infra.LoadedModels {
			loadedSet[lm] = true
		}
		var mTags []string
		for _, id := range models {
			if loadedSet[id] {
				mTags = append(mTags, p.OK.Render("●"+id+"(loaded)"))
			} else {
				mTags = append(mTags, p.Dim.Render("○"+id))
			}
		}
		lines = append(lines, "  "+p.Label.Render("Models   :")+" "+strings.Join(mTags, "  "))
	}

	if m.infra.TotalRecentReq > 0 {
		lines = append(lines, fmt.Sprintf("  %s 호출 %d건 · 오류 %d건 · 평균 %.1f tok/s",
			p.Label.Render("Metrics  :"),
			m.infra.TotalRecentReq, m.infra.RecentErrCount, m.infra.RecentTokPerSec,
		))
	}

	lines = append(lines, "", p.SectionHdr.Render("▸ 최근 LLM Gateway 호출 기록 (최신순)"))
	if len(m.infra.RecentCalls) == 0 {
		lines = append(lines, "  "+p.Dim.Render("표시할 호출 로그가 없습니다 (--gateway-log-dir 또는 DOK3_TUI_GATEWAY_LOG_DIR 설정 시 표시)."))
		return lines
	}
	for _, call := range m.infra.RecentCalls {
		lines = append(lines, "  "+m.formatGatewayCallLine(call, w-2))
		if call.Error != "" {
			lines = append(lines, "    "+p.Err.Render("ERR: "+FitPlain(call.Error, w-10)))
		}
	}
	return lines
}

func (m Model) formatGatewayCallLine(call GatewayCall, w int) string {
	p := m.pal
	stStyle := p.OK
	if call.Status >= 500 || call.Status == 0 {
		stStyle = p.Err
	} else if call.Status >= 400 {
		stStyle = p.Warn
	}
	line := fmt.Sprintf("%s %s %s %s %s %s",
		p.Dim.Render(call.Timestamp),
		stStyle.Render(fmt.Sprintf("[%d]", call.Status)),
		p.Accent.Render(FitPlain(call.Model, 16)),
		p.CardMeta.Render(FitPlain(call.Caller, 16)),
		p.Metric.Render(fmt.Sprintf("ttft=%dms dur=%.1fs", call.TTFTMs, float64(call.DurMs)/1000.0)),
		p.JSONVal.Render(fmt.Sprintf("tok=%d/%d", call.PromptTok, call.OutTok)),
	)
	return FitStyled(line, w)
}

func (m Model) buildMsgTab(w int) []string {
	p := m.pal
	c := m.selectedCard()
	lines := make([]string, 0, 64)
	lines = append(lines, p.SectionHdr.Render("▸ 보드 메시지 전문 (Delegate / Reply)"))

	msgs := m.snap.Messages
	if c != nil && len(c.Messages) > 0 {
		msgs = c.Messages
		lines = append(lines, p.Dim.Render(fmt.Sprintf("  선택 카드(%s) 메시지 %d건", c.ID, len(msgs))))
	} else {
		lines = append(lines, p.Dim.Render(fmt.Sprintf("  전체 보드 최근 메시지 %d건", len(msgs))))
	}

	if len(msgs) == 0 {
		lines = append(lines, "", "  "+p.Dim.Render("메시지가 없습니다."))
		return lines
	}
	for i := len(msgs) - 1; i >= 0; i-- {
		msg := msgs[i]
		ts := ""
		if msg.CreatedAt > 0 {
			ts = unixFloatTime(msg.CreatedAt).Format("15:04:05")
		}
		hdr := fmt.Sprintf("%s %s → %s [%s]",
			p.Dim.Render(ts),
			p.MsgFrom.Render(msg.FromAgent),
			p.CardTitle.Render(msg.ToAgent),
			p.MsgIntent.Render(msg.Intent),
		)
		lines = append(lines, "", "  "+hdr)
		for _, wl := range WrapPlain(msg.Content, w-4) {
			lines = append(lines, "    "+wl)
		}
	}
	return lines
}

func (m Model) buildInfraTab(w int) []string {
	p := m.pal
	lines := make([]string, 0, 48)
	lines = append(lines, p.SectionHdr.Render("▸ 코디네이터 리스 & 에이전트 풀"))
	if m.infra.Coord != nil && m.infra.Coord.Leader != "" {
		rem := time.Until(unixFloatTime(m.infra.Coord.LeaseUntil))
		lines = append(lines, fmt.Sprintf("  %s %s (term %d · TTL %s)",
			p.Label.Render("Leader   :"), p.OK.Render(m.infra.Coord.Leader), m.infra.Coord.Term, fmtDuration(rem)))
	} else {
		lines = append(lines, "  "+p.Dim.Render("Leader   : 공석 (vacant)"))
	}
	lines = append(lines, fmt.Sprintf("  %s running=%d · stale=%d · sessions=%d · tasks=%d",
		p.Label.Render("Board    :"), m.infra.Pool.Running, m.infra.Pool.Stale, len(m.snap.Sessions), len(m.snap.Tasks)))

	lines = append(lines, "", p.SectionHdr.Render("▸ 실시간 감지 프로세스 (OS Probe)"))
	if len(m.infra.Processes) == 0 {
		lines = append(lines, "  "+p.Dim.Render("감지된 에이전트/인프라 프로세스 없음"))
	} else {
		for _, pr := range m.infra.Processes {
			cmdAvail := w - 42
			if cmdAvail < 8 {
				cmdAvail = 8
			}
			lines = append(lines, fmt.Sprintf("  %s %s PID=%-6d RSS=%-4dMB %s",
				p.OK.Render("●"), PadPlain(pr.Kind, 12), pr.PID, pr.RSSKB/1024, p.Dim.Render(FitPlain(pr.Command, cmdAvail))))
		}
	}

	if len(m.snap.Sessions) > 0 {
		lines = append(lines, "", p.SectionHdr.Render("▸ 명명 세션 (Named Sessions)"))
		for _, s := range m.snap.Sessions {
			cwdAvail := w - 52
			if cwdAvail < 8 {
				cwdAvail = 8
			}
			lines = append(lines, fmt.Sprintf("  %s %s %s %s %s",
				p.Accent.Render("◆"),
				PadPlain(s.Name, 16),
				PadPlain(s.Agent, 8),
				PadPlain(s.Model, 14),
				p.Dim.Render(FitPlain(s.Cwd, cwdAvail)),
			))
		}
	}
	return lines
}

func (m Model) renderHelpOverlay(w, h int) string {
	p := m.pal
	help := []string{
		p.SectionHdr.Render("  DOK3 ORCHESTRATOR ECOSYSTEM TUI — 단축키 안내"),
		"",
		"  " + p.Label.Render("↑ / ↓  (또는 k / j)") + "   좌측 카드 이동 (우측 포커스 시 세션 1줄 스크롤)",
		"  " + p.Label.Render("← / →  (또는 h / l)") + "   좌측 생태계 ↔ 우측 세션 인스펙터 포커스 / 탭 전환",
		"  " + p.Label.Render("a                  ") + "   선택한 워커의 실제 에이전트 TTY 즉시 연결 (종료 시 TUI 복귀)",
		"  " + p.Label.Render("v                  ") + "   격리 세션 박스 상세 모드 토글 (Thinking / 툴 출력 전체 펼침)",
		"  " + p.Label.Render("F                  ") + "   라이브 세션 자동 팔로우(tail -f) ON/OFF 토글",
		"  " + p.Label.Render("1 ~ 5  /  Tab      ") + "   우측 탭 전환 (Live / Diff / LLM / Msg / Infra)",
		"  " + p.Label.Render("PgUp / PgDn (u / d)") + "   우측 인스펙터 페이지 단위 스크롤",
		"  " + p.Label.Render("Home / End  (g / G)") + "   맨 위 / 맨 아래로 이동 (Live에서 G는 팔로우 재개)",
		"  " + p.Label.Render("z  또는  Enter     ") + "   우측 격리 세션 인스펙터 전체화면 줌 토글",
		"  " + p.Label.Render("f                  ") + "   워커 필터 순환 (ACTIVE → WORKING → FAILED → ALL)",
		"  " + p.Label.Render("w                  ") + "   워크스페이스 범위 토글 (전체 ↔ 현재 워크스페이스)",
		"  " + p.Label.Render("x                  ") + "   실행 중인 선택 워커 태스크 취소 (확인 후 실행)",
		"  " + p.Label.Render("r                  ") + "   보드·세션·Diff·인프라 즉시 새로고침",
		"  " + p.Label.Render("t                  ") + "   Light / Dark TrueColor 테마 전환",
		"  " + p.Label.Render("?  /  Esc  /  q    ") + "   도움말 닫기 / 줌 해제 / 종료",
		"",
		"  " + p.Dim.Render("아무 키(? / Esc / Enter)를 누르면 돌아갑니다."),
	}
	return RenderBox("HELP", "dok3orchestrator tui", help, w, h, p.FocusBorder, p.SectionHdr, p.CardMeta)
}
