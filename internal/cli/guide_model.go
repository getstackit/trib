package cli

import (
	"slices"
	"strings"

	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/getstackit/trib/internal/config"
	"github.com/getstackit/trib/internal/setup"
)

type guide struct {
	setupInfo
	width, height                               int
	screen, action, problem                     string
	cursor, scroll                              int
	history                                     []guideStep
	local, editable, installHook, installAgents bool
	prepareWatcher                              bool
	checks                                      []setup.Check
	enabled                                     []bool
	yaml                                        []byte
	name                                        textinput.Model
	command                                     textarea.Model
	editing                                     int
}

type guideStep struct {
	screen string
	cursor int
}

func (m *guide) settings() setup.Settings {
	if m.local {
		return m.private
	}
	return m.project
}

func (m *guide) Init() tea.Cmd { return nil }

func (m *guide) next(screen string) {
	m.history = append(m.history, guideStep{m.screen, m.cursor})
	m.screen, m.cursor, m.scroll, m.problem = screen, 0, 0, ""
}

func (m *guide) back() tea.Cmd {
	if len(m.history) == 0 {
		return tea.Quit
	}
	last := m.history[len(m.history)-1]
	m.history = m.history[:len(m.history)-1]
	m.screen, m.cursor, m.scroll, m.problem = last.screen, last.cursor, 0, ""
	if m.screen == "start" {
		m.local = m.project.Data == nil
		m.installAgents, m.installHook, m.prepareWatcher = false, false, false
		if m.source() != nil {
			m.resetChecks()
		}
	}
	return nil
}

func (m *guide) resetChecks() {
	m.checks = slices.Clone(m.original)
	m.enabled = make([]bool, len(m.checks))
	for i := range m.enabled {
		m.enabled[i] = true
	}
}

func (m *guide) selected() setup.Draft {
	var d setup.Draft
	for i, c := range m.checks {
		if m.enabled[i] {
			d.Checks = append(d.Checks, c)
		}
	}
	return d
}

type guideChoice struct{ id, title, detail string }

func (m *guide) choices() []guideChoice {
	var rows []guideChoice
	add := func(id, title, detail string) { rows = append(rows, guideChoice{id, title, detail}) }
	switch m.screen {
	case "start":
		if m.project.Data == nil && m.private.Data == nil {
			add("private", "Try it myself", "Keep checks in this clone and its worktrees.")
			add("project", "Set up this project", "Create a trib.yaml to review with the team.")
		} else {
			if m.editable {
				add("checks", "Review or edit checks", "Choose commands for staged changes.")
			} else {
				add("inspect", "View configuration", "Edit custom settings in the original file.")
			}
			add("workflow", "Check and configure integrations", "Try checks or change how you use Git and agents.")
			if m.private.Data != nil && m.project.Data == nil {
				add("share", "Share my checks with the team", "Copy the private file to trib.yaml for review.")
			}
			add("health", "Check project health", "Inspect tools, configuration and hooks.")
			if m.private.Data != nil {
				add("remove", "Remove private settings", "Keep project files and Git hooks.")
			}
		}
	case "checks":
		for i, c := range m.checks {
			add("toggle", mark(m.enabled[i])+c.Name, setup.FirstLine(c.Run))
		}
		add("add", "+ Add a check", "")
	case "workflow":
		add("continue", "Continue to review", "Use trib check or trib commit at any time.")
		if m.hook == "" {
			add("hook", mark(m.installHook)+"Check on git commit", "Install only a pre-commit hook in this clone.")
		}
		if !m.local && len(m.pending) > 0 {
			add("agents", mark(m.installAgents)+"Add instructions for coding agents", "Add missing TRIB skills to the project.")
		}
		if !m.local && m.origin != "" {
			add("watcher", mark(m.prepareWatcher)+"Prepare a watcher repository", "Set up a separate repository without starting a service.")
		}
	case "review":
		add("save", "Finish setup", "Save without running commands.")
		if m.head {
			add("run", "Finish and run checks", "Run the selected commands on staged files.")
		}
		add("inspect", "View configuration", "")
	case "remove":
		add("back", "Keep private settings", "")
		add("delete", "Remove private settings", "This cannot be undone.")
	}
	return rows
}

func mark(on bool) string {
	if on {
		return "[x] "
	}
	return "[ ] "
}

func (m *guide) review() {
	var err error
	if m.editable {
		d := m.selected()
		if len(d.Checks) == 0 {
			m.problem = "Select at least one check."
			return
		}
		m.yaml, err = d.YAML()
	} else {
		m.yaml = m.source()
	}
	if err != nil {
		m.problem = err.Error()
		return
	}
	m.next("review")
}

func (m *guide) source() []byte {
	if m.project.Data != nil {
		return m.project.Data
	}
	return m.private.Data
}

func (m *guide) choose(id string) tea.Cmd {
	switch id {
	case "private", "project":
		m.local = id == "private"
		m.next("checks")
		if len(m.checks) == 0 {
			return m.edit(0)
		}
	case "share":
		m.local = false
		m.next("workflow")
	case "workflow", "checks":
		m.local = m.project.Data == nil
		m.next(id)
	case "toggle":
		m.enabled[m.cursor] = !m.enabled[m.cursor]
	case "add":
		return m.edit(len(m.checks))
	case "hook":
		m.installHook = !m.installHook
	case "agents":
		m.installAgents = !m.installAgents
	case "watcher":
		m.prepareWatcher = !m.prepareWatcher
	case "remove", "inspect":
		m.next(id)
	case "back":
		return m.back()
	case "save", "run", "health", "delete":
		if id == "delete" {
			id = "remove"
		}
		m.action = id
		return tea.Quit
	}
	return nil
}

func (m *guide) edit(i int) tea.Cmd {
	m.editing = i
	m.next("edit")
	m.name = textinput.New()
	m.name.Prompt = "  "
	m.name.Placeholder = "e.g. test"
	m.command = textarea.New()
	m.command.Prompt = "  "
	m.command.Placeholder = "Command to run from the repository root"
	m.command.ShowLineNumbers = false
	m.command.MaxHeight = 0
	m.sizeEditor()
	if len(m.checks) == 0 {
		m.name.SetValue("test")
		return m.command.Focus()
	}
	if i < len(m.checks) {
		c := m.checks[i]
		m.name.SetValue(c.Name)
		m.command.SetValue(c.Run)
	}
	return m.name.Focus()
}

func (m *guide) sizeEditor() {
	m.name.SetWidth(max(6, m.width-10))
	m.command.SetWidth(max(10, min(84, m.width-6)))
	m.command.SetHeight(max(2, min(7, m.height-13)))
}

func (m *guide) saveEdit() {
	name, run := strings.TrimSpace(m.name.Value()), strings.TrimSpace(m.command.Value())
	if !config.ValidName(name) {
		m.problem = "Use a lowercase letter or number first, then a-z, 0-9, - or _."
		return
	}
	if run == "" {
		m.problem = "Enter a command."
		return
	}
	for i, c := range m.checks {
		if i != m.editing && (name == c.Name || run == c.Run) {
			m.problem = "That name or command already exists."
			return
		}
	}
	c := setup.Check{Name: name, Run: run, From: "custom command"}
	if m.editing == len(m.checks) {
		m.checks = append(m.checks, c)
		m.enabled = append(m.enabled, true)
	} else {
		old := m.checks[m.editing]
		if run == strings.TrimSpace(old.Run) {
			c = old
			c.Name = name
		}
		m.checks[m.editing], m.enabled[m.editing] = c, true
	}
	m.back()
	m.cursor = m.editing
}

func (m *guide) editor(msg tea.Msg) tea.Cmd {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		switch k.String() {
		case "esc":
			return m.back()
		case "enter":
			if m.command.Focused() {
				m.saveEdit()
				return nil
			}
			fallthrough
		case "tab", "shift+tab":
			if m.name.Focused() {
				m.name.Blur()
				return m.command.Focus()
			}
			m.command.Blur()
			return m.name.Focus()
		}
	}
	var cmd tea.Cmd
	if m.name.Focused() {
		m.name, cmd = m.name.Update(msg)
	} else {
		m.command, cmd = m.command.Update(msg)
	}
	return cmd
}

func (m *guide) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		m.width, m.height = size.Width, size.Height
		if m.screen == "edit" {
			m.sizeEditor()
		}
		return m, nil
	}
	k, pressed := msg.(tea.KeyPressMsg)
	if pressed {
		m.problem = ""
		if k.String() == "ctrl+c" {
			return m, tea.Quit
		}
	}
	if m.screen == "edit" {
		return m, m.editor(msg)
	}
	if !pressed {
		return m, nil
	}
	switch k.String() {
	case "q":
		return m, tea.Quit
	case "esc", "left", "backspace":
		return m, m.back()
	}
	if m.screen == "inspect" || m.screen == "detail" {
		switch k.String() {
		case "up", "k":
			m.scroll = max(0, m.scroll-1)
		case "down", "j":
			m.scroll++
		case "enter":
			return m, m.back()
		}
		return m, nil
	}
	rows := m.choices()
	switch k.String() {
	case "down", "j", "tab":
		m.cursor = (m.cursor + 1) % len(rows)
	case "up", "k", "shift+tab":
		m.cursor = (m.cursor + len(rows) - 1) % len(rows)
	case "space", " ":
		if slices.Contains([]string{"toggle", "hook", "agents", "watcher", "add"}, rows[m.cursor].id) {
			return m, m.choose(rows[m.cursor].id)
		}
	case "enter", "right":
		if m.screen == "checks" && rows[m.cursor].id != "add" {
			if len(m.selected().Checks) == 0 {
				m.problem = "Select a check with Space or add one."
			} else {
				m.next("workflow")
			}
		} else if m.screen == "workflow" {
			m.review()
		} else {
			return m, m.choose(rows[m.cursor].id)
		}
	case "a":
		if m.screen == "checks" {
			all := slices.Contains(m.enabled, false)
			for i := range m.enabled {
				m.enabled[i] = all
			}
		}
	case "e":
		if m.screen == "checks" {
			return m, m.edit(m.cursor)
		}
	case "v":
		if m.screen == "checks" && m.cursor < len(m.checks) {
			m.next("detail")
		}
	}
	return m, nil
}
