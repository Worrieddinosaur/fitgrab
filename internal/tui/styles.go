// Package tui implements the interactive Bubble Tea terminal interface.
package tui

import "github.com/charmbracelet/lipgloss"

var (
	colorBrand   = lipgloss.Color("#DB2777")
	colorPrimary = lipgloss.Color("#38BDF8")
	colorSuccess = lipgloss.Color("#22C55E")
	colorWarning = lipgloss.Color("#F59E0B")
	colorError   = lipgloss.Color("#EF4444")
	colorKey     = lipgloss.Color("#FFA62B")

	colorFg      = lipgloss.AdaptiveColor{Light: "#18181B", Dark: "#F4F4F5"}
	colorMuted   = lipgloss.AdaptiveColor{Light: "#71717A", Dark: "#A1A1AA"}
	colorDim     = lipgloss.AdaptiveColor{Light: "#A1A1AA", Dark: "#52525B"}
	colorSurface = lipgloss.AdaptiveColor{Light: "#E4E4E7", Dark: "#27272A"}
	colorRowCur  = lipgloss.AdaptiveColor{Light: "#DBEAFE", Dark: "#1E293B"}
	colorBorder  = lipgloss.AdaptiveColor{Light: "#CBD5E1", Dark: "#3F3F46"}

	headerBarStyle = lipgloss.NewStyle().
			Background(colorSurface).
			Foreground(colorFg)

	brandBadgeStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#FFFFFF")).
			Background(colorBrand).
			Padding(0, 1)

	stepActiveStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorPrimary).
			Background(colorSurface)

	stepIdleStyle = lipgloss.NewStyle().
			Foreground(colorDim).
			Background(colorSurface)

	browserBadgeStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("#0F172A")).
				Background(colorPrimary).
				Padding(0, 1)

	panelActiveStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(colorPrimary).
				Padding(0, 1)

	panelInactiveStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(colorBorder).
				Padding(0, 1)

	modalBoxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorSuccess).
			Padding(1, 2)

	sectionTitleStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(colorFg)

	accentTitleStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(colorPrimary)

	subtitleStyle = lipgloss.NewStyle().
			Foreground(colorMuted)

	dimStyle = lipgloss.NewStyle().
			Foreground(colorDim)

	overlayBgStyle = lipgloss.NewStyle().
			Foreground(colorDim).
			Faint(true)

	pillActiveStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#0F172A")).
			Background(colorPrimary).
			Padding(0, 1)

	pillIdleStyle = lipgloss.NewStyle().
			Foreground(colorMuted).
			Background(colorSurface).
			Padding(0, 1)

	cursorRowStyle = lipgloss.NewStyle().
			Background(colorRowCur).
			Foreground(colorFg).
			Bold(true)

	checkedStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorSuccess)

	uncheckedStyle = lipgloss.NewStyle().
			Foreground(colorDim)

	tagSetupStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorPrimary)

	tagOptStyle = lipgloss.NewStyle().
			Foreground(colorWarning)

	scrollThumbStyle = lipgloss.NewStyle().
				Foreground(colorPrimary)

	scrollTrackStyle = lipgloss.NewStyle().
				Foreground(colorDim)

	okStyle = lipgloss.NewStyle().
		Bold(true).
		Foreground(colorSuccess)

	warnStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorWarning)

	errStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorError)

	btnPrimaryStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#052E16")).
			Background(colorSuccess).
			Padding(0, 2)

	btnSecondaryActiveStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("#0F172A")).
				Background(colorPrimary).
				Padding(0, 2)

	btnIdleStyle = lipgloss.NewStyle().
			Foreground(colorMuted).
			Background(colorSurface).
			Padding(0, 2)

	footerBarStyle = lipgloss.NewStyle().
			Background(colorSurface).
			Foreground(colorMuted).
			Padding(0, 1)

	keyStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorKey).
			Background(colorSurface)

	keyDescStyle = lipgloss.NewStyle().
			Foreground(colorMuted).
			Background(colorSurface)

	keySepStyle = lipgloss.NewStyle().
			Foreground(colorDim).
			Background(colorSurface)
)
