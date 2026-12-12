package tui

import (
	"fmt"
	"strings"

	"github.com/NolanCotter/arrpilot/internal/config"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type Model struct {
	Config config.Config
	cursor int
	done   bool
	saved  bool
	err    error
}

// New builds a wizard over the full service catalog.
func New(c config.Config) Model { return Model{Config: c} }
func (m Model) Init() tea.Cmd   { return nil }

func (m Model) services() []config.NamedService {
	return m.Config.Services.List()
}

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
			if m.cursor < len(m.services())-1 {
				m.cursor++
			}
		case " ", "enter":
			m.toggle()
		case "s":
			m.saved = true
			m.done = true
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m *Model) toggle() {
	cur := m.Config.Services.List()[m.cursor]
	switch cur.ID {
	case "sonarr":
		m.Config.Services.Sonarr.Enabled = !m.Config.Services.Sonarr.Enabled
	case "radarr":
		m.Config.Services.Radarr.Enabled = !m.Config.Services.Radarr.Enabled
	case "prowlarr":
		m.Config.Services.Prowlarr.Enabled = !m.Config.Services.Prowlarr.Enabled
	case "qbittorrent":
		m.Config.Services.QBittorrent.Enabled = !m.Config.Services.QBittorrent.Enabled
	case "jellyfin":
		m.Config.Services.Jellyfin.Enabled = !m.Config.Services.Jellyfin.Enabled
	case "seerr":
		m.Config.Services.Seerr.Enabled = !m.Config.Services.Seerr.Enabled
	case "bazarr":
		m.Config.Services.Bazarr.Enabled = !m.Config.Services.Bazarr.Enabled
	case "lidarr":
		m.Config.Services.Lidarr.Enabled = !m.Config.Services.Lidarr.Enabled
	case "sabnzbd":
		m.Config.Services.SABnzbd.Enabled = !m.Config.Services.SABnzbd.Enabled
	case "plex":
		m.Config.Services.Plex.Enabled = !m.Config.Services.Plex.Enabled
	case "emby":
		m.Config.Services.Emby.Enabled = !m.Config.Services.Emby.Enabled
	case "requestrr":
		m.Config.Services.Requestrr.Enabled = !m.Config.Services.Requestrr.Enabled
	case "configarr":
		m.Config.Services.Configarr.Enabled = !m.Config.Services.Configarr.Enabled
	case "gluetun":
		m.Config.Services.Gluetun.Enabled = !m.Config.Services.Gluetun.Enabled
	case "caddy":
		m.Config.Services.Caddy.Enabled = !m.Config.Services.Caddy.Enabled
	case "homarr":
		m.Config.Services.Homarr.Enabled = !m.Config.Services.Homarr.Enabled
	}
}

func (m Model) View() string {
	title := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("86")).Render("ArrPilot · setup")
	var b strings.Builder
	b.WriteString(title + "\n\nSelect services (Space/Enter toggles)\n\n")
	for i, s := range m.services() {
		mark := "[ ]"
		if s.Service.Enabled {
			mark = "[x]"
		}
		pointer := " "
		if i == m.cursor {
			pointer = ">"
		}
		fmt.Fprintf(&b, "%s %s %-12s port %d\n", pointer, mark, s.DisplayName, s.Service.Port)
	}
	b.WriteString("\nS save configuration · Q quit\n")
	return b.String()
}

func (m Model) Completed() bool { return m.done }

// Saved reports whether the user chose to save (vs. quitting).
func (m Model) Saved() bool { return m.saved }
