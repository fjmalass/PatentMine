package keyring

import (
	"bytes"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"patentmine/internal/secretout"
)

type lineInput struct {
	value       string
	placeholder string
	hidden      bool
}

func (l *lineInput) SetValue(v string) { l.value = v }
func (l lineInput) Value() string      { return l.value }

func (l *lineInput) Update(msg tea.KeyMsg) {
	switch msg.Type {
	case tea.KeyBackspace, tea.KeyDelete:
		r := []rune(l.value)
		if len(r) > 0 {
			l.value = string(r[:len(r)-1])
		}
	case tea.KeyRunes, tea.KeySpace:
		l.value += string(msg.Runes)
	}
}

func (l lineInput) View() string {
	if l.value == "" {
		return styleMuted.Render(l.placeholder) + "▌"
	}
	if l.hidden {
		return strings.Repeat("•", len([]rune(l.value))) + "▌"
	}
	return l.value + "▌"
}

type tuiMode int

const (
	modeList tuiMode = iota
	modeSetValue1
	modeSetValue2
	modeSetExpiry
	modeEditExpiry
	modeConfirmRetire
	modeHistory
	modeCheck
)

// TUIModel is a controller-only Bubble Tea interface for managing the
// PatentMine keyring. Secret values are never displayed on screen.
type TUIModel struct {
	credsDir string
	file     *File
	existed  bool
	specs    []EntrySpec
	cursor   int
	mode     tuiMode

	input       lineInput
	pendingVal  string
	statusMsg   string
	statusIsErr bool

	changes  []ChangeRecord
	findings []Finding
	width    int
	height   int
}

// NewTUIModel loads the controller keyring from credsDir and initializes the
// Bubble Tea model.
func NewTUIModel(credsDir string) (TUIModel, error) {
	m := TUIModel{
		credsDir: credsDir,
		specs:    Registry(),
	}
	if err := m.reload(); err != nil {
		return TUIModel{}, err
	}
	return m, nil
}

// RunTUI starts the interactive controller keyring TUI.
func RunTUI(credsDir string) error {
	m, err := NewTUIModel(credsDir)
	if err != nil {
		return err
	}
	_, err = tea.NewProgram(m, tea.WithAltScreen()).Run()
	return err
}

func (m *TUIModel) reload() error {
	f, existed, err := LoadOrEmpty(KeyringPath(m.credsDir))
	if err != nil {
		return err
	}
	m.file = f
	m.existed = existed
	return nil
}

func (m TUIModel) selectedSpec() EntrySpec {
	if len(m.specs) == 0 {
		return EntrySpec{}
	}
	if m.cursor < 0 {
		return m.specs[0]
	}
	if m.cursor >= len(m.specs) {
		return m.specs[len(m.specs)-1]
	}
	return m.specs[m.cursor]
}

func (m TUIModel) Init() tea.Cmd { return nil }

func (m TUIModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		if m.mode != modeList {
			return m.updateModal(msg)
		}
		return m.updateList(msg)
	}
	return m, nil
}

func (m TUIModel) updateList(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q":
		return m, tea.Quit
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "j":
		if m.cursor < len(m.specs)-1 {
			m.cursor++
		}
	case "g":
		m.cursor = 0
	case "G":
		if len(m.specs) > 0 {
			m.cursor = len(m.specs) - 1
		}
	case "r":
		if err := m.reload(); err != nil {
			m.setErr(err.Error())
		} else {
			m.setOK("Reloaded controller keyring")
		}
	case "s", "enter":
		spec := m.selectedSpec()
		m.mode = modeSetValue1
		m.pendingVal = ""
		m.input = newSecretInput("Enter new value for " + spec.Name)
		m.statusMsg = ""
		return m, nil
	case "e":
		spec := m.selectedSpec()
		if _, ok := m.file.Primary(spec.Name); !ok {
			m.setErr(spec.Name + " has no primary value yet (press s to set)")
			return m, nil
		}
		m.mode = modeEditExpiry
		m.input = newPlainInput("YYYY-MM-DD, 30d, 6mo, 1y, or never", spec.DefaultLifetime)
		m.statusMsg = ""
		return m, nil
	case "c":
		spec := m.selectedSpec()
		v, ok := m.file.Primary(spec.Name)
		if !ok {
			m.setErr(spec.Name + " has no primary value to copy")
			return m, nil
		}
		var buf bytes.Buffer
		if err := secretout.Deliver(&buf, spec.Name, v.Value, false, ""); err != nil {
			m.setErr("clipboard unavailable: " + err.Error())
		} else {
			m.setOK(fmt.Sprintf("Copied %s (key_id=%s) to clipboard — auto-clears in 45s", spec.Name, v.KeyID))
		}
	case "x":
		spec := m.selectedSpec()
		if _, ok := m.file.Primary(spec.Name); !ok {
			m.setErr(spec.Name + " has no primary value to retire")
			return m, nil
		}
		m.mode = modeConfirmRetire
		m.input = newPlainInput("Type "+spec.Name+" to confirm retire", "")
		m.statusMsg = ""
		return m, nil
	case "h":
		changes, err := ReadChanges(m.credsDir)
		if err != nil {
			m.setErr(err.Error())
			return m, nil
		}
		m.changes = changes
		m.mode = modeHistory
	case "v":
		findings, err := Check(m.credsDir, time.Now().UTC())
		if err != nil {
			m.setErr(err.Error())
			return m, nil
		}
		m.findings = findings
		m.mode = modeCheck
	}
	return m, nil
}

func (m TUIModel) updateModal(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.mode == modeHistory || m.mode == modeCheck {
		switch msg.String() {
		case "esc", "q", "enter", "h", "v":
			m.mode = modeList
		}
		return m, nil
	}

	if msg.String() == "esc" {
		m.mode = modeList
		m.pendingVal = ""
		m.setOK("Cancelled")
		return m, nil
	}

	if msg.String() == "enter" {
		val := strings.TrimSpace(m.input.Value())
		spec := m.selectedSpec()
		now := time.Now().UTC()

		switch m.mode {
		case modeSetValue1:
			if val == "" {
				m.setErr("Value cannot be empty")
				return m, nil
			}
			m.pendingVal = val
			m.mode = modeSetValue2
			m.input = newSecretInput("Confirm value for " + spec.Name)
			m.statusMsg = ""
			return m, nil

		case modeSetValue2:
			if val != m.pendingVal {
				m.pendingVal = ""
				m.mode = modeList
				m.setErr("Values did not match — nothing was written")
				return m, nil
			}
			m.mode = modeSetExpiry
			m.input = newPlainInput("YYYY-MM-DD, 30d, 6mo, 1y, or never", spec.DefaultLifetime)
			m.statusMsg = ""
			return m, nil

		case modeSetExpiry:
			if val == "" {
				val = spec.DefaultLifetime
			}
			before, after, err := m.file.SetValue(spec.Name, m.pendingVal, val, now)
			m.pendingVal = ""
			if err != nil {
				m.mode = modeList
				m.setErr(err.Error())
				return m, nil
			}
			rec := ChangeRecord{
				Timestamp:    now.Truncate(time.Second),
				Entry:        spec.Name,
				Action:       "added",
				KeyIDAfter:   after.KeyID,
				ExpiresAfter: after.Expires,
				Command:      "ctl-secrets tui",
			}
			if before != nil {
				rec.Action = "rotated"
				rec.KeyIDBefore = before.KeyID
				rec.ExpiresBefore = before.Expires
			}
			if err := Save(m.credsDir, m.file, rec); err != nil {
				m.mode = modeList
				m.setErr(err.Error())
				return m, nil
			}
			_ = m.reload()
			m.mode = modeList
			m.setOK(fmt.Sprintf("Saved %s (%s, key_id=%s, expires=%s)", spec.Name, rec.Action, after.KeyID, after.Expires))
			return m, nil

		case modeEditExpiry:
			oldExp, newExp, kid, err := m.file.SetExpiry(spec.Name, val, now)
			if err != nil {
				m.mode = modeList
				m.setErr(err.Error())
				return m, nil
			}
			rec := ChangeRecord{
				Timestamp:     now.Truncate(time.Second),
				Entry:         spec.Name,
				Action:        "expiry",
				KeyIDBefore:   kid,
				KeyIDAfter:    kid,
				ExpiresBefore: oldExp,
				ExpiresAfter:  newExp,
				Command:       "ctl-secrets tui",
			}
			if err := Save(m.credsDir, m.file, rec); err != nil {
				m.mode = modeList
				m.setErr(err.Error())
				return m, nil
			}
			_ = m.reload()
			m.mode = modeList
			m.setOK(fmt.Sprintf("Updated expiry for %s (%s -> %s)", spec.Name, dashOr(oldExp), newExp))
			return m, nil

		case modeConfirmRetire:
			if val != spec.Name {
				m.mode = modeList
				m.setErr("Confirmation did not match entry name — nothing was retired")
				return m, nil
			}
			retired, err := m.file.RetirePrimary(spec.Name)
			if err != nil {
				m.mode = modeList
				m.setErr(err.Error())
				return m, nil
			}
			rec := ChangeRecord{
				Timestamp:     now.Truncate(time.Second),
				Entry:         spec.Name,
				Action:        "retired",
				KeyIDBefore:   retired.KeyID,
				ExpiresBefore: retired.Expires,
				Command:       "ctl-secrets tui",
			}
			if err := Save(m.credsDir, m.file, rec); err != nil {
				m.mode = modeList
				m.setErr(err.Error())
				return m, nil
			}
			_ = m.reload()
			m.mode = modeList
			m.setOK(fmt.Sprintf("Retired primary version of %s (key_id=%s)", spec.Name, retired.KeyID))
			return m, nil
		}
	}

	m.input.Update(msg)
	return m, nil
}

func (m *TUIModel) setOK(s string) {
	m.statusMsg = s
	m.statusIsErr = false
}

func (m *TUIModel) setErr(s string) {
	m.statusMsg = s
	m.statusIsErr = true
}

func newSecretInput(placeholder string) lineInput {
	return lineInput{placeholder: placeholder, hidden: true}
}

func newPlainInput(placeholder, initial string) lineInput {
	return lineInput{placeholder: placeholder, value: initial}
}

var (
	styleHeader   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#3d8bfd"))
	styleMuted    = lipgloss.NewStyle().Foreground(lipgloss.Color("#8b9cb3"))
	styleSelected = lipgloss.NewStyle().Bold(true).Background(lipgloss.Color("#243044")).Foreground(lipgloss.Color("#e7ecf3"))
	styleOK       = lipgloss.NewStyle().Foreground(lipgloss.Color("#3fb950"))
	styleWarn     = lipgloss.NewStyle().Foreground(lipgloss.Color("#d29922"))
	styleErr      = lipgloss.NewStyle().Foreground(lipgloss.Color("#e5534b"))
	styleBox      = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("#3d8bfd")).Padding(1, 2)
)

func (m TUIModel) View() string {
	var b strings.Builder

	b.WriteString(styleHeader.Render("PatentMine Controller Keyring (ctl-only)"))
	b.WriteString("\n")
	pathLabel := KeyringPath(m.credsDir)
	if !m.existed {
		pathLabel += " (not created yet)"
	}
	b.WriteString(styleMuted.Render(pathLabel))
	b.WriteString("\n\n")

	switch m.mode {
	case modeHistory:
		b.WriteString(styleHeader.Render("Change History (newest first — redacted, never secret values)") + "\n\n")
		if len(m.changes) == 0 {
			b.WriteString(styleMuted.Render("No keyring changes recorded yet.\n"))
		} else {
			limit := min(len(m.changes), 20)
			for _, c := range m.changes[:limit] {
				b.WriteString(fmt.Sprintf("%s  %-24s %-8s key:%s->%s  exp:%s->%s\n",
					c.Timestamp.Format("2006-01-02 15:04Z"),
					c.Entry, c.Action,
					dashOr(c.KeyIDBefore), dashOr(c.KeyIDAfter),
					dashOr(c.ExpiresBefore), dashOr(c.ExpiresAfter)))
			}
		}
		b.WriteString("\n" + styleMuted.Render("[esc / enter / q] back"))
		return b.String()

	case modeCheck:
		b.WriteString(styleHeader.Render("Keyring Health Check (permissions, hashes, expiry)") + "\n\n")
		if len(m.findings) == 0 {
			b.WriteString(styleOK.Render("OK: controller keyring passed all checks.\n"))
		} else {
			for _, f := range m.findings {
				line := fmt.Sprintf("%-5s %-24s %s", strings.ToUpper(string(f.Severity)), f.Entry, f.Message)
				if f.Severity == SeverityError {
					b.WriteString(styleErr.Render(line) + "\n")
				} else {
					b.WriteString(styleWarn.Render(line) + "\n")
				}
			}
		}
		b.WriteString("\n" + styleMuted.Render("[esc / enter / q] back"))
		return b.String()
	}

	// Main table
	now := time.Now().UTC()
	header := fmt.Sprintf("  %-24s %-9s %-8s %-10s %-11s %-11s %-12s %s",
		"ENTRY", "CATEGORY", "STATUS", "KEY_ID", "CREATED", "EXPIRES", "STATE", "VER")
	b.WriteString(styleMuted.Render(header) + "\n")

	for i, spec := range m.specs {
		status := "missing"
		kid, created, expires, state := "-", "-", "-", "-"
		versions := 0
		if k, ok := m.file.Keys[spec.Name]; ok {
			versions = len(k.Versions)
		}
		if v, ok := m.file.Primary(spec.Name); ok {
			status = "present"
			kid = v.KeyID
			if !v.Created.IsZero() {
				created = v.Created.Format("2006-01-02")
			}
			expires = dashOr(v.Expires)
			es, days := EvaluateExpiry(v.Expires, now)
			switch es {
			case ExpiryStateSoon:
				state = fmt.Sprintf("soon (%dd)", days)
			case ExpiryStateExpired:
				state = fmt.Sprintf("EXPIRED")
			default:
				state = string(es)
			}
		} else if versions > 0 {
			status = "retired"
		}
		prefix := "  "
		if i == m.cursor {
			prefix = "> "
		}
		row := fmt.Sprintf("%s%-24s %-9s %-8s %-10s %-11s %-11s %-12s %d",
			prefix, spec.Name, spec.Category, status, kid, created, expires, state, versions)
		if i == m.cursor {
			b.WriteString(styleSelected.Render(row) + "\n")
		} else if state == "EXPIRED" {
			b.WriteString(styleErr.Render(row) + "\n")
		} else if strings.HasPrefix(state, "soon") {
			b.WriteString(styleWarn.Render(row) + "\n")
		} else if status == "present" {
			b.WriteString(styleOK.Render(row) + "\n")
		} else {
			b.WriteString(row + "\n")
		}
	}

	spec := m.selectedSpec()
	b.WriteString("\n" + styleMuted.Render(fmt.Sprintf("Selected: %s — %s", spec.Name, spec.Description)) + "\n")

	// Modal prompt if active
	if m.mode != modeList {
		var promptTitle string
		switch m.mode {
		case modeSetValue1:
			promptTitle = "Set / Rotate " + spec.Name + " (step 1/3 — input hidden)"
		case modeSetValue2:
			promptTitle = "Confirm value for " + spec.Name + " (step 2/3 — input hidden)"
		case modeSetExpiry:
			promptTitle = "Expiry for " + spec.Name + " (step 3/3 — YYYY-MM-DD, 30d, 6mo, 1y, or never)"
		case modeEditExpiry:
			promptTitle = "Update expiry for " + spec.Name + " (YYYY-MM-DD, 30d, 6mo, 1y, or never)"
		case modeConfirmRetire:
			promptTitle = "Retire primary version of " + spec.Name + " (type entry name to confirm)"
		}
		modal := styleBox.Render(promptTitle + "\n\n" + m.input.View() + "\n\n" + styleMuted.Render("[enter] confirm   [esc] cancel"))
		b.WriteString("\n" + modal + "\n")
	}

	if m.statusMsg != "" {
		b.WriteString("\n")
		if m.statusIsErr {
			b.WriteString(styleErr.Render("ERR: " + m.statusMsg))
		} else {
			b.WriteString(styleOK.Render("OK: " + m.statusMsg))
		}
		b.WriteString("\n")
	}

	b.WriteString("\n" + styleMuted.Render("[j/k] move  [s/enter] set/rotate  [e] expiry  [c] copy (45s)  [x] retire  [h] history  [v] verify  [r] reload  [q] quit"))
	return b.String()
}

func dashOr(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}
