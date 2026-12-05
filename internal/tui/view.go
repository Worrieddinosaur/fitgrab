package tui

import (
	"fmt"
	"strings"
)

func (m model) View() string {
	var b strings.Builder

	b.WriteString(titleStyle.Render("⚡ fitgrab — FitGirl Link Extractor"))
	b.WriteString("\n\n")

	switch m.step {
	case stepInput:
		b.WriteString("Cole a URL do jogo da FitGirl, URL do paste PrivateBin ou links fuckingfast.co:\n\n")
		b.WriteString(boxStyle.Render(m.input.View()))
		b.WriteString("\n\n")

		browserLabel := "Nenhum Chromium detectado"
		if len(m.browsers) > 0 {
			sel := m.selectedBrowser()
			browserLabel = sel.Name + " (" + sel.Path + ")"
		}
		fmt.Fprintf(&b, "Navegador: %s\n", activeRowStyle.Render(browserLabel))
		if m.errMsg != "" {
			b.WriteString("\n" + errStyle.Render("Erro: "+m.errMsg) + "\n")
		}
		b.WriteString("\n" + subtitleStyle.Render("Enter: buscar links • Tab: trocar navegador • Esc/Ctrl+C: sair"))

	case stepFetching:
		fmt.Fprintf(&b, "%s %s\n", m.spinner.View(), m.statusMsg)
		b.WriteString("\n" + subtitleStyle.Render("Esc: cancelar"))

	case stepSelect:
		selCount := 0
		for _, p := range m.parts {
			if p.selected {
				selCount++
			}
		}
		fmt.Fprintf(
			&b,
			"Partes encontradas: %s  |  Selecionadas: %s  |  Navegador: %s  |  Saída: %s\n\n",
			okStyle.Render(fmt.Sprintf("%d", len(m.parts))),
			activeRowStyle.Render(fmt.Sprintf("%d", selCount)),
			activeRowStyle.Render(m.selectedBrowser().Name),
			subtitleStyle.Render(m.outFile),
		)

		vh := m.listViewportHeight()
		end := m.scrollTop + vh
		if end > len(m.parts) {
			end = len(m.parts)
		}
		for i := m.scrollTop; i < end; i++ {
			p := m.parts[i]
			cursor := "  "
			if i == m.cursor {
				cursor = "❯ "
			}
			mark := uncheckedStyle.Render("[ ]")
			name := p.filename
			if p.selected {
				mark = checkedStyle.Render("[✓]")
			} else {
				name = uncheckedStyle.Render(name)
			}
			if i == m.cursor {
				name = activeRowStyle.Render(p.filename)
			}
			fmt.Fprintf(&b, "%s%s %s\n", cursor, mark, name)
		}

		if len(m.parts) > vh {
			b.WriteString(subtitleStyle.Render(fmt.Sprintf("\nMostrando %d–%d de %d", m.scrollTop+1, end, len(m.parts))) + "\n")
		}
		if m.errMsg != "" {
			b.WriteString("\n" + errStyle.Render(m.errMsg) + "\n")
		}
		b.WriteString("\n" + subtitleStyle.Render("Espaço: marcar • Shift+↑/↓: marcar vários • a: todos • n: nenhum • Tab: navegador • Enter: extrair • Esc: voltar"))

	case stepExtracting:
		statusRender := m.statusMsg
		if strings.Contains(strings.ToLower(statusRender), "cloudflare") {
			statusRender = warnStyle.Render(statusRender)
		}
		fmt.Fprintf(&b, "%s %s\n\n", m.spinner.View(), statusRender)
		b.WriteString(renderProgressBar(m.completedCount, m.totalToRun, 44) + "\n\n")

		if len(m.recentLogs) > 0 {
			b.WriteString(subtitleStyle.Render("Últimos processados:") + "\n")
			for _, ln := range m.recentLogs {
				b.WriteString("  " + ln + "\n")
			}
			b.WriteString("\n")
		}
		b.WriteString(subtitleStyle.Render("Esc / Ctrl+C: cancelar extração (links já extraídos serão salvos)"))

	case stepConfirmOpen:
		b.WriteString(okStyle.Render(fmt.Sprintf("✓ Extração concluída! %d de %d links diretos extraídos.", len(m.directLinks), m.totalToRun)) + "\n")
		if m.failedCount > 0 {
			b.WriteString(warnStyle.Render(fmt.Sprintf("⚠ %d parte(s) falharam durante a extração.", m.failedCount)) + "\n")
		}
		if m.errMsg != "" {
			b.WriteString(errStyle.Render("Aviso: "+m.errMsg) + "\n")
		}
		b.WriteString("\nArquivo salvo em:\n")
		b.WriteString(boxStyle.Render(activeRowStyle.Render(m.savedPath)) + "\n\n")

		b.WriteString("Deseja abrir o arquivo de texto agora no programa padrão?\n\n")
		yesBtn := btnIdleStyle.Render("Sim (S)")
		noBtn := btnIdleStyle.Render("Não (N)")
		if m.confirmYes {
			yesBtn = btnActiveStyle.Render("Sim (S)")
		} else {
			noBtn = btnActiveStyle.Render("Não (N)")
		}
		b.WriteString("  " + yesBtn + "   " + noBtn + "\n\n")
		b.WriteString(subtitleStyle.Render("←/→ ou Tab: alternar • Enter: confirmar • S: abrir agora • N/Esc: sair sem abrir"))
	}

	return b.String()
}

func renderProgressBar(done, total, width int) string {
	if total <= 0 {
		return ""
	}
	pct := float64(done) / float64(total)
	if pct > 1 {
		pct = 1
	}
	filled := int(pct * float64(width))
	bar := okStyle.Render(strings.Repeat("█", filled)) + uncheckedStyle.Render(strings.Repeat("░", width-filled))
	return fmt.Sprintf("%s  %3.0f%% (%d/%d)", bar, pct*100, done, total)
}
