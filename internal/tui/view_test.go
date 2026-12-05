package tui

import (
	"strings"
	"testing"

	"github.com/Worrieddinosaur/fitgrab/internal/extractor"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func TestViewWorkspaceAndUltrawide(t *testing.T) {
	m := newModel("https://paste.fitgirl-repacks.site/?5e71ac5bf424ed61#4BFFDy4gguNsgepQkAqAgisQqJ2cBZcDUzQ8zWHqCwgF")
	m.browsers = []extractor.Browser{
		{Name: "Brave", Path: "/usr/bin/brave-browser"},
		{Name: "Google Chrome", Path: "/usr/bin/google-chrome"},
		{Name: "Chromium", Path: "/usr/bin/chromium"},
	}

	// Test ultrawide terminal (e.g. 160x32)
	m.width = 140
	m.height = 26
	m.input.Width = m.width - 10

	outInput := m.View()
	if gotH, gotW := lipgloss.Height(outInput), lipgloss.Width(outInput); gotH != m.height || gotW != m.width {
		t.Fatalf("input workspace dimensions = %dx%d, want %dx%d", gotW, gotH, m.width, m.height)
	}
	t.Logf("\n=== WORKSPACE INPUT (140x26) ===\n%s", ansi.Strip(outInput))

	// Populate parts and test select + live extraction states
	m.step = stepSelect
	m.outFile = "paste_5e71ac5b_links.txt"
	m.parts = []partItem{
		{filename: "setup_proper.exe", selected: true, state: itemDone},
		{filename: "GTAV_Legacy_--_fitgirl-repacks.site_--_.part001.rar", selected: true, state: itemActive},
		{filename: "GTAV_Legacy_--_fitgirl-repacks.site_--_.part002.rar", selected: true},
		{filename: "fg-optional-bonus-content.part1.rar", selected: false},
		{filename: "fg-selective-brazilian.bin", selected: true},
	}
	for i := 3; i <= 25; i++ {
		m.parts = append(m.parts, partItem{filename: "GTAV_Legacy.part00X.rar", selected: true})
	}
	m.recentLogs = []string{"✓ setup_proper.exe"}
	m.completedCount = 1
	m.totalToRun = 26

	outSelect := m.View()
	if gotH, gotW := lipgloss.Height(outSelect), lipgloss.Width(outSelect); gotH != m.height || gotW != m.width {
		t.Fatalf("select workspace dimensions = %dx%d, want %dx%d", gotW, gotH, m.width, m.height)
	}
	stripped := ansi.Strip(outSelect)
	if !strings.Contains(stripped, "[SETUP]") || !strings.Contains(stripped, "[OPCIONAL]") {
		t.Fatalf("missing badges:\n%s", stripped)
	}
	t.Logf("\n=== WORKSPACE SELECT (140x26) ===\n%s", stripped)

	// Test completion modal overlay
	m.step = stepConfirmOpen
	m.directLinks = []string{"https://dl.fuckingfast.co/dl/1"}
	m.savedPath = "/home/murilo/GolandProjects/fitgrab/paste_5e71ac5b_links.txt"
	outDone := m.View()
	if gotH := lipgloss.Height(outDone); gotH != m.height {
		t.Fatalf("modal overlay height = %d, want %d", gotH, m.height)
	}
	t.Logf("\n=== WORKSPACE MODAL (140x26) ===\n%s", ansi.Strip(outDone))
}
