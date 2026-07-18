package tui

import (
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/sulte4/btStopwatch/internal/engine"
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

func TestCompactViewForSmallTerminal(t *testing.T) {
	st := store.New(t.TempDir())
	power := t.TempDir()
	writeFakePower(t, power)
	m := New(engine.New(st, power), st, nil)
	_, _ = m.Update(tea.WindowSizeMsg{Width: 40, Height: 10})
	view := m.View()
	if got := lipgloss.Width(view.Content); got > 40 {
		t.Fatalf("compact width = %d", got)
	}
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
