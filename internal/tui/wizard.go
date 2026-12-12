package tui

import (
	"fmt"
	"github.com/NolanCotter/arrpilot/internal/config"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type Model struct {
	Config config.Config
	cursor int
	done   bool
	err    error
}

func New(c config.Config) Model { return Model{Config: c} }
func (m Model) Init() tea.Cmd   { return nil }
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if k, ok := msg.(tea.KeyMsg); ok {
		switch k.String() {
		case "q", "ctrl+c":
			m.done = true
			return m, tea.Quit
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < 3 {
				m.cursor++
			}
		case " ", "enter":
			m.toggle()
		case "s":
			m.done = true
			return m, tea.Quit
		}
	}
	return m, nil
}
func (m *Model) toggle() {
	switch m.cursor {
	case 0:
		m.Config.Services.Sonarr.Enabled = !m.Config.Services.Sonarr.Enabled
	case 1:
		m.Config.Services.Radarr.Enabled = !m.Config.Services.Radarr.Enabled
	case 2:
		m.Config.Services.Prowlarr.Enabled = !m.Config.Services.Prowlarr.Enabled
	case 3:
		m.Config.Services.QBittorrent.Enabled = !m.Config.Services.QBittorrent.Enabled
	}
}
func (m Model) View() string {
	title := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("86")).Render("ArrPilot · Phase 1 setup")
	lines := []string{"Sonarr", "Radarr", "Prowlarr", "qBittorrent"}
	body := ""
	for i, name := range lines {
		mark := "[ ]"
		enabled := []bool{m.Config.Services.Sonarr.Enabled, m.Config.Services.Radarr.Enabled, m.Config.Services.Prowlarr.Enabled, m.Config.Services.QBittorrent.Enabled}[i]
		if enabled {
			mark = "[x]"
		}
		pointer := " "
		if i == m.cursor {
			pointer = ">"
		}
		body += fmt.Sprintf("%s %s %s\n", pointer, mark, name)
	}
	return title + "\n\nSelect services (Space/Enter toggles)\n\n" + body + "\nS save configuration · Q quit\n"
}
func (m Model) Completed() bool { return m.done }
