package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func TestFitPlainAndDisplayWidthCJK(t *testing.T) {
	cases := []struct {
		text string
		max  int
	}{
		{"한글과 English 혼합 텍스트 테스트", 12},
		{"● ⠋ 작업 진행 중 · 모델 상태 확인", 18},
		{"🚀 이모지 + 한글 + ASCII 12345", 14},
		{"짧음", 20},
		{"한글", 1},
		{"가나다라마바사", 5},
	}
	for _, tc := range cases {
		got := FitPlain(tc.text, tc.max)
		w := DisplayWidth(got)
		if w > tc.max {
			t.Errorf("FitPlain(%q, %d) = %q has DisplayWidth=%d > %d", tc.text, tc.max, got, w, tc.max)
		}
	}
}

func TestFitStyledStripsOSCAndPreservesExactWidth(t *testing.T) {
	// Include OSC hyperlink + CSI color + Korean + ASCII
	raw := "\x1b]8;;https://example.com\x07\x1b[32m한글링크텍스트와긴문자열\x1b[0m\x1b]8;;\x07"
	got := FitStyled(raw, 14)
	if w := DisplayWidth(got); w != 14 {
		t.Fatalf("FitStyled OSC+CSI width = %d, want 14 (got=%q)", w, got)
	}
}

func TestRenderBoxExactGeometryWithKoreanAndLongBadge(t *testing.T) {
	pal := NewPalette(false)
	lines := []string{
		pal.SubLabel.Render("▸ ") + pal.SubText.Render("아주 긴 한글 작업 목표가 들어가도 오른쪽 박스 선이 절대 깨지지 않아야 합니다"),
		pal.ActLabel.Render("↳ ") + pal.ActText.Render("⚙ read internal/tui/view.go · 한글파일경로/테스트.go"),
		pal.SelectedRow.Render(PadPlain("▸ ⠋ worker-a [한글세션이름] 1.2k·3m10s WORKING", 46)),
	}
	for _, width := range []int{24, 42, 50, 74} {
		box := RenderBox("WORKERS", "[FAILED] 12-18/40 · 3 run · 2 ok · 5 err", lines, width, 7, pal.WorkerBorder, pal.WorkerTitle, pal.CardMeta)
		rows := strings.Split(box, "\n")
		if len(rows) != 7 {
			t.Fatalf("width=%d: expected 7 rows, got %d", width, len(rows))
		}
		for i, r := range rows {
			if gotW := DisplayWidth(r); gotW != width {
				t.Errorf("width=%d row %d: DisplayWidth=%d, want %d\nline=%q", width, i, gotW, width, r)
			}
		}
		topPlain := ansi.Strip(rows[0])
		if !strings.HasPrefix(topPlain, "╭─") || !strings.HasSuffix(topPlain, "─╮") {
			t.Errorf("width=%d: top border corners broken: %q", width, topPlain)
		}
	}
}

func TestJoinColumnsExactWidth(t *testing.T) {
	pal := NewPalette(true)
	left := RenderBox("ORCHESTRATOR", "leader · term 3", []string{"한글 내용 1", "한글 내용 2"}, 40, 6, pal.OrchBorder, pal.OrchTitle, pal.CardMeta)
	right := RenderBox("INSPECTOR", "L 1-4/4", []string{"우측 격리 세션 박스", lipgloss.NewStyle().Bold(true).Render("컬러 한글 텍스트")}, 52, 6, pal.RightBorder, pal.SectionHdr, pal.CardMeta)
	joined := JoinColumns(left, right, 40, 52, 1)
	for i, line := range strings.Split(joined, "\n") {
		if gotW := DisplayWidth(line); gotW != 93 {
			t.Errorf("joined row %d: DisplayWidth=%d, want 93", i, gotW)
		}
	}
}
