package tui

import (
	"fmt"
	"math"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/sulte4/BattBench/internal/analyze"
	"github.com/sulte4/BattBench/internal/battery"
	"github.com/sulte4/BattBench/internal/engine"
	"github.com/sulte4/BattBench/internal/model"
	"github.com/sulte4/BattBench/internal/report"
	"github.com/sulte4/BattBench/internal/store"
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
		m.message = "Recovered interrupted battery benchmark"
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
			m.message = "Battery benchmark finalized"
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
		case "tab", "right", "l":
			m.selected = (m.selected + 1) % 4
		case "shift+tab", "left", "h":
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
		case "esc", "backspace", "h":
			m.screen, m.selected = dashboard, 0
		case "up", "k":
			if m.selected > 0 {
				m.selected--
			}
		case "down", "j":
			if m.selected+1 < len(m.results) {
				m.selected++
			}
		case "enter", "l":
			if len(m.results) > 0 {
				r := m.results[m.selected]
				m.result = &r
				m.screen = resultDetail
			}
		}
	case resultDetail:
		if key == "esc" || key == "backspace" || key == "enter" || key == "h" {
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
		current := 0
		for i, interval := range model.SampleIntervals {
			if interval == m.config.Interval {
				current = i
				break
			}
		}
		current = min(len(model.SampleIntervals)-1, max(0, current+direction))
		m.config.Interval = model.SampleIntervals[current]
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
	footer := m.footerView()
	content := lipgloss.JoinVertical(lipgloss.Left, header, body, footer)
	return fullView(content)
}

func (m *Model) headerView() string {
	state := "IDLE"
	color := dim
	if m.running {
		state, color = "RECORDING", green
	}
	title := lipgloss.NewStyle().Bold(true).Foreground(cyan).Render(" BATTBENCH ")
	status := lipgloss.NewStyle().Bold(true).Foreground(color).Render(state)
	right := ""
	if m.running {
		right = fmt.Sprintf(" %s  %s ", m.session.ID, report.FormatDuration(time.Since(m.session.StartedAt)))
	}
	gap := max(1, m.width-lipgloss.Width(title)-lipgloss.Width(status)-lipgloss.Width(right))
	top := title + strings.Repeat(" ", gap) + status + right
	return lipgloss.JoinVertical(lipgloss.Left, top, m.breadcrumbView())
}

func (m *Model) breadcrumbView() string {
	parts := m.breadcrumbParts()
	separator := lipgloss.NewStyle().Foreground(dim).Render(" › ")
	for i, part := range parts {
		style := lipgloss.NewStyle().Foreground(dim)
		if i == len(parts)-1 {
			style = style.Foreground(cyan).Bold(true)
		}
		parts[i] = style.Render(part)
	}
	return " " + strings.Join(parts, separator)
}

func (m *Model) breadcrumbParts() []string {
	switch m.screen {
	case history:
		return []string{"Dashboard", "Results"}
	case resultDetail:
		return []string{"Dashboard", "Results", "Detail"}
	case settings:
		return []string{"Dashboard", "Settings"}
	case confirmStop:
		return []string{"Dashboard", "Stop Test"}
	default:
		return []string{"Dashboard"}
	}
}

func (m *Model) dashboardView() string {
	bodyHeight := m.bodyHeight()
	leftWidth := 32
	if m.width < 92 {
		leftWidth = m.width
	}
	sample := m.snapshot
	if len(m.samples) > 0 {
		sample = m.samples[len(m.samples)-1]
	}
	stats := m.statsContent(sample)
	if m.width < 92 {
		stats = m.compactStatsContent(sample)
		topHeight := 8
		graphHeight := bodyHeight - topHeight
		graph := m.graphContent(m.width-4, graphHeight-3)
		return lipgloss.JoinVertical(lipgloss.Left,
			renderPanel("BATTERY", stats, m.width, topHeight),
			renderPanel("DISCHARGE HISTORY", graph, m.width, graphHeight),
		)
	}
	graphWidth := max(18, m.width-leftWidth-1)
	graph := m.graphContent(graphWidth-4, bodyHeight-3)
	return lipgloss.JoinHorizontal(lipgloss.Top,
		renderPanel("BATTERY", stats, leftWidth, bodyHeight),
		renderPanel("DISCHARGE HISTORY", graph, graphWidth, bodyHeight),
	)
}

func (m *Model) statsContent(sample model.Sample) string {
	capacity := sample.Capacity
	rate := currentRate(m.samples, m.session.Interval)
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

func (m *Model) compactStatsContent(sample model.Sample) string {
	rate := currentRate(m.samples, m.session.Interval)
	elapsed := time.Duration(0)
	start := sample.Capacity
	if m.running {
		elapsed = time.Since(m.session.StartedAt)
		start = m.session.StartCapacity
	} else if !m.session.StartedAt.IsZero() {
		start = m.session.StartCapacity
	}
	return fmt.Sprintf("CHARGE %.1f%%   STATUS %s\nSTART %.1f%%    ELAPSED %s\nDRAIN %.1f%%/h   POWER %.2f W\nSAMPLES %d",
		sample.Capacity, sample.Status, start, report.FormatDuration(elapsed), rate, sample.PowerNow, len(m.samples))
}

func (m *Model) graphContent(width, height int) string {
	if len(m.samples) == 0 {
		return lipgloss.NewStyle().Foreground(dim).Render("\nWaiting for battery samples")
	}
	end := m.samples[len(m.samples)-1].Time
	if m.running {
		end = time.Now()
	}
	chart := analyze.Chart(m.samples, analyze.ChartOptions{
		Width: width, Height: height, Start: m.session.StartedAt, End: end, Interval: m.session.Interval,
	})
	color := cyan
	if currentRate(m.samples, m.session.Interval) >= m.config.RapidThresholdPerHour {
		color = red
	}
	return lipgloss.NewStyle().Foreground(color).Render(chart)
}

func (m *Model) historyView() string {
	h := m.bodyHeight()
	var lines []string
	if len(m.results) == 0 {
		lines = append(lines, "", "No completed battery benchmarks yet.", "", "Run a battery benchmark from Dashboard, then return here.")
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
	h := m.bodyHeight()
	if m.result == nil {
		return renderPanel("RESULT DETAIL", "No result selected", m.width, h)
	}
	r := *m.result
	leftWidth := 35
	summary := fmt.Sprintf("\nSESSION\n%s\n\nDURATION   %s\nCHARGE     %.1f%% -> %.1f%%\nDRAIN      %.1f%%/h\nENDED      %s\nREASON     %s\nESTIMATED  %t\nRAPID      %d\nGAPS       %d",
		r.Session.ID, report.FormatDuration(r.Duration), r.Session.StartCapacity, r.EndCapacity,
		r.AverageRate, r.EndedAt.Format("2006-01-02 15:04:05"), report.Reason(r.EndReason),
		r.EstimatedEnd, len(r.RapidPeriods), len(r.Gaps))
	if m.width < 92 {
		compact := fmt.Sprintf("DURATION %s   CHARGE %.1f%% -> %.1f%%\nDRAIN %.1f%%/h   REASON %s",
			report.FormatDuration(r.Duration), r.Session.StartCapacity, r.EndCapacity, r.AverageRate, report.Reason(r.EndReason))
		chart := resultChart(r, m.width-4, max(7, h-8))
		return renderPanel("RESULT DETAIL", compact+"\n\n"+chart, m.width, h)
	}
	return lipgloss.JoinHorizontal(lipgloss.Top,
		renderPanel("RESULT DETAIL", summary, leftWidth, h),
		renderPanel("BATTERY LIFE", resultChart(r, m.width-leftWidth-5, h-4), m.width-leftWidth, h),
	)
}

func resultChart(result model.Result, width, height int) string {
	return analyze.Chart(result.Samples, analyze.ChartOptions{
		Width: width, Height: height, Start: result.Session.StartedAt, End: result.EndedAt, Interval: result.Session.Interval,
	})
}

func (m *Model) settingsView() string {
	h := m.bodyHeight()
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
	h := m.bodyHeight()
	content := "\nStop and finalize the active battery benchmark?\n\n" +
		lipgloss.NewStyle().Foreground(red).Bold(true).Render("YES") + "    " +
		lipgloss.NewStyle().Foreground(dim).Render("NO")
	return renderPanel("CONFIRM STOP", content, m.width, h)
}

func (m *Model) bodyHeight() int {
	return max(9, m.height-5)
}

func (m *Model) footerView() string {
	var bar string
	if m.screen == dashboard {
		bar = m.dashboardTabsView()
	} else {
		bar = lipgloss.NewStyle().Foreground(dim).Render(m.contextHints())
	}
	if m.message != "" {
		available := m.width - lipgloss.Width(bar) - 2
		if available > 8 {
			msg := truncateText(m.message, available)
			bar += strings.Repeat(" ", max(1, m.width-lipgloss.Width(bar)-lipgloss.Width(msg))) +
				lipgloss.NewStyle().Foreground(yellow).Render(msg)
		}
	}
	return bar
}

func (m *Model) dashboardTabsView() string {
	labels := []string{"[S] START", "[R] RESULTS", "[C] SETTINGS", "[Q] QUIT"}
	if m.running {
		labels[0] = "[X] STOP"
	}
	parts := make([]string, len(labels))
	for i, label := range labels {
		style := lipgloss.NewStyle().Padding(0, 1).Foreground(dim)
		if i == m.selected {
			style = style.Foreground(ink).Background(lipgloss.Color("#176B78")).Bold(true)
		}
		parts[i] = style.Render(label)
	}
	return strings.Join(parts, " ")
}

func (m *Model) contextHints() string {
	switch m.screen {
	case history:
		if len(m.results) == 0 {
			return "Esc/h Dashboard"
		}
		return "↑/k ↓/j Select • Enter/l Open • Esc/h Dashboard"
	case resultDetail:
		return "Enter/Esc/h Back to Results"
	case settings:
		return "↑/k ↓/j Select • ←/h →/l Adjust • Enter Save • Esc Cancel"
	case confirmStop:
		return "Y/Enter Stop • N/Esc Cancel"
	default:
		return ""
	}
}

func (m *Model) compactView() string {
	state := "idle"
	if m.running {
		state = "recording"
	}
	return fmt.Sprintf("BATTBENCH\n%s\n%s\n\nTerminal: %dx%d\nResize to 60x24\n\n%s",
		m.breadcrumbText(), strings.ToUpper(state), m.width, m.height, m.message)
}

func (m *Model) breadcrumbText() string {
	return strings.Join(m.breadcrumbParts(), " › ")
}

func truncateText(value string, width int) string {
	if lipgloss.Width(value) <= width {
		return value
	}
	if width <= 3 {
		return strings.Repeat(".", max(0, width))
	}
	runes := []rune(value)
	for len(runes) > 0 && lipgloss.Width(string(runes)) > width-3 {
		runes = runes[:len(runes)-1]
	}
	return string(runes) + "..."
}

func renderPanel(title, content string, width, height int) string {
	width = max(4, width)
	height = max(3, height)
	titleStyle := lipgloss.NewStyle().Foreground(cyan).Bold(true)
	return panel.Width(width - 2).Height(height - 2).Render(titleStyle.Render(title) + "\n" + content)
}

func currentRate(samples []model.Sample, interval time.Duration) float64 {
	window := max(5*time.Minute, interval)
	if len(samples) < 2 {
		return 0
	}
	last := samples[len(samples)-1]
	cutoff := last.Time.Add(-window)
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
