package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Strip controls before adding styles. Names and commands came from a checkout.
func cleanSetup(s string) string {
	return strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return ' '
		}
		return r
	}, ansi.Strip(s))
}

func (m *guide) summary() []string {
	var names []string
	for _, check := range m.selected().Checks {
		names = append(names, check.Name)
	}
	path := "trib.yaml"
	if m.local {
		path = filepath.Join(".git", m.private.Name)
		if m.private.Root != filepath.Join(m.repo.Dir, ".git") {
			path = filepath.Join(m.private.Root, m.private.Name)
		}
	}
	hook := "unchanged"
	if m.installHook {
		hook = "add a pre-commit check to this clone"
	}
	lines := []string{"Checks     " + strings.Join(names, ", "), "Settings   " + path, "Git hooks  " + hook}
	if m.installAgents && !m.local {
		lines = append(lines, "Agents     "+strings.Join(m.pending, ", "))
	}
	if !m.local && m.prepareWatcher {
		lines = append(lines, "Watcher    prepare a repository for origin, leave it stopped")
	}
	if !m.head {
		lines = append(lines, "Make a first commit before running checks.")
	}
	if !m.local && m.private.Data != nil && m.project.Data == nil {
		lines = append(lines, "Review private commands and secrets before sharing.")
	}
	return lines
}

func (m *guide) View() tea.View {
	w, h := max(12, min(94, m.width-4)), max(6, m.height-2)
	accent := lipgloss.NewStyle().Bold(true)
	if os.Getenv("NO_COLOR") == "" {
		accent = accent.Foreground(lipgloss.Color("6"))
	}
	muted := lipgloss.NewStyle().Faint(true)
	strong := lipgloss.NewStyle().Bold(true)
	fit := func(s string) string { return ansi.Truncate(cleanSetup(s), w, "…") }
	title, hint := "", "↑↓ move   enter select   esc back   q quit"
	var lines []string
	focus := 0
	wrap := func(text string) {
		lines = append(lines, strings.Split(ansi.Wrap(cleanSetup(text), w, ""), "\n")...)
	}
	switch m.screen {
	case "start":
		title = "How would you like to use TRIB?"
		meta := []string{m.branch}
		if m.origin != "" {
			meta = append(meta, m.origin)
		} else {
			meta = append(meta, "no origin")
		}
		if m.hook != "" {
			meta = append(meta, m.hook+" hook")
		}
		if len(m.agents) > 0 {
			meta = append(meta, strings.Join(m.agents, ", "))
		}
		wrap(strings.Join(meta, "  ·  "))
		if m.source() != nil {
			title = "Manage project checks"
			if m.project.Data == nil {
				title = "Manage private checks"
			}
			wrap(count(len(m.checks), "check") + " in the first stage")
		} else {
			if len(m.checks) == 0 {
				wrap("No checks detected. Add the command you use to test this project.")
			} else {
				wrap("Found " + count(len(m.checks), "check") + ". Test staged changes and reuse passing results.")
			}
		}
		hint = "↑↓ move   enter select   esc cancel"
	case "checks":
		title = fmt.Sprintf("Choose checks   %d of %d", len(m.selected().Checks), len(m.checks))
		hint = "space toggle   a all   e edit   v view   enter next   esc back"
	case "workflow":
		title = "How should TRIB fit into your workflow?"
		if m.hook != "" {
			wrap("Keeping the existing " + m.hook + " hook.")
		}
		if m.local {
			wrap("Only this clone uses these checks. Push and open pull requests as usual.")
		}
		if !m.local && len(m.agents) > 0 {
			wrap("Found " + strings.Join(m.agents, ", "))
		}
		hint = "↑↓ move   space toggle   enter next   esc back"
	case "review":
		title = "Review setup"
		for _, line := range m.summary() {
			wrap(line)
		}
		wrap("No staging, commits or pushes during setup.")
	case "remove":
		title = "Remove private checks from all worktrees?"
		wrap(filepath.Join(m.private.Root, m.private.Name))
	case "inspect", "detail":
		title = "Configuration"
		data := m.yaml
		if len(m.history) > 0 && m.history[len(m.history)-1].screen == "start" {
			data = m.source()
		}
		if m.screen == "detail" {
			c := m.checks[m.history[len(m.history)-1].cursor]
			title = c.Name + "  ·  " + c.From
			data = []byte(c.Run)
		}
		for line := range strings.SplitSeq(strings.TrimSuffix(string(data), "\n"), "\n") {
			wrap(line)
		}
		hint = "↑↓ scroll   esc return"
	case "edit":
		title = "Add a check"
		if m.editing < len(m.checks) {
			title = "Edit a check"
		}
		lines = append(lines, "Name", m.name.View(), "", "Shell command")
		if m.command.Focused() {
			focus = len(lines)
		}
		lines = append(lines, strings.Split(m.command.View(), "\n")...)
		hint = "tab switch field   enter accept   esc discard"
	}
	if choices := m.choices(); len(choices) > 0 {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		for i, item := range choices {
			marker := "  "
			style := strong
			if i == m.cursor {
				focus = len(lines)
				marker = "› "
				style = accent
			}
			label := marker + item.title
			if m.screen == "checks" {
				if item.detail != "" {
					label += "  " + item.detail
				}
				lines = append(lines, style.Render(fit(label)))
				continue
			}
			lines = append(lines, style.Render(fit(label)))
			if item.detail != "" {
				for line := range strings.SplitSeq(ansi.Wordwrap(item.detail, w-2, ""), "\n") {
					lines = append(lines, muted.Render(fit("  "+line)))
				}
			}
			if h > 16 && len(choices) < 4 {
				lines = append(lines, "")
			}
		}
	}
	var foot []string
	if m.screen == "checks" && m.cursor < len(m.checks) {
		c := m.checks[m.cursor]
		if c.From != "" {
			foot = append(foot, muted.Render(fit("From "+c.From)))
		}
		if issue := checkWarning(c); issue != "" {
			foot = append(foot, fit(issue))
		}
	}
	if m.problem != "" {
		foot = append(foot, strong.Render(fit("! "+m.problem)))
	}
	if ansi.StringWidth(hint) > w {
		switch m.screen {
		case "checks":
			hint = "space toggle  e edit  ↵ next  esc back"
		case "workflow":
			hint = "space toggle  ↵ next  esc back"
		case "edit":
			hint = "tab field  ↵ accept  esc discard"
		case "inspect", "detail":
			hint = "↑↓ scroll  esc return"
		default:
			hint = "↑↓ move  ↵ select  esc back"
		}
	}
	foot = append(foot, muted.Render(fit(hint)))
	header := []string{accent.Render("TRIB") + "  " + muted.Render(ansi.Truncate(cleanSetup(filepath.Base(m.repo.Dir)), w-6, "…")), "", strong.Render(fit(title)), ""}
	if h < 13 {
		header = []string{strong.Render(fit(title))}
	}
	room := max(1, h-len(header)-len(foot)-1)
	start := min(max(0, focus-room+2), max(0, len(lines)-room))
	if m.screen == "inspect" || m.screen == "detail" {
		start = min(m.scroll, max(0, len(lines)-room))
	}
	lines = lines[start:min(len(lines), start+room)]
	result := append(header, lines...)
	result = append(result, "")
	result = append(result, foot...)
	v := tea.NewView(lipgloss.NewStyle().Padding(1, 2).Render(strings.Join(result, "\n")))
	v.AltScreen = true
	return v
}
