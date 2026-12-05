package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type keyHint struct {
	key  string
	desc string
}

// fit truncates or right-pads s with spaces to exact visual width w.
func fit(s string, w int) string {
	if w <= 0 {
		return ""
	}
	sw := ansi.StringWidth(s)
	if sw > w {
		s = ansi.Truncate(s, w, "…")
		sw = ansi.StringWidth(s)
	}
	if sw < w {
		return s + strings.Repeat(" ", w-sw)
	}
	return s
}

func padLines(lines []string, targetHeight, targetWidth int) string {
	out := make([]string, targetHeight)
	for i := range targetHeight {
		if i < len(lines) {
			out[i] = fit(lines[i], targetWidth)
		} else {
			out[i] = strings.Repeat(" ", max(0, targetWidth))
		}
	}
	return strings.Join(out, "\n")
}

func (m model) View() string {
	w := max(60, m.width)
	h := max(14, m.height)

	header := m.renderHeader(w)
	inputBar := m.renderInputBar(w)
	workspace := m.renderWorkspace(w, h)
	footer := renderFooter(w, m.activeHints())

	screen := strings.Join([]string{header, inputBar, workspace, footer}, "\n")
	if m.step == stepConfirmOpen {
		bgLines := strings.Split(screen, "\n")
		return overlayModal(bgLines, m.renderDoneModal(w), w)
	}
	return screen
}

func (m model) renderHeader(width int) string {
	brand := brandBadgeStyle.Render("⚡ fitgrab")

	steps := []struct {
		label  string
		active bool
	}{
		{"1 Entrada", m.step == stepInput || m.step == stepFetching},
		{"2 Seleção", m.step == stepSelect},
		{"3 Extração", m.step == stepExtracting},
		{"4 Concluído", m.step == stepConfirmOpen},
	}

	var crumbParts []string
	sep := stepIdleStyle.Render(" › ")
	for _, s := range steps {
		if s.active {
			crumbParts = append(crumbParts, stepActiveStyle.Render(s.label))
		} else {
			crumbParts = append(crumbParts, stepIdleStyle.Render(s.label))
		}
	}
	crumbs := headerBarStyle.Render("  ") + strings.Join(crumbParts, sep)

	rightBadge := ""
	if len(m.browsers) > 0 {
		rightBadge = browserBadgeStyle.Render("🌐 " + m.selectedBrowser().Name)
	}

	left := brand + crumbs
	gap := width - lipgloss.Width(left) - lipgloss.Width(rightBadge)
	if gap < 1 {
		return ansi.Truncate(left, width, "…")
	}
	return left + headerBarStyle.Render(strings.Repeat(" ", gap)) + rightBadge
}

func (m model) renderInputBar(width int) string {
	style := panelInactiveStyle
	if m.step == stepInput || m.step == stepFetching {
		style = panelActiveStyle
	}
	innerW := max(10, width-4)
	var content string
	if m.step == stepFetching {
		content = fmt.Sprintf("%s %s  %s",
			m.spinner.View(),
			accentTitleStyle.Render(m.statusMsg),
			dimStyle.Render(m.input.Value()),
		)
	} else {
		content = m.input.View()
	}
	return style.Width(width - 2).Render(fit(content, innerW))
}

func (m model) renderWorkspace(width, height int) string {
	innerH := max(5, height-7)

	leftOuterW := (width * 62) / 100
	rightOuterW := width - leftOuterW - 1
	if rightOuterW < 28 {
		rightOuterW = 28
		leftOuterW = width - rightOuterW - 1
	}

	leftPanel := m.renderPartsPanel(leftOuterW, innerH)
	rightPanel := m.renderSidePanel(rightOuterW, innerH)

	gapCol := strings.TrimRight(strings.Repeat(" \n", innerH+2), "\n")
	return lipgloss.JoinHorizontal(lipgloss.Top, leftPanel, gapCol, rightPanel)
}

func (m model) renderPartsPanel(outerW, innerH int) string {
	innerW := max(16, outerW-4)
	style := panelInactiveStyle
	if m.step == stepSelect {
		style = panelActiveStyle
	}

	selCount, optCount := m.partCounts()
	titleLeft := sectionTitleStyle.Render("📦 Partes do Repack")
	if m.step == stepSelect {
		titleLeft = accentTitleStyle.Render("📦 Partes do Repack")
	}
	titleRight := dimStyle.Render("aguardando URL")
	if len(m.parts) > 0 {
		titleRight = fmt.Sprintf("%s / %s marcadas",
			okStyle.Render(fmt.Sprintf("%d", selCount)),
			sectionTitleStyle.Render(fmt.Sprintf("%d", len(m.parts))),
		)
		if optCount > 0 {
			titleRight += dimStyle.Render(fmt.Sprintf(" (%d opc.)", optCount))
		}
	}
	gap := max(1, innerW-lipgloss.Width(titleLeft)-lipgloss.Width(titleRight))
	headerLine := titleLeft + strings.Repeat(" ", gap) + titleRight
	dividerLine := dimStyle.Render(strings.Repeat("─", innerW))

	lines := make([]string, 0, innerH)
	lines = append(lines, headerLine, dividerLine)

	bodyH := innerH - 2
	switch {
	case m.step == stepFetching:
		lines = append(lines, renderCenteredBlock(bodyH, innerW, []string{
			m.spinner.View() + " " + accentTitleStyle.Render("Buscando e descriptografando links..."),
			"",
			subtitleStyle.Render("Aguarde enquanto os links do repack são processados."),
		})...)

	case len(m.parts) == 0:
		guide := []string{
			sectionTitleStyle.Render("Nenhuma parte carregada ainda"),
			"",
			subtitleStyle.Render("Cole qualquer uma das opções na barra acima e aperte Enter:"),
			dimStyle.Render("• Página de jogo   ") + subtitleStyle.Render("https://fitgirl-repacks.site/..."),
			dimStyle.Render("• Paste PrivateBin ") + subtitleStyle.Render("https://paste.fitgirl-repacks.site/?id#key"),
			dimStyle.Render("• Links ou HTML    ") + subtitleStyle.Render("https://fuckingfast.co/..."),
		}
		lines = append(lines, renderCenteredBlock(bodyH, innerW, guide)...)

	default:
		lines = append(lines, m.renderPartRows(innerW, bodyH)...)
	}

	return style.Width(outerW - 2).Render(padLines(lines, innerH, innerW))
}

func (m model) renderPartRows(innerW, vh int) []string {
	end := min(len(m.parts), m.scrollTop+vh)
	hasScroll := len(m.parts) > vh
	rowW := innerW
	if hasScroll {
		rowW -= 2
	}
	rowW = max(16, rowW)

	thumbStart, thumbEnd := scrollThumbBounds(m.scrollTop, vh, len(m.parts))
	digits := len(fmt.Sprintf("%d", len(m.parts)))

	rows := make([]string, 0, vh)
	for i := m.scrollTop; i < end; i++ {
		p := m.parts[i]
		isCur := i == m.cursor && (m.step == stepSelect || m.step == stepExtracting)

		num := fmt.Sprintf("%*d", digits, i+1)
		badgePlain, badgeStyled := classifyPartBadge(p.filename)
		statePlain, stateStyled := renderItemState(p, m.spinner.View())

		// Layout: cursor(2) + num(digits) + " " + state(3) + " " + filename + badge
		prefixLen := 2 + digits + 1 + 3 + 1
		maxNameW := max(8, rowW-prefixLen-len(badgePlain))
		truncName := ansi.Truncate(p.filename, maxNameW, "…")

		var line string
		if isCur {
			curGlyph := "❯ "
			rawLeft := fmt.Sprintf("%s%s %s %s", curGlyph, num, statePlain, truncName)
			midPad := max(0, rowW-ansi.StringWidth(rawLeft)-len(badgePlain))
			line = cursorRowStyle.Render(rawLeft + strings.Repeat(" ", midPad) + badgePlain)
		} else {
			nameStyled := dimStyle.Render(truncName)
			if p.selected {
				nameStyled = truncName
			}
			leftPart := fmt.Sprintf("  %s %s %s", dimStyle.Render(num), stateStyled, nameStyled)
			midPad := max(0, rowW-lipgloss.Width(leftPart)-lipgloss.Width(badgeStyled))
			line = leftPart + strings.Repeat(" ", midPad) + badgeStyled
		}

		if hasScroll {
			rel := i - m.scrollTop
			barCh := scrollTrackStyle.Render("│")
			if rel >= thumbStart && rel < thumbEnd {
				barCh = scrollThumbStyle.Render("┃")
			}
			line += " " + barCh
		}
		rows = append(rows, line)
	}
	return rows
}

func renderItemState(p partItem, spinView string) (plain, styled string) {
	switch p.state {
	case itemDone:
		return " ✔ ", okStyle.Render(" ✔ ")
	case itemFailed:
		return " ✗ ", errStyle.Render(" ✗ ")
	case itemActive:
		return " › ", accentTitleStyle.Render(" " + ansi.Truncate(spinView, 1, "") + " ")
	default:
		if p.selected {
			return "[✓]", checkedStyle.Render("[✓]")
		}
		return "[ ]", uncheckedStyle.Render("[ ]")
	}
}

func (m model) renderSidePanel(outerW, innerH int) string {
	innerW := max(16, outerW-4)
	style := panelInactiveStyle
	if m.step == stepExtracting {
		style = panelActiveStyle
	}

	selCount, optCount := m.partCounts()
	lines := make([]string, 0, innerH)

	title := sectionTitleStyle.Render("⚙ Sessão & Extração")
	if m.step == stepExtracting {
		title = accentTitleStyle.Render("⚙ Sessão & Extração")
	}
	lines = append(lines, title, dimStyle.Render(strings.Repeat("─", innerW)))

	// Browser pills
	lines = append(lines, subtitleStyle.Render("Navegador Chromium (Tab):"))
	if len(m.browsers) == 0 {
		lines = append(lines, errStyle.Render("✗ Nenhum navegador detectado"))
	} else {
		var pills []string
		for i, br := range m.browsers {
			if i == m.browserIdx%len(m.browsers) {
				pills = append(pills, pillActiveStyle.Render("● "+br.Name))
			} else {
				pills = append(pills, pillIdleStyle.Render("○ "+br.Name))
			}
		}
		lines = append(lines, ansi.Truncate(strings.Join(pills, " "), innerW, "…"))
	}

	outName := m.outFile
	if outName == "" {
		outName = "definido após a busca (.txt)"
	}
	lines = append(lines,
		"",
		subtitleStyle.Render("Modo:    ")+okStyle.Render("Invisível (headless)"),
		subtitleStyle.Render("Saída:   ")+sectionTitleStyle.Render(ansi.Truncate(outName, max(10, innerW-9), "…")),
		fmt.Sprintf("%s%d total • %d marcados • %d opc.",
			subtitleStyle.Render("Resumo:  "), len(m.parts), selCount, optCount),
	)

	if m.errMsg != "" {
		lines = append(lines, "", errStyle.Render("✗ "+ansi.Truncate(m.errMsg, max(10, innerW-2), "…")))
	}

	lines = append(lines, "", dimStyle.Render(strings.Repeat("─", innerW)))

	// Progress section
	statusLine := subtitleStyle.Render(ansi.Truncate(m.statusMsg, innerW, "…"))
	if strings.Contains(strings.ToLower(m.statusMsg), "cloudflare") {
		statusLine = warnStyle.Render(ansi.Truncate(m.statusMsg, innerW, "…"))
	} else if m.step == stepExtracting {
		statusLine = m.spinner.View() + " " + sectionTitleStyle.Render(ansi.Truncate(m.statusMsg, max(8, innerW-3), "…"))
	}
	lines = append(lines, statusLine)

	barTotal := m.totalToRun
	if barTotal == 0 {
		barTotal = selCount
	}
	barW := max(10, innerW-18)
	lines = append(lines, renderProgressBar(m.completedCount, barTotal, barW))

	lines = append(lines, "", sectionTitleStyle.Render("📋 Log de Atividade"), dimStyle.Render(strings.Repeat("─", innerW)))

	remaining := innerH - len(lines)
	if remaining > 0 {
		if len(m.recentLogs) == 0 {
			lines = append(lines, dimStyle.Render("Os links extraídos aparecerão aqui..."))
		} else {
			start := max(0, len(m.recentLogs)-remaining)
			for _, ln := range m.recentLogs[start:] {
				lines = append(lines, ansi.Truncate(ln, innerW, "…"))
			}
		}
	}

	return style.Width(outerW - 2).Render(padLines(lines, innerH, innerW))
}

func (m model) renderDoneModal(screenW int) string {
	modalW := min(74, max(44, screenW-12))
	innerW := modalW - 6

	var b strings.Builder
	b.WriteString(okStyle.Render(fmt.Sprintf("✓ Extração concluída! %d de %d links diretos salvos.", len(m.directLinks), m.totalToRun)) + "\n")
	if m.failedCount > 0 {
		b.WriteString(warnStyle.Render(fmt.Sprintf("⚠ %d parte(s) falharam durante a extração.", m.failedCount)) + "\n")
	}
	if m.errMsg != "" {
		b.WriteString(errStyle.Render("Aviso: "+ansi.Truncate(m.errMsg, innerW, "…")) + "\n")
	}

	b.WriteString("\n" + subtitleStyle.Render("Arquivo salvo em:") + "\n")
	b.WriteString(sectionTitleStyle.Render(ansi.Truncate(m.savedPath, innerW, "…")) + "\n\n")
	b.WriteString("Deseja abrir o arquivo agora no editor de texto padrão?\n\n")

	yesBtn := btnIdleStyle.Render("✓ Abrir arquivo (S)")
	noBtn := btnIdleStyle.Render("Sair (N)")
	if m.confirmYes {
		yesBtn = btnPrimaryStyle.Render("✓ Abrir arquivo (S)")
	} else {
		noBtn = btnSecondaryActiveStyle.Render("Sair (N)")
	}
	b.WriteString(yesBtn + "   " + noBtn)

	return modalBoxStyle.Width(modalW - 2).Render(b.String())
}

func overlayModal(bg []string, fg string, width int) string {
	fgLines := strings.Split(fg, "\n")
	fgW := 0
	for _, l := range fgLines {
		fgW = max(fgW, ansi.StringWidth(l))
	}
	x := max(0, (width-fgW)/2)
	y := max(0, (len(bg)-len(fgLines))/2)

	out := make([]string, len(bg))
	for i, l := range bg {
		plain := ansi.Strip(l)
		j := i - y
		if j < 0 || j >= len(fgLines) {
			out[i] = overlayBgStyle.Render(fit(plain, width))
			continue
		}
		left := fit(ansi.Truncate(plain, x, ""), x)
		right := ""
		if x+fgW < width {
			right = fit(ansi.TruncateLeft(plain, x+fgW, ""), width-(x+fgW))
		}
		out[i] = overlayBgStyle.Render(left) + fit(fgLines[j], fgW) + overlayBgStyle.Render(right)
	}
	return strings.Join(out, "\n")
}

func renderCenteredBlock(height, width int, block []string) []string {
	out := make([]string, height)
	top := max(0, (height-len(block))/2)
	for i := range height {
		idx := i - top
		if idx >= 0 && idx < len(block) {
			line := block[idx]
			lw := ansi.StringWidth(line)
			if lw >= width {
				out[i] = ansi.Truncate(line, width, "…")
			} else {
				leftPad := (width - lw) / 2
				out[i] = strings.Repeat(" ", leftPad) + line
			}
		}
	}
	return out
}

func (m model) partCounts() (selected, optional int) {
	for _, p := range m.parts {
		if p.selected {
			selected++
		}
		lower := strings.ToLower(p.filename)
		if strings.Contains(lower, "optional") || strings.Contains(lower, "selective") {
			optional++
		}
	}
	return selected, optional
}

func classifyPartBadge(filename string) (plain, styled string) {
	lower := strings.ToLower(filename)
	switch {
	case strings.HasPrefix(lower, "setup") && strings.HasSuffix(lower, ".exe"):
		return " [SETUP]", " " + tagSetupStyle.Render("[SETUP]")
	case strings.Contains(lower, "optional") || strings.Contains(lower, "selective"):
		return " [OPCIONAL]", " " + tagOptStyle.Render("[OPCIONAL]")
	default:
		return "", ""
	}
}

func scrollThumbBounds(scrollTop, vh, total int) (start, end int) {
	if total <= vh || vh <= 0 {
		return 0, vh
	}
	size := max(1, (vh*vh)/total)
	maxScroll := total - vh
	pos := (scrollTop * (vh - size)) / maxScroll
	return pos, pos + size
}

func (m model) activeHints() []keyHint {
	switch m.step {
	case stepInput:
		hints := []keyHint{
			{"↵", "buscar links"},
			{"tab", "navegador"},
		}
		if len(m.parts) > 0 {
			hints = append(hints, keyHint{"esc", "voltar à lista"})
		} else {
			hints = append(hints, keyHint{"esc", "sair"})
		}
		return hints
	case stepFetching:
		return []keyHint{
			{"esc", "cancelar busca"},
			{"ctrl+c", "sair"},
		}
	case stepSelect:
		return []keyHint{
			{"␣", "marcar"},
			{"⇧↑↓", "bloco"},
			{"a/n", "todos/nenhum"},
			{"u", "editar URL"},
			{"tab", "navegador"},
			{"↵", "extrair"},
			{"q", "sair"},
		}
	case stepExtracting:
		return []keyHint{
			{"esc", "cancelar (salva extraídos)"},
			{"ctrl+c", "sair"},
		}
	case stepConfirmOpen:
		return []keyHint{
			{"←/→", "alternar"},
			{"↵", "confirmar"},
			{"s", "abrir agora"},
			{"n", "fechar"},
		}
	}
	return nil
}

func renderFooter(width int, hints []keyHint) string {
	var parts []string
	sep := keySepStyle.Render(" • ")
	for _, h := range hints {
		parts = append(parts, keyStyle.Render(h.key)+keyDescStyle.Render(" "+h.desc))
	}
	content := strings.Join(parts, sep)
	inner := ansi.Truncate(content, max(10, width-2), "…")
	pad := width - lipgloss.Width(inner) - 2
	if pad > 0 {
		inner += keyDescStyle.Render(strings.Repeat(" ", pad))
	}
	return footerBarStyle.Render(inner)
}

func renderProgressBar(done, total, width int) string {
	if total <= 0 {
		bar := uncheckedStyle.Render(strings.Repeat("─", width))
		return fmt.Sprintf("%s    0%% (0/0)", bar)
	}
	pct := min(1.0, float64(done)/float64(total))
	filled := int(pct * float64(width))
	bar := okStyle.Render(strings.Repeat("━", filled)) + uncheckedStyle.Render(strings.Repeat("─", width-filled))
	return fmt.Sprintf("%s %3.0f%% (%d/%d)", bar, pct*100, done, total)
}
