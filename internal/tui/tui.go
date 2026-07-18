package tui

import (
	"fmt"
	"math"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/sulte4/btStopwatch/internal/analyze"
	"github.com/sulte4/btStopwatch/internal/battery"
	"github.com/sulte4/btStopwatch/internal/engine"
	"github.com/sulte4/btStopwatch/internal/model"
	"github.com/sulte4/btStopwatch/internal/report"
	"github.com/sulte4/btStopwatch/internal/store"
)

var (
	cyan   = lipgloss.Color("#46D9FF")
	green  = lipgloss.Color("#55E38E")
	yellow = lipgloss.Color("#F3C969")
	red    = lipgloss.Color("#FF5F6D")
	dim    = lipgloss.Color("#77808D")
	ink    = lipgloss.Color("#E7EDF3")
	panel  = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("#54606E"))
)

type screen int

const (
	dashboard screen = iota
	history
	resultDetail
	settings
	confirmStop
)

type tickMsg time.Time
type startMsg struct {
	session model.Session
	err     error
}
type stopMsg struct {
	result model.Result
	err    error
}

type Model struct {
	engine   *engine.Engine
	store    *store.Store
	config   model.Config
	screen   screen
	previous screen
	width    int
	height   int
	session  model.Session
	samples  []model.Sample
	running  bool
	snapshot model.Sample
	results  []model.Result
	result   *model.Result
	selected int
	setting  int
	message  string
	busy     bool
}

func Run(eng *engine.Engine, st *store.Store, recovered *model.Result) error {
	m := New(eng, st, recovered)
	_, err := tea.NewProgram(m).Run()
	return err
}

func New(eng *engine.Engine, st *store.Store, recovered *model.Result) *Model {
	m := &Model{engine: eng, store: st, config: st.LoadConfig(), width: 100, height: 30}
	m.reload()
	if recovered != nil {
		m.result = recovered
		m.screen = resultDetail
		m.message = "Recovered interrupted battery test"
	}
	return m
}

func (m *Model) Init() tea.Cmd {
	return tick()
}

func tick() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tickMsg:
		m.reload()
		return m, tick()
	case startMsg:
		m.busy = false
		if msg.err != nil {
			m.message = msg.err.Error()
		} else {
			m.session = msg.session
			m.running = true
			m.message = "Recorder detached; closing this TUI will not stop it"
			m.reload()
		}
	case stopMsg:
		m.busy = false
		if msg.err != nil {
			m.message = msg.err.Error()
		} else {
			m.result = &msg.result
			m.screen = resultDetail
			m.message = "Battery test finalized"
			m.reload()
		}
	case tea.KeyPressMsg:
		return m.handleKey(msg.String())
	}
	return m, nil
}

func (m *Model) handleKey(key string) (tea.Model, tea.Cmd) {
	if key == "ctrl+c" || key == "q" {
		return m, tea.Quit
	}
	switch m.screen {
	case dashboard:
		switch key {
		case "tab", "right":
			m.selected = (m.selected + 1) % 4
		case "shift+tab", "left":
			m.selected = (m.selected + 3) % 4
		case "s":
			return m.start()
		case "r":
			m.screen, m.selected = history, 0
		case "c":
			m.screen, m.setting = settings, 0
		case "x":
			if m.running {
				m.previous, m.screen = dashboard, confirmStop
			}
		case "enter":
			switch m.selected {
			case 0:
				if m.running {
					m.previous, m.screen = dashboard, confirmStop
					return m, nil
				}
				return m.start()
			case 1:
				m.screen, m.selected = history, 0
			case 2:
				m.screen, m.setting = settings, 0
			case 3:
				return m, tea.Quit
			}
		}
	case history:
		switch key {
		case "esc", "backspace":
			m.screen, m.selected = dashboard, 0
		case "up", "k":
			if m.selected > 0 {
				m.selected--
			}
		case "down", "j":
			if m.selected+1 < len(m.results) {
				m.selected++
			}
		case "enter":
			if len(m.results) > 0 {
				r := m.results[m.selected]
				m.result = &r
				m.screen = resultDetail
			}
		}
	case resultDetail:
		if key == "esc" || key == "backspace" || key == "enter" {
			m.screen = history
		}
	case settings:
		switch key {
		case "esc", "backspace":
			m.screen = dashboard
		case "up", "k", "down", "j":
			m.setting = 1 - m.setting
		case "left", "h":
			m.adjustSetting(-1)
		case "right", "l":
			m.adjustSetting(1)
		case "enter":
			if err := m.store.SaveConfig(m.config); err != nil {
				m.message = err.Error()
			} else {
				m.message = "Settings saved"
				m.screen = dashboard
			}
		}
	case confirmStop:
		switch key {
		case "y", "enter":
			m.busy = true
			return m, func() tea.Msg {
				result, err := m.engine.Stop()
				return stopMsg{result: result, err: err}
			}
		case "n", "esc", "backspace":
			m.screen = m.previous
		}
	}
	return m, nil
}

func (m *Model) start() (tea.Model, tea.Cmd) {
	if m.running || m.busy {
		return m, nil
	}
	m.busy = true
	m.message = "Starting detached recorder..."
	config := m.config
	return m, func() tea.Msg {
		session, err := m.engine.Start(config)
		return startMsg{session: session, err: err}
	}
}

func (m *Model) adjustSetting(direction int) {
	if m.setting == 0 {
		m.config.Interval += time.Duration(direction) * time.Second
		if m.config.Interval < time.Second {
			m.config.Interval = time.Second
		}
		if m.config.Interval > time.Minute {
			m.config.Interval = time.Minute
		}
		return
	}
	m.config.RapidThresholdPerHour += float64(direction) * 5
	if m.config.RapidThresholdPerHour < 5 {
		m.config.RapidThresholdPerHour = 5
	}
	if m.config.RapidThresholdPerHour > 200 {
		m.config.RapidThresholdPerHour = 200
	}
}

func (m *Model) reload() {
	session, samples, running, err := m.engine.Current()
	wasRunning := m.running
	if err == nil {
		m.session, m.samples, m.running = session, samples, running
	}
	if wasRunning && !m.running {
		if results, listErr := m.store.ListResults(); listErr == nil && len(results) > 0 {
			m.results = results
			r := results[0]
			m.result = &r
			m.screen = resultDetail
		}
	}
	if results, listErr := m.store.ListResults(); listErr == nil {
		m.results = results
	}
	if !m.running {
		if sample, readErr := battery.NewReader(m.engine.PowerRoot).Read(); readErr == nil {
			m.snapshot = sample
		}
	}
}

func (m *Model) View() tea.View {
	if m.width < 60 || m.height < 24 {
		return fullView(m.compactView())
	}
	var body string
	switch m.screen {
	case history:
		body = m.historyView()
	case resultDetail:
		body = m.resultView()
	case settings:
		body = m.settingsView()
	case confirmStop:
		body = m.confirmView()
	default:
		body = m.dashboardView()
	}
	header := m.headerView()
	actions := m.actionView()
	content := lipgloss.JoinVertical(lipgloss.Left, header, body, actions)
	return fullView(content)
}

func (m *Model) headerView() string {
	state := "IDLE"
	color := dim
	if m.running {
		state, color = "RECORDING", green
	}
	title := lipgloss.NewStyle().Bold(true).Foreground(cyan).Render(" BT STOPWATCH ")
	status := lipgloss.NewStyle().Bold(true).Foreground(color).Render(state)
	right := ""
	if m.running {
		right = fmt.Sprintf(" %s  %s ", m.session.ID, report.FormatDuration(time.Since(m.session.StartedAt)))
	}
	gap := max(1, m.width-lipgloss.Width(title)-lipgloss.Width(status)-lipgloss.Width(right))
	return title + strings.Repeat(" ", gap) + status + right
}

func (m *Model) dashboardView() string {
	bodyHeight := max(9, m.height-4)
	leftWidth := 32
	if m.width < 92 {
		leftWidth = m.width
	}
	sample := m.snapshot
	if len(m.samples) > 0 {
		sample = m.samples[len(m.samples)-1]
	}
	stats := m.statsContent(sample)
	graphWidth := max(18, m.width-leftWidth-1)
	graphHeight := bodyHeight
	graph := m.graphContent(graphWidth-4, graphHeight-4)
	if m.width < 92 {
		topHeight := max(8, bodyHeight/2)
		return lipgloss.JoinVertical(lipgloss.Left,
			renderPanel("BATTERY", stats, m.width, topHeight),
			renderPanel("DISCHARGE HISTORY", graph, m.width, bodyHeight-topHeight),
		)
	}
	return lipgloss.JoinHorizontal(lipgloss.Top,
		renderPanel("BATTERY", stats, leftWidth, bodyHeight),
		renderPanel("DISCHARGE HISTORY", graph, graphWidth, graphHeight),
	)
}

func (m *Model) statsContent(sample model.Sample) string {
	capacity := sample.Capacity
	rate := currentRate(m.samples)
	elapsed := time.Duration(0)
	if m.running {
		elapsed = time.Since(m.session.StartedAt)
	}
	meterWidth := 22
	filled := int(math.Round(capacity / 100 * float64(meterWidth)))
	filled = min(meterWidth, max(0, filled))
	meterColor := green
	if capacity < 30 {
		meterColor = yellow
	}
	if capacity < 15 {
		meterColor = red
	}
	meter := lipgloss.NewStyle().Foreground(meterColor).Render(strings.Repeat("█", filled)) +
		lipgloss.NewStyle().Foreground(dim).Render(strings.Repeat("░", meterWidth-filled))
	estimate := "--"
	if rate > 0 {
		estimate = report.FormatDuration(time.Duration(capacity / rate * float64(time.Hour)))
	}
	start := capacity
	if m.running {
		start = m.session.StartCapacity
	}
	return fmt.Sprintf("\n%s\n%s %.1f%%\n\nSTATUS     %s\nSTART      %.1f%%\nELAPSED    %s\nDRAIN      %.1f%%/h\nPOWER      %.2f W\nREMAINING  %s\nSAMPLES    %d",
		meter, strings.Repeat(" ", max(0, 9-len(fmt.Sprintf("%.1f", capacity)))), capacity,
		sample.Status, start, report.FormatDuration(elapsed), rate, sample.PowerNow, estimate, len(m.samples))
}

func (m *Model) graphContent(width, height int) string {
	if len(m.samples) == 0 {
		return lipgloss.NewStyle().Foreground(dim).Render("\nWaiting for battery samples")
	}
	height = max(4, height-3)
	chart := analyze.Chart(m.samples, max(10, width), height)
	color := cyan
	if currentRate(m.samples) >= m.config.RapidThresholdPerHour {
		color = red
	}
	legend := fmt.Sprintf("100%%  current %.1f%%   rapid threshold %.0f%%/h", m.samples[len(m.samples)-1].Capacity, m.config.RapidThresholdPerHour)
	return lipgloss.NewStyle().Foreground(dim).Render(legend) + "\n" +
		lipgloss.NewStyle().Foreground(color).Render(chart) + "\n" +
		lipgloss.NewStyle().Foreground(dim).Render("0%    "+m.session.StartedAt.Format("15:04:05")+" -> "+time.Now().Format("15:04:05"))
}

func (m *Model) historyView() string {
	h := max(9, m.height-4)
	var lines []string
	if len(m.results) == 0 {
		lines = append(lines, "", "No completed battery tests")
	}
	limit := max(1, h-4)
	start := 0
	if m.selected >= limit {
		start = m.selected - limit + 1
	}
	for i := start; i < len(m.results) && i < start+limit; i++ {
		r := m.results[i]
		line := fmt.Sprintf("%-23s  %6.1f%% -> %5.1f%%  %s  %s",
			r.Session.ID, r.Session.StartCapacity, r.EndCapacity, report.FormatDuration(r.Duration), report.Reason(r.EndReason))
		if i == m.selected {
			line = lipgloss.NewStyle().Foreground(ink).Background(lipgloss.Color("#244A57")).Bold(true).Render(line)
		} else {
			line = lipgloss.NewStyle().Foreground(dim).Render(line)
		}
		lines = append(lines, line)
	}
	return renderPanel("RESULT HISTORY", strings.Join(lines, "\n"), m.width, h)
}

func (m *Model) resultView() string {
	h := max(9, m.height-4)
	if m.result == nil {
		return renderPanel("RESULT", "No result selected", m.width, h)
	}
	r := *m.result
	leftWidth := 35
	summary := fmt.Sprintf("\nSESSION\n%s\n\nDURATION   %s\nCHARGE     %.1f%% -> %.1f%%\nDRAIN      %.1f%%/h\nENDED      %s\nREASON     %s\nESTIMATED  %t\nRAPID      %d\nGAPS       %d",
		r.Session.ID, report.FormatDuration(r.Duration), r.Session.StartCapacity, r.EndCapacity,
		r.AverageRate, r.EndedAt.Format("2006-01-02 15:04:05"), report.Reason(r.EndReason),
		r.EstimatedEnd, len(r.RapidPeriods), len(r.Gaps))
	if m.width < 92 {
		return renderPanel("RESULT", summary+"\n\n"+analyze.Chart(r.Samples, max(20, m.width-4), max(4, h-16)), m.width, h)
	}
	return lipgloss.JoinHorizontal(lipgloss.Top,
		renderPanel("RESULT", summary, leftWidth, h),
		renderPanel("BATTERY LIFE", analyze.Chart(r.Samples, max(20, m.width-leftWidth-5), max(4, h-4)), m.width-leftWidth, h),
	)
}

func (m *Model) settingsView() string {
	h := max(9, m.height-4)
	rows := []string{
		fmt.Sprintf("Sample interval        %s", m.config.Interval),
		fmt.Sprintf("Rapid drain threshold  %.0f%% per hour", m.config.RapidThresholdPerHour),
	}
	for i := range rows {
		if i == m.setting {
			rows[i] = lipgloss.NewStyle().Foreground(ink).Background(lipgloss.Color("#244A57")).Bold(true).Render(rows[i])
		}
	}
	content := "\n" + strings.Join(rows, "\n\n") + "\n\n" + lipgloss.NewStyle().Foreground(dim).Render("Enter saves the selected values")
	return renderPanel("SETTINGS", content, m.width, h)
}

func (m *Model) confirmView() string {
	h := max(9, m.height-4)
	content := "\nStop and finalize the active battery test?\n\n" +
		lipgloss.NewStyle().Foreground(red).Bold(true).Render("YES") + "    " +
		lipgloss.NewStyle().Foreground(dim).Render("NO")
	return renderPanel("CONFIRM STOP", content, m.width, h)
}

func (m *Model) actionView() string {
	labels := []string{"START", "RESULTS", "SETTINGS", "QUIT"}
	if m.running {
		labels[0] = "STOP"
	}
	parts := make([]string, len(labels))
	for i, label := range labels {
		style := lipgloss.NewStyle().Padding(0, 2).Foreground(dim)
		if i == m.selected && m.screen == dashboard {
			style = style.Foreground(ink).Background(lipgloss.Color("#176B78")).Bold(true)
		}
		parts[i] = style.Render(label)
	}
	bar := strings.Join(parts, " ")
	if m.message != "" {
		available := m.width - lipgloss.Width(bar) - 2
		if available > 8 {
			msg := m.message
			if len(msg) > available {
				msg = msg[:available-3] + "..."
			}
			bar += strings.Repeat(" ", max(1, m.width-lipgloss.Width(bar)-lipgloss.Width(msg))) +
				lipgloss.NewStyle().Foreground(yellow).Render(msg)
		}
	}
	return bar
}

func (m *Model) compactView() string {
	state := "idle"
	if m.running {
		state = "recording"
	}
	return fmt.Sprintf("BT STOPWATCH\n%s\n\nTerminal: %dx%d\nResize to 60x24\n\n%s",
		strings.ToUpper(state), m.width, m.height, m.message)
}

func renderPanel(title, content string, width, height int) string {
	width = max(4, width)
	height = max(3, height)
	titleStyle := lipgloss.NewStyle().Foreground(cyan).Bold(true)
	return panel.Width(width - 2).Height(height - 2).Render(titleStyle.Render(title) + "\n" + content)
}

func currentRate(samples []model.Sample) float64 {
	if len(samples) < 2 {
		return 0
	}
	last := samples[len(samples)-1]
	cutoff := last.Time.Add(-5 * time.Minute)
	first := samples[0]
	for i := len(samples) - 2; i >= 0; i-- {
		first = samples[i]
		if !samples[i].Time.After(cutoff) {
			break
		}
	}
	hours := last.Time.Sub(first.Time).Hours()
	if hours <= 0 {
		return 0
	}
	return math.Max(0, (first.Capacity-last.Capacity)/hours)
}

func fullView(content string) tea.View {
	v := tea.NewView(content)
	v.AltScreen = true
	return v
}
