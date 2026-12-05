package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Worrieddinosaur/fitgrab/internal/extractor"
	"github.com/Worrieddinosaur/fitgrab/internal/fetcher"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type step int

const (
	stepInput step = iota
	stepFetching
	stepSelect
	stepExtracting
	stepConfirmOpen
)

type itemExtractState int

const (
	itemIdle itemExtractState = iota
	itemActive
	itemDone
	itemFailed
)

// Result holds the final outcome after the TUI exits.
type Result struct {
	SavedPath string
	LinkCount int
	OpenFile  bool
}

// Run starts the interactive TUI in alternate screen mode and returns the user's final choice.
func Run(initialInput string) (Result, error) {
	p := tea.NewProgram(newModel(initialInput), tea.WithAltScreen())
	finalModel, err := p.Run()
	if err != nil {
		return Result{}, err
	}
	m, ok := finalModel.(model)
	if !ok {
		return Result{}, nil
	}
	return Result{
		SavedPath: m.finalSavePath,
		LinkCount: len(m.directLinks),
		OpenFile:  m.openOnExit,
	}, nil
}

type fetchDoneMsg struct {
	res fetcher.Result
	err error
}

type extractProgressMsg struct {
	event extractor.Progress
}

type extractDoneMsg struct {
	directLinks []string
	savedPath   string
	failedCount int
	err         error
}

type partItem struct {
	url      string
	filename string
	selected bool
	state    itemExtractState
}

type model struct {
	step       step
	width      int
	height     int
	input      textinput.Model
	spinner    spinner.Model
	fetcher    *fetcher.Client
	browsers   []extractor.Browser
	browserIdx int

	statusMsg string
	errMsg    string

	fetchCancel context.CancelFunc

	parts      []partItem
	cursor     int
	scrollTop  int
	paintState *bool

	outFile        string
	extractCancel  context.CancelFunc
	progressCh     chan tea.Msg
	completedCount int
	totalToRun     int
	recentLogs     []string
	directLinks    []string
	failedCount    int
	savedPath      string

	confirmYes    bool
	openOnExit    bool
	finalSavePath string
}

func newModel(initialURL string) model {
	ti := textinput.New()
	ti.Prompt = "🔗 "
	ti.Placeholder = "Cole a URL do jogo da FitGirl, paste PrivateBin (?id#key) ou lista/HTML do fuckingfast.co..."
	ti.CharLimit = 0
	ti.Width = 200
	ti.SetValue(strings.TrimSpace(initialURL))
	ti.Focus()

	sp := spinner.New()
	sp.Spinner = spinner.MiniDot
	sp.Style = lipgloss.NewStyle().Foreground(colorPrimary)

	return model{
		step:       stepInput,
		width:      100,
		height:     28,
		input:      ti,
		spinner:    sp,
		fetcher:    fetcher.NewClient(),
		browsers:   extractor.DetectBrowsers(),
		statusMsg:  "Pronto para buscar links",
		confirmYes: true,
	}
}

func (m model) Init() tea.Cmd {
	return tea.Batch(textinput.Blink, m.spinner.Tick)
}

func (m model) selectedBrowser() extractor.Browser {
	if len(m.browsers) == 0 {
		return extractor.Browser{Name: "Auto"}
	}
	return m.browsers[m.browserIdx%len(m.browsers)]
}

func (m *model) startFetch(raw string) tea.Cmd {
	if m.fetchCancel != nil {
		m.fetchCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.fetchCancel = cancel
	client := m.fetcher

	return func() tea.Msg {
		res, err := client.Fetch(ctx, raw)
		return fetchDoneMsg{res: res, err: err}
	}
}

func waitNextMsg(ch <-chan tea.Msg) tea.Cmd {
	return func() tea.Msg {
		msg, ok := <-ch
		if !ok {
			return nil
		}
		return msg
	}
}

func (m *model) startExtraction() tea.Cmd {
	var chosen []string
	for i := range m.parts {
		m.parts[i].state = itemIdle
		if m.parts[i].selected {
			chosen = append(chosen, m.parts[i].url)
		}
	}
	if len(chosen) == 0 {
		m.errMsg = "Selecione pelo menos 1 arquivo para extrair."
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan tea.Msg, 32)
	browserOpt := m.selectedBrowser()
	outFile := m.outFile
	if outFile == "" {
		outFile = "ff_links.txt"
	}

	m.step = stepExtracting
	m.extractCancel = cancel
	m.progressCh = ch
	m.completedCount = 0
	m.totalToRun = len(chosen)
	m.recentLogs = nil
	m.directLinks = nil
	m.failedCount = 0
	m.errMsg = ""
	m.statusMsg = fmt.Sprintf("Iniciando %s em segundo plano...", browserOpt.Name)

	go func() {
		defer close(ch)
		failed := 0
		links, err := extractor.Extract(ctx, chosen, browserOpt, func(ev extractor.Progress) {
			if ev.Err != nil {
				failed++
			}
			select {
			case ch <- extractProgressMsg{event: ev}:
			case <-ctx.Done():
			}
		})

		var savedPath string
		if len(links) > 0 {
			absPath, absErr := filepath.Abs(outFile)
			if absErr != nil {
				absPath = outFile
			}
			content := strings.Join(links, "\n") + "\n"
			if writeErr := os.WriteFile(absPath, []byte(content), 0o600); writeErr != nil {
				err = fmt.Errorf("erro ao salvar arquivo %s: %w", absPath, writeErr)
			} else {
				savedPath = absPath
			}
		}

		ch <- extractDoneMsg{
			directLinks: links,
			savedPath:   savedPath,
			failedCount: failed,
			err:         err,
		}
	}()

	return tea.Batch(m.spinner.Tick, waitNextMsg(ch))
}

func (m *model) cancelAll() {
	if m.fetchCancel != nil {
		m.fetchCancel()
		m.fetchCancel = nil
	}
	if m.extractCancel != nil {
		m.extractCancel()
		m.extractCancel = nil
	}
}

func (m model) workspaceInnerHeight() int {
	// Total height minus: header (1) + input box (3) + footer (1) + panel top/bottom borders (2) = 7
	return max(5, m.height-7)
}

func (m *model) listViewportHeight() int {
	// Inside left panel: title line (1) + divider line (1) = 2 header lines
	return max(3, m.workspaceInnerHeight()-2)
}

func (m *model) keepCursorVisible() {
	vh := m.listViewportHeight()
	if m.cursor < m.scrollTop {
		m.scrollTop = m.cursor
	} else if m.cursor >= m.scrollTop+vh {
		m.scrollTop = m.cursor - vh + 1
	}
	if m.scrollTop < 0 {
		m.scrollTop = 0
	}
}

func (m *model) markPartState(sourceURL string, st itemExtractState) {
	if sourceURL == "" {
		return
	}
	for i := range m.parts {
		if m.parts[i].url == sourceURL {
			m.parts[i].state = st
			m.cursor = i
			m.keepCursorVisible()
			return
		}
	}
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.input.Width = max(20, msg.Width-10)
		m.keepCursorVisible()
		return m, nil

	case spinner.TickMsg:
		if m.step == stepFetching || m.step == stepExtracting {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			return m, cmd
		}
		return m, nil

	case fetchDoneMsg:
		if m.fetchCancel != nil {
			m.fetchCancel()
			m.fetchCancel = nil
		}
		if m.step != stepFetching {
			return m, nil
		}
		if msg.err != nil {
			m.step = stepInput
			m.statusMsg = "Pronto para buscar links"
			if !errors.Is(msg.err, context.Canceled) {
				m.errMsg = msg.err.Error()
			}
			m.input.Focus()
			return m, textinput.Blink
		}
		m.parts = make([]partItem, len(msg.res.Links))
		for i, u := range msg.res.Links {
			m.parts[i] = partItem{
				url:      u,
				filename: fetcher.PartFilename(u),
				selected: true,
			}
		}
		m.outFile = msg.res.OutputFile
		m.cursor = 0
		m.scrollTop = 0
		m.errMsg = ""
		m.statusMsg = fmt.Sprintf("%d partes prontas para seleção", len(m.parts))
		m.step = stepSelect
		return m, nil

	case extractProgressMsg:
		ev := msg.event
		if ev.Total > 0 {
			m.totalToRun = ev.Total
		}
		if ev.Status != "" {
			m.statusMsg = ev.Status
		}
		switch {
		case ev.DirectURL != "":
			m.completedCount++
			m.markPartState(ev.SourceURL, itemDone)
			m.recentLogs = append(m.recentLogs, okStyle.Render("✓ ")+ev.Filename)
		case ev.Err != nil:
			m.completedCount++
			m.markPartState(ev.SourceURL, itemFailed)
			m.recentLogs = append(m.recentLogs, errStyle.Render("✗ ")+ev.Filename+" ("+ev.Err.Error()+")")
		case ev.SourceURL != "":
			m.markPartState(ev.SourceURL, itemActive)
		}
		if len(m.recentLogs) > 60 {
			m.recentLogs = m.recentLogs[len(m.recentLogs)-60:]
		}
		return m, waitNextMsg(m.progressCh)

	case extractDoneMsg:
		if m.extractCancel != nil {
			m.extractCancel()
			m.extractCancel = nil
		}
		m.directLinks = msg.directLinks
		m.savedPath = msg.savedPath
		m.finalSavePath = msg.savedPath
		m.failedCount = msg.failedCount

		if len(msg.directLinks) == 0 {
			m.step = stepSelect
			m.statusMsg = "Extração interrompida"
			switch {
			case errors.Is(msg.err, context.Canceled):
				m.errMsg = "Extração cancelada."
			case msg.err != nil:
				m.errMsg = "Falha na extração: " + msg.err.Error()
			default:
				m.errMsg = "Nenhum link direto pôde ser extraído."
			}
			return m, nil
		}

		if msg.err != nil && !errors.Is(msg.err, context.Canceled) {
			m.errMsg = msg.err.Error()
		}
		m.statusMsg = fmt.Sprintf("Concluído (%d/%d extraídos)", len(msg.directLinks), m.totalToRun)
		m.confirmYes = true
		m.step = stepConfirmOpen
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}

	if m.step == stepInput {
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if msg.String() == "ctrl+c" {
		m.cancelAll()
		return m, tea.Quit
	}

	switch m.step {
	case stepInput:
		switch msg.String() {
		case "esc":
			if len(m.parts) > 0 {
				m.input.Blur()
				m.step = stepSelect
				return m, nil
			}
			return m, tea.Quit
		case "tab", "shift+tab":
			if len(m.browsers) > 1 {
				m.browserIdx = (m.browserIdx + 1) % len(m.browsers)
			}
			return m, nil
		case "enter":
			raw := strings.TrimSpace(m.input.Value())
			if raw == "" {
				m.errMsg = fetcher.ErrEmptyInput.Error()
				return m, nil
			}
			m.errMsg = ""
			m.statusMsg = "Buscando e descriptografando links..."
			m.step = stepFetching
			m.input.Blur()
			fetchCmd := m.startFetch(raw)
			return m, tea.Batch(m.spinner.Tick, fetchCmd)
		}
		if msg.Paste && len(msg.Runes) > 0 {
			clean := strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(string(msg.Runes))
			msg.Runes = []rune(clean)
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd

	case stepFetching:
		if msg.String() == "esc" {
			if m.fetchCancel != nil {
				m.fetchCancel()
				m.fetchCancel = nil
			}
			m.statusMsg = "Busca cancelada"
			m.step = stepInput
			m.input.Focus()
			return m, textinput.Blink
		}
		return m, nil

	case stepSelect:
		return m.handleSelectKey(msg)

	case stepExtracting:
		if msg.String() == "esc" {
			if m.extractCancel != nil {
				m.extractCancel()
			}
			m.statusMsg = "Cancelando e encerrando navegador..."
		}
		return m, nil

	case stepConfirmOpen:
		switch msg.String() {
		case "left", "right", "h", "l", "tab", "shift+tab":
			m.confirmYes = !m.confirmYes
		case "s", "S", "y", "Y":
			m.openOnExit = true
			return m, tea.Quit
		case "n", "N", "q", "esc":
			m.openOnExit = false
			return m, tea.Quit
		case "enter":
			m.openOnExit = m.confirmYes
			return m, tea.Quit
		}
		return m, nil
	}

	return m, nil
}

func (m model) handleSelectKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	m.errMsg = ""
	switch msg.String() {
	case "q":
		return m, tea.Quit
	case "esc", "u":
		m.step = stepInput
		m.input.Focus()
		return m, textinput.Blink
	case "up", "k":
		m.paintState = nil
		if m.cursor > 0 {
			m.cursor--
			m.keepCursorVisible()
		}
	case "down", "j":
		m.paintState = nil
		if m.cursor < len(m.parts)-1 {
			m.cursor++
			m.keepCursorVisible()
		}
	case "pgup":
		m.paintState = nil
		m.cursor -= m.listViewportHeight()
		if m.cursor < 0 {
			m.cursor = 0
		}
		m.keepCursorVisible()
	case "pgdown":
		m.paintState = nil
		m.cursor += m.listViewportHeight()
		if m.cursor >= len(m.parts) {
			m.cursor = len(m.parts) - 1
		}
		m.keepCursorVisible()
	case "home", "g":
		m.paintState = nil
		m.cursor = 0
		m.keepCursorVisible()
	case "end", "G":
		m.paintState = nil
		m.cursor = len(m.parts) - 1
		m.keepCursorVisible()
	case " ":
		if len(m.parts) > 0 {
			next := !m.parts[m.cursor].selected
			m.parts[m.cursor].selected = next
			m.paintState = &next
		}
	case "shift+up", "K":
		if len(m.parts) > 0 {
			target := m.ensurePaintTarget()
			m.parts[m.cursor].selected = target
			if m.cursor > 0 {
				m.cursor--
				m.parts[m.cursor].selected = target
				m.keepCursorVisible()
			}
		}
	case "shift+down", "J":
		if len(m.parts) > 0 {
			target := m.ensurePaintTarget()
			m.parts[m.cursor].selected = target
			if m.cursor < len(m.parts)-1 {
				m.cursor++
				m.parts[m.cursor].selected = target
				m.keepCursorVisible()
			}
		}
	case "a":
		for i := range m.parts {
			m.parts[i].selected = true
		}
	case "n":
		for i := range m.parts {
			m.parts[i].selected = false
		}
	case "tab":
		if len(m.browsers) > 1 {
			m.browserIdx = (m.browserIdx + 1) % len(m.browsers)
		}
	case "enter":
		return m, m.startExtraction()
	}
	return m, nil
}

func (m *model) ensurePaintTarget() bool {
	if m.paintState != nil {
		return *m.paintState
	}
	next := !m.parts[m.cursor].selected
	m.paintState = &next
	return next
}
