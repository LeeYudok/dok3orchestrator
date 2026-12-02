package tui

import (
	"os"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/mattn/go-runewidth"
)

func init() {
	// Default ambiguous Unicode symbols (box-drawing, dots ●◎◉○✓✗⠋, ellipsis …) to width 1,
	// matching macOS/xterm.js/Ghostty while keeping Hangul/CJK at width 2.
	// Terminals that render East Asian Ambiguous glyphs as width 2 can opt in via env var.
	if os.Getenv("DOK3_TUI_EAST_ASIAN_WIDTH") == "1" {
		runewidth.DefaultCondition.EastAsianWidth = true
	} else {
		runewidth.DefaultCondition.EastAsianWidth = false
	}
}

// DisplayWidth returns the exact terminal cell width of s (ANSI escape codes stripped).
func DisplayWidth(s string) int {
	return runewidth.StringWidth(ansi.Strip(s))
}

// SanitizeOneLine collapses CR/LF/tabs and repeated whitespace into a single clean line.
func SanitizeOneLine(s string) string {
	s = ansi.Strip(s)
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\t", " ")
	return strings.TrimSpace(strings.Join(strings.Fields(s), " "))
}

// FitPlain truncates plain (non-ANSI) text to at most maxCols display columns,
// preserving UTF-8 rune boundaries and CJK double-width accuracy.
func FitPlain(s string, maxCols int) string {
	if maxCols <= 0 {
		return ""
	}
	s = SanitizeOneLine(s)
	if runewidth.StringWidth(s) <= maxCols {
		return s
	}
	if maxCols == 1 {
		return "…"
	}
	limit := maxCols - 1 // reserve 1 cell for "…"
	var b strings.Builder
	w := 0
	for _, r := range s {
		rw := runeCellWidth(r)
		if w+rw > limit {
			break
		}
		b.WriteRune(r)
		w += rw
	}
	b.WriteRune('…')
	return b.String()
}

// PadPlain fits plain text into exact width cols (truncating if wider, right-padding spaces if narrower).
func PadPlain(s string, width int) string {
	if width <= 0 {
		return ""
	}
	fitted := FitPlain(s, width)
	pad := width - runewidth.StringWidth(fitted)
	if pad > 0 {
		return fitted + strings.Repeat(" ", pad)
	}
	return fitted
}

// FitStyled fits a possibly ANSI-styled single line to exact target width columns,
// never breaking UTF-8 or leaking ANSI color into surrounding box borders.
func FitStyled(s string, width int) string {
	if width <= 0 {
		return ""
	}
	s = strings.ReplaceAll(s, "\r", "")
	if idx := strings.IndexByte(s, '\n'); idx >= 0 {
		s = s[:idx]
	}
	curW := DisplayWidth(s)
	if curW > width {
		s = truncateANSIByWidth(s, width)
		curW = DisplayWidth(s)
	}
	if curW < width {
		s += strings.Repeat(" ", width-curW)
	}
	return s
}

// skipANSISequence advances past CSI (ESC [ ...), OSC (ESC ] ... BEL/ST),
// DCS/APC/PM/SOS (ESC P/^/_/X ... ST), or 2-byte ESC sequences.
func skipANSISequence(s string, i int) int {
	n := len(s)
	if i+1 >= n {
		return n
	}
	switch s[i+1] {
	case '[': // CSI
		j := i + 2
		for j < n && !(s[j] >= 0x40 && s[j] <= 0x7e) {
			j++
		}
		if j < n {
			j++
		}
		return j
	case ']', 'P', '^', '_', 'X': // OSC / DCS / PM / APC / SOS terminated by BEL or ST (ESC \)
		j := i + 2
		for j < n {
			if s[j] == 0x07 {
				return j + 1
			}
			if s[j] == '\x1b' && j+1 < n && s[j+1] == '\\' {
				return j + 2
			}
			j++
		}
		return n
	default: // 2-byte ESC sequence
		return i + 2
	}
}

// truncateANSIByWidth truncates an ANSI-styled string to maxCols display cells using
// our runewidth measurement while preserving CSI/OSC escape sequences cleanly.
func truncateANSIByWidth(s string, maxCols int) string {
	if maxCols <= 0 {
		return ""
	}
	if DisplayWidth(s) <= maxCols {
		return s
	}
	if maxCols == 1 {
		return "…"
	}
	limit := maxCols - 1
	var out strings.Builder
	w := 0
	hasANSI := false
	for i := 0; i < len(s); {
		if s[i] == '\x1b' {
			next := skipANSISequence(s, i)
			// Preserve CSI SGR sequences; strip OSC/control sequences on truncation
			if i+1 < len(s) && s[i+1] == '[' {
				out.WriteString(s[i:next])
				hasANSI = true
			}
			i = next
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		rw := runeCellWidth(r)
		if w+rw > limit {
			break
		}
		out.WriteRune(r)
		w += rw
		i += size
	}
	out.WriteRune('…')
	if hasANSI {
		out.WriteString("\x1b[0m")
	}
	return out.String()
}

// WrapPlain wraps plain text into lines each <= width display columns (CJK-accurate).
func WrapPlain(s string, width int) []string {
	if width < 4 {
		width = 4
	}
	s = ansi.Strip(s)
	rawLines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(rawLines))
	for _, line := range rawLines {
		line = strings.ReplaceAll(line, "\t", "  ")
		if runewidth.StringWidth(line) <= width {
			out = append(out, line)
			continue
		}
		var cur strings.Builder
		curW := 0
		for _, r := range line {
			rw := runeCellWidth(r)
			if curW+rw > width && curW > 0 {
				out = append(out, cur.String())
				cur.Reset()
				curW = 0
			}
			cur.WriteRune(r)
			curW += rw
		}
		if cur.Len() > 0 {
			out = append(out, cur.String())
		}
	}
	if len(out) == 0 {
		out = append(out, "")
	}
	return out
}

func runeCellWidth(r rune) int {
	if r < 0x20 || r == 0x7f {
		return 0
	}
	w := runewidth.RuneWidth(r)
	if w < 0 {
		return 0
	}
	return w
}

// RenderBox draws a razor-aligned rounded border box with exact outer width & height.
// Every inner line is strictly clamped to (width-4) display cells so Korean/emoji/ANSI
// can NEVER shift or break the right border, and top corners are always preserved.
func RenderBox(title, rightBadge string, bodyLines []string, width, height int, borderStyle, titleStyle, badgeStyle lipgloss.Style) string {
	if width < 8 {
		width = 8
	}
	if height < 3 {
		height = 3
	}
	innerW := width - 4 // "│ " + content + " │"
	innerH := height - 2

	// Reserve 4 columns for "╭─" + "─╮"
	availTop := width - 4
	titleStr := ""
	titleW := 0
	badgeStr := ""
	badgeW := 0

	cleanTitle := SanitizeOneLine(title)
	cleanBadge := SanitizeOneLine(rightBadge)

	if cleanTitle != "" && availTop >= 4 {
		maxTitle := availTop - 2
		if cleanBadge != "" && availTop >= 12 {
			// Reserve up to 45% for rightBadge if space allows
			reserveBadge := DisplayWidth(cleanBadge) + 3
			if reserveBadge > availTop/2 {
				reserveBadge = availTop / 2
			}
			if availTop-2-reserveBadge >= 4 {
				maxTitle = availTop - 2 - reserveBadge
			}
		}
		fitT := FitPlain(cleanTitle, maxTitle)
		titleStr = " " + titleStyle.Render(fitT) + " "
		titleW = DisplayWidth(fitT) + 2
	}

	remTop := availTop - titleW
	if cleanBadge != "" && remTop >= 6 {
		fitB := FitPlain(cleanBadge, remTop-3) // leave at least 1 "─" + 2 spaces
		if fitB != "" {
			badgeStr = " " + badgeStyle.Render(fitB) + " "
			badgeW = DisplayWidth(fitB) + 2
		}
	}

	fillW := availTop - titleW - badgeW
	if fillW < 0 {
		fillW = 0
	}
	topLine := borderStyle.Render("╭─") +
		titleStr +
		borderStyle.Render(strings.Repeat("─", fillW)) +
		badgeStr +
		borderStyle.Render("─╮")

	leftEdge := borderStyle.Render("│") + " "
	rightEdge := " " + borderStyle.Render("│")

	rows := make([]string, 0, height)
	rows = append(rows, topLine)
	for i := 0; i < innerH; i++ {
		line := ""
		if i < len(bodyLines) {
			line = bodyLines[i]
		}
		rows = append(rows, leftEdge+FitStyled(line, innerW)+rightEdge)
	}
	bottomLine := borderStyle.Render("╰" + strings.Repeat("─", width-2) + "╯")
	rows = append(rows, bottomLine)
	return strings.Join(rows, "\n")
}

// JoinColumns joins two multi-line blocks side by side with an exact gap,
// guaranteeing every output line has exact display width leftW + gap + rightW.
func JoinColumns(leftBlock, rightBlock string, leftW, rightW, gap int) string {
	lLines := strings.Split(leftBlock, "\n")
	rLines := strings.Split(rightBlock, "\n")
	h := len(lLines)
	if len(rLines) > h {
		h = len(rLines)
	}
	spacer := strings.Repeat(" ", gap)
	out := make([]string, h)
	for i := 0; i < h; i++ {
		l := ""
		if i < len(lLines) {
			l = lLines[i]
		}
		r := ""
		if i < len(rLines) {
			r = rLines[i]
		}
		out[i] = FitStyled(l, leftW) + spacer + FitStyled(r, rightW)
	}
	return strings.Join(out, "\n")
}
