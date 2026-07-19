package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/sulte4/btStopwatch/internal/engine"
	"github.com/sulte4/btStopwatch/internal/model"
	"github.com/sulte4/btStopwatch/internal/store"
)

func TestDashboardFitsTerminalSizes(t *testing.T) {
	state := t.TempDir()
	power := t.TempDir()
	writeFakePower(t, power)
	st := store.New(state)
	m := New(engine.New(st, power), st, nil)

	for _, size := range []tea.WindowSizeMsg{{Width: 120, Height: 36}, {Width: 70, Height: 24}, {Width: 50, Height: 16}} {
		_, _ = m.Update(size)
		view := m.View()
		if !view.AltScreen {
			t.Fatal("expected alternate screen")
		}
		if got := lipgloss.Width(view.Content); got > size.Width {
			t.Errorf("%dx%d render width = %d", size.Width, size.Height, got)
		}
		if got := lipgloss.Height(view.Content); got > size.Height {
			t.Errorf("%dx%d render height = %d", size.Width, size.Height, got)
		}
	}
}

func TestDashboardWithSamplesShowsAxesAndFits(t *testing.T) {
	st := store.New(t.TempDir())
	power := t.TempDir()
	writeFakePower(t, power)
	start := time.Date(2026, 7, 19, 10, 0, 0, 0, time.Local)
	session := model.Session{ID: "active", StartedAt: start, StartCapacity: 100, Interval: time.Minute, RapidThresholdPerHour: 20}
	if err := st.SaveActive(session); err != nil {
		t.Fatal(err)
	}
	for i, capacity := range []float64{100, 90, 75} {
		if err := st.AppendSample(session.ID, model.Sample{Time: start.Add(time.Duration(i) * time.Minute), Capacity: capacity}); err != nil {
			t.Fatal(err)
		}
	}
	m := New(engine.New(st, power), st, nil)
	for _, size := range []tea.WindowSizeMsg{{Width: 120, Height: 36}, {Width: 70, Height: 24}} {
		_, _ = m.Update(size)
		view := m.View()
		if !strings.Contains(view.Content, "100%") || !strings.Contains(view.Content, "start 10:00:00") {
			t.Errorf("%dx%d dashboard missing graph axes", size.Width, size.Height)
		}
		if got := lipgloss.Width(view.Content); got > size.Width {
			t.Errorf("%dx%d render width = %d", size.Width, size.Height, got)
		}
		if got := lipgloss.Height(view.Content); got > size.Height {
			t.Errorf("%dx%d render height = %d", size.Width, size.Height, got)
		}
	}

	result := model.Result{Session: session, EndedAt: start.Add(2 * time.Minute), EndCapacity: 75, Duration: 2 * time.Minute, EndReason: model.EndManual, Samples: m.samples}
	m.result, m.screen = &result, resultDetail
	for _, size := range []tea.WindowSizeMsg{{Width: 120, Height: 36}, {Width: 70, Height: 24}} {
		_, _ = m.Update(size)
		view := m.View()
		if got := lipgloss.Width(view.Content); got > size.Width {
			t.Errorf("%dx%d result width = %d", size.Width, size.Height, got)
		}
		if got := lipgloss.Height(view.Content); got > size.Height {
			t.Errorf("%dx%d result height = %d", size.Width, size.Height, got)
		}
	}
}

func TestIntervalSettingUsesPresets(t *testing.T) {
	m := &Model{config: model.DefaultConfig()}
	m.adjustSetting(1)
	if m.config.Interval != 2*time.Minute {
		t.Fatalf("next interval = %s, want 2m", m.config.Interval)
	}
	for range 20 {
		m.adjustSetting(1)
	}
	if m.config.Interval != 10*time.Minute {
		t.Fatalf("maximum interval = %s, want 10m", m.config.Interval)
	}
}

func TestCompactViewForSmallTerminal(t *testing.T) {
	st := store.New(t.TempDir())
	power := t.TempDir()
	writeFakePower(t, power)
	m := New(engine.New(st, power), st, nil)
	m.screen = settings
	_, _ = m.Update(tea.WindowSizeMsg{Width: 40, Height: 10})
	view := m.View()
	if got := lipgloss.Width(view.Content); got > 40 {
		t.Fatalf("compact width = %d", got)
	}
	if !strings.Contains(view.Content, "Dashboard › Settings") {
		t.Fatal("compact view does not show the current location")
	}
}

func TestScreenBreadcrumbsAndContextHints(t *testing.T) {
	m := newTestModel(t)
	m.results = []model.Result{{Session: model.Session{ID: "saved-result"}}}
	m.result = &m.results[0]

	tests := []struct {
		name       string
		screen     screen
		breadcrumb string
		hint       string
	}{
		{name: "dashboard", screen: dashboard, breadcrumb: "Dashboard", hint: "[S] START"},
		{name: "results", screen: history, breadcrumb: "Dashboard › Results", hint: "Enter/l Open"},
		{name: "result detail", screen: resultDetail, breadcrumb: "Dashboard › Results › Detail", hint: "Back to Results"},
		{name: "settings", screen: settings, breadcrumb: "Dashboard › Settings", hint: "Enter Save"},
		{name: "confirm stop", screen: confirmStop, breadcrumb: "Dashboard › Stop Test", hint: "Y/Enter Stop"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m.screen = tt.screen
			if got := m.breadcrumbText(); got != tt.breadcrumb {
				t.Fatalf("breadcrumb = %q, want %q", got, tt.breadcrumb)
			}
			view := m.View().Content
			if !strings.Contains(view, tt.hint) {
				t.Fatalf("view does not contain contextual hint %q", tt.hint)
			}
			if tt.screen != dashboard && strings.Contains(view, "[S] START") {
				t.Fatal("nested screen still shows dashboard tabs")
			}
		})
	}
}

func TestEmptyResultsOnlyOffersBackNavigation(t *testing.T) {
	m := newTestModel(t)
	m.screen = history
	m.results = nil

	view := m.View().Content
	if !strings.Contains(view, "No completed battery tests yet") {
		t.Fatal("empty results guidance is missing")
	}
	if strings.Contains(view, "Enter/l Open") {
		t.Fatal("empty results should not advertise opening a result")
	}
	if !strings.Contains(view, "Esc/h Dashboard") {
		t.Fatal("empty results should show how to return to the dashboard")
	}
}

func TestContextualVimNavigation(t *testing.T) {
	m := newTestModel(t)

	_, _ = m.handleKey("h")
	if m.selected != 3 {
		t.Fatalf("dashboard h selection = %d, want 3", m.selected)
	}
	_, _ = m.handleKey("l")
	if m.selected != 0 {
		t.Fatalf("dashboard l selection = %d, want 0", m.selected)
	}

	m.screen = history
	m.results = []model.Result{
		{Session: model.Session{ID: "first"}},
		{Session: model.Session{ID: "second"}},
	}
	_, _ = m.handleKey("j")
	if m.selected != 1 {
		t.Fatalf("results j selection = %d, want 1", m.selected)
	}
	_, _ = m.handleKey("k")
	_, _ = m.handleKey("l")
	if m.screen != resultDetail || m.result == nil || m.result.Session.ID != "first" {
		t.Fatal("results l did not open the selected result")
	}
	_, _ = m.handleKey("h")
	if m.screen != history || m.selected != 0 {
		t.Fatal("result detail h did not return to the preserved results selection")
	}
	_, _ = m.handleKey("h")
	if m.screen != dashboard || m.selected != 0 {
		t.Fatal("results h did not return to the dashboard")
	}

	m.screen = settings
	m.setting = 0
	_, _ = m.handleKey("j")
	if m.setting != 1 {
		t.Fatalf("settings j selection = %d, want 1", m.setting)
	}
	threshold := m.config.RapidThresholdPerHour
	_, _ = m.handleKey("l")
	if m.config.RapidThresholdPerHour != threshold+5 {
		t.Fatalf("settings l threshold = %.0f, want %.0f", m.config.RapidThresholdPerHour, threshold+5)
	}
}

func TestEveryScreenFitsSupportedTerminalSizes(t *testing.T) {
	m := newTestModel(t)
	start := time.Date(2026, 7, 19, 10, 0, 0, 0, time.Local)
	result := model.Result{
		Session: model.Session{ID: "saved-result", StartedAt: start, StartCapacity: 100, Interval: time.Minute},
		EndedAt: start.Add(time.Hour), EndCapacity: 80, Duration: time.Hour,
	}
	m.results = []model.Result{result}
	m.result = &result

	for _, current := range []screen{dashboard, history, resultDetail, settings, confirmStop} {
		m.screen = current
		for _, size := range []tea.WindowSizeMsg{{Width: 120, Height: 36}, {Width: 70, Height: 24}, {Width: 60, Height: 24}} {
			_, _ = m.Update(size)
			view := m.View().Content
			if got := lipgloss.Width(view); got > size.Width {
				t.Errorf("screen %d at %dx%d width = %d", current, size.Width, size.Height, got)
			}
			if got := lipgloss.Height(view); got > size.Height {
				t.Errorf("screen %d at %dx%d height = %d", current, size.Width, size.Height, got)
			}
		}
	}
}

func newTestModel(t *testing.T) *Model {
	t.Helper()
	st := store.New(t.TempDir())
	power := t.TempDir()
	writeFakePower(t, power)
	m := New(engine.New(st, power), st, nil)
	_, _ = m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	return m
}

func writeFakePower(t *testing.T, root string) {
	t.Helper()
	for name, files := range map[string]map[string]string{
		"BAT0": {"type": "Battery\n", "capacity": "75\n", "status": "Discharging\n", "power_now": "8000000\n"},
		"AC":   {"type": "Mains\n", "online": "0\n"},
	} {
		dir := filepath.Join(root, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for file, value := range files {
			if err := os.WriteFile(filepath.Join(dir, file), []byte(value), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
}
