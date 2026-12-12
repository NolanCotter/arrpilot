package tui

import (
	"testing"

	"github.com/NolanCotter/arrpilot/internal/config"
	tea "github.com/charmbracelet/bubbletea"
)

func key(s string) tea.KeyMsg {
	switch s {
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	case "up":
		return tea.KeyMsg{Type: tea.KeyUp}
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "space":
		return tea.KeyMsg{Type: tea.KeySpace}
	case "s":
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}}
	default:
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
	}
}

func TestToggleExtendedServiceAndSave(t *testing.T) {
	m := New(config.Default())
	// Move down to Jellyfin (index 4) and toggle it on.
	for i := 0; i < 4; i++ {
		next, _ := m.Update(key("down"))
		m = next.(Model)
	}
	next, _ := m.Update(key("space"))
	m = next.(Model)
	if !m.Config.Services.Jellyfin.Enabled {
		t.Fatal("expected jellyfin enabled after toggle")
	}
	next, _ = m.Update(key("s"))
	m = next.(Model)
	if !m.Completed() || !m.Saved() {
		t.Fatal("expected completed+saved after pressing s")
	}
}

func TestCursorClampsAtCatalogBounds(t *testing.T) {
	m := New(config.Default())
	next, _ := m.Update(key("up"))
	m = next.(Model)
	if m.cursor != 0 {
		t.Fatalf("cursor moved above 0: %d", m.cursor)
	}
	for i := 0; i < 100; i++ {
		next, _ := m.Update(key("down"))
		m = next.(Model)
	}
	if m.cursor != len(m.services())-1 {
		t.Fatalf("cursor beyond catalog: %d", m.cursor)
	}
}
