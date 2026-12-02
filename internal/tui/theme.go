package tui

import "github.com/charmbracelet/lipgloss"

// Palette holds all styles for Light and Dark terminal themes.
// Light mode is default for crisp contrast on light terminal backgrounds; press `t` to toggle.
type Palette struct {
	Dark bool

	HeaderBrand lipgloss.Style
	HeaderBar   lipgloss.Style
	FooterBar   lipgloss.Style
	FooterKey   lipgloss.Style

	OrchBorder    lipgloss.Style
	OrchTitle     lipgloss.Style
	WorkerBorder  lipgloss.Style
	WorkerTitle   lipgloss.Style
	AuxBorder     lipgloss.Style
	AuxTitle      lipgloss.Style
	RightBorder   lipgloss.Style
	SessionBorder lipgloss.Style
	SessionTitle  lipgloss.Style
	FocusBorder   lipgloss.Style
	DimBorder     lipgloss.Style

	SelectedRow lipgloss.Style
	CardTitle   lipgloss.Style
	CardMeta    lipgloss.Style
	SubLabel    lipgloss.Style
	SubText     lipgloss.Style
	ActLabel    lipgloss.Style
	ActText     lipgloss.Style

	TabActive lipgloss.Style
	TabIdle   lipgloss.Style

	SectionHdr lipgloss.Style
	Label      lipgloss.Style
	Dim        lipgloss.Style
	Accent     lipgloss.Style
	OK         lipgloss.Style
	Warn       lipgloss.Style
	Err        lipgloss.Style
	Metric     lipgloss.Style
	ConfirmBar lipgloss.Style

	// Live Session transcript styles
	SessUser     lipgloss.Style
	SessThinking lipgloss.Style
	SessTool     lipgloss.Style
	SessToolArg  lipgloss.Style
	SessToolOut  lipgloss.Style
	SessAssist   lipgloss.Style
	SessText     lipgloss.Style

	// Diff & Msg syntax
	DiffAdd   lipgloss.Style
	DiffDel   lipgloss.Style
	DiffHunk  lipgloss.Style
	DiffMeta  lipgloss.Style
	MsgFrom   lipgloss.Style
	MsgIntent lipgloss.Style
	JSONVal   lipgloss.Style

	// Animated status dots
	DotWorking lipgloss.Style
	DotQueued  lipgloss.Style
	DotDone    lipgloss.Style
	DotFailed  lipgloss.Style
	DotIdle    lipgloss.Style
	DotHealthy lipgloss.Style
	DotOffline lipgloss.Style
}

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
var queuedFrames = []string{"◌", "◎", "○", "◎"}

func NewPalette(dark bool) Palette {
	if dark {
		return darkPalette()
	}
	return lightPalette()
}

func lightPalette() Palette {
	return Palette{
		Dark: false,

		HeaderBrand: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FFFFFF")).Background(lipgloss.Color("#1D4ED8")).Padding(0, 1),
		HeaderBar:   lipgloss.NewStyle().Foreground(lipgloss.Color("#1F2937")),
		FooterBar:   lipgloss.NewStyle().Foreground(lipgloss.Color("#4B5563")),
		FooterKey:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#1D4ED8")),

		OrchBorder:    lipgloss.NewStyle().Foreground(lipgloss.Color("#2563EB")),
		OrchTitle:     lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#1D4ED8")),
		WorkerBorder:  lipgloss.NewStyle().Foreground(lipgloss.Color("#0D9488")),
		WorkerTitle:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#0F766E")),
		AuxBorder:     lipgloss.NewStyle().Foreground(lipgloss.Color("#7C3AED")),
		AuxTitle:      lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#6D28D9")),
		RightBorder:   lipgloss.NewStyle().Foreground(lipgloss.Color("#6B7280")),
		SessionBorder: lipgloss.NewStyle().Foreground(lipgloss.Color("#0284C7")),
		SessionTitle:  lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#0369A1")),
		FocusBorder:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#1D4ED8")),
		DimBorder:     lipgloss.NewStyle().Foreground(lipgloss.Color("#9CA3AF")),

		SelectedRow: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FFFFFF")).Background(lipgloss.Color("#2563EB")),
		CardTitle:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#111827")),
		CardMeta:    lipgloss.NewStyle().Foreground(lipgloss.Color("#6B7280")),
		SubLabel:    lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#1D4ED8")),
		SubText:     lipgloss.NewStyle().Foreground(lipgloss.Color("#1F2937")),
		ActLabel:    lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#0F766E")),
		ActText:     lipgloss.NewStyle().Foreground(lipgloss.Color("#374151")),

		TabActive: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FFFFFF")).Background(lipgloss.Color("#1D4ED8")).Padding(0, 1),
		TabIdle:   lipgloss.NewStyle().Foreground(lipgloss.Color("#4B5563")).Padding(0, 1),

		SectionHdr: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#1E3A8A")),
		Label:      lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#374151")),
		Dim:        lipgloss.NewStyle().Foreground(lipgloss.Color("#6B7280")),
		Accent:     lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#2563EB")),
		OK:         lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#15803D")),
		Warn:       lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#B45309")),
		Err:        lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#DC2626")),
		Metric:     lipgloss.NewStyle().Foreground(lipgloss.Color("#6D28D9")),
		ConfirmBar: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FFFFFF")).Background(lipgloss.Color("#DC2626")).Padding(0, 1),

		SessUser:     lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#1D4ED8")),
		SessThinking: lipgloss.NewStyle().Italic(true).Foreground(lipgloss.Color("#6B7280")),
		SessTool:     lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#0F766E")),
		SessToolArg:  lipgloss.NewStyle().Foreground(lipgloss.Color("#0369A1")),
		SessToolOut:  lipgloss.NewStyle().Foreground(lipgloss.Color("#6B7280")),
		SessAssist:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#6D28D9")),
		SessText:     lipgloss.NewStyle().Foreground(lipgloss.Color("#111827")),

		DiffAdd:   lipgloss.NewStyle().Foreground(lipgloss.Color("#15803D")),
		DiffDel:   lipgloss.NewStyle().Foreground(lipgloss.Color("#DC2626")),
		DiffHunk:  lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#1D4ED8")),
		DiffMeta:  lipgloss.NewStyle().Foreground(lipgloss.Color("#6B7280")),
		MsgFrom:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#0F766E")),
		MsgIntent: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#7C3AED")),
		JSONVal:   lipgloss.NewStyle().Foreground(lipgloss.Color("#111827")),

		DotWorking: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#15803D")),
		DotQueued:  lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#D97706")),
		DotDone:    lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#0F766E")),
		DotFailed:  lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#DC2626")),
		DotIdle:    lipgloss.NewStyle().Foreground(lipgloss.Color("#9CA3AF")),
		DotHealthy: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#16A34A")),
		DotOffline: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#DC2626")),
	}
}

func darkPalette() Palette {
	return Palette{
		Dark: true,

		HeaderBrand: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#0F172A")).Background(lipgloss.Color("#38BDF8")).Padding(0, 1),
		HeaderBar:   lipgloss.NewStyle().Foreground(lipgloss.Color("#E2E8F0")),
		FooterBar:   lipgloss.NewStyle().Foreground(lipgloss.Color("#94A3B8")),
		FooterKey:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#38BDF8")),

		OrchBorder:    lipgloss.NewStyle().Foreground(lipgloss.Color("#38BDF8")),
		OrchTitle:     lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#7DD3FC")),
		WorkerBorder:  lipgloss.NewStyle().Foreground(lipgloss.Color("#2DD4BF")),
		WorkerTitle:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#5EEAD4")),
		AuxBorder:     lipgloss.NewStyle().Foreground(lipgloss.Color("#A78BFA")),
		AuxTitle:      lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#C4B5FD")),
		RightBorder:   lipgloss.NewStyle().Foreground(lipgloss.Color("#64748B")),
		SessionBorder: lipgloss.NewStyle().Foreground(lipgloss.Color("#38BDF8")),
		SessionTitle:  lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#7DD3FC")),
		FocusBorder:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#38BDF8")),
		DimBorder:     lipgloss.NewStyle().Foreground(lipgloss.Color("#475569")),

		SelectedRow: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#0F172A")).Background(lipgloss.Color("#38BDF8")),
		CardTitle:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#F8FAFC")),
		CardMeta:    lipgloss.NewStyle().Foreground(lipgloss.Color("#94A3B8")),
		SubLabel:    lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#7DD3FC")),
		SubText:     lipgloss.NewStyle().Foreground(lipgloss.Color("#E2E8F0")),
		ActLabel:    lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#5EEAD4")),
		ActText:     lipgloss.NewStyle().Foreground(lipgloss.Color("#CBD5E1")),

		TabActive: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#0F172A")).Background(lipgloss.Color("#38BDF8")).Padding(0, 1),
		TabIdle:   lipgloss.NewStyle().Foreground(lipgloss.Color("#94A3B8")).Padding(0, 1),

		SectionHdr: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#7DD3FC")),
		Label:      lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#CBD5E1")),
		Dim:        lipgloss.NewStyle().Foreground(lipgloss.Color("#94A3B8")),
		Accent:     lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#38BDF8")),
		OK:         lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#4ADE80")),
		Warn:       lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FBBF24")),
		Err:        lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#F87171")),
		Metric:     lipgloss.NewStyle().Foreground(lipgloss.Color("#C4B5FD")),
		ConfirmBar: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FFFFFF")).Background(lipgloss.Color("#DC2626")).Padding(0, 1),

		SessUser:     lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#7DD3FC")),
		SessThinking: lipgloss.NewStyle().Italic(true).Foreground(lipgloss.Color("#94A3B8")),
		SessTool:     lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#5EEAD4")),
		SessToolArg:  lipgloss.NewStyle().Foreground(lipgloss.Color("#38BDF8")),
		SessToolOut:  lipgloss.NewStyle().Foreground(lipgloss.Color("#94A3B8")),
		SessAssist:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#C4B5FD")),
		SessText:     lipgloss.NewStyle().Foreground(lipgloss.Color("#F1F5F9")),

		DiffAdd:   lipgloss.NewStyle().Foreground(lipgloss.Color("#4ADE80")),
		DiffDel:   lipgloss.NewStyle().Foreground(lipgloss.Color("#F87171")),
		DiffHunk:  lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#38BDF8")),
		DiffMeta:  lipgloss.NewStyle().Foreground(lipgloss.Color("#94A3B8")),
		MsgFrom:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#5EEAD4")),
		MsgIntent: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#C4B5FD")),
		JSONVal:   lipgloss.NewStyle().Foreground(lipgloss.Color("#F1F5F9")),

		DotWorking: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#4ADE80")),
		DotQueued:  lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FBBF24")),
		DotDone:    lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#2DD4BF")),
		DotFailed:  lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#F87171")),
		DotIdle:    lipgloss.NewStyle().Foreground(lipgloss.Color("#64748B")),
		DotHealthy: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#4ADE80")),
		DotOffline: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#F87171")),
	}
}

// StateDot renders an animated or static status indicator of exact display width 1.
func (p Palette) StateDot(st AgentState, tick int) string {
	switch st {
	case StateWorking:
		return p.DotWorking.Render(spinnerFrames[tick%len(spinnerFrames)])
	case StateQueued:
		return p.DotQueued.Render(queuedFrames[tick%len(queuedFrames)])
	case StateDone:
		return p.DotDone.Render("✓")
	case StateFailed:
		return p.DotFailed.Render("✗")
	case StateHealthy:
		return p.DotHealthy.Render("●")
	case StateOffline:
		return p.DotOffline.Render("●")
	default:
		return p.DotIdle.Render("○")
	}
}

func (p Palette) StateText(st AgentState) string {
	switch st {
	case StateWorking:
		return p.OK.Render("WORKING")
	case StateQueued:
		return p.Warn.Render("QUEUED")
	case StateDone:
		return p.Accent.Render("DONE")
	case StateFailed:
		return p.Err.Render("FAILED")
	case StateHealthy:
		return p.OK.Render("ONLINE")
	case StateOffline:
		return p.Err.Render("OFFLINE")
	default:
		return p.Dim.Render("IDLE")
	}
}
