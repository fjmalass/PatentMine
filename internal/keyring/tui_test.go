package keyring

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestTUIModelSetExpiryAndRetireFlow(t *testing.T) {
	credsDir := t.TempDir()
	m, err := NewTUIModel(credsDir)
	if err != nil {
		t.Fatalf("NewTUIModel: %v", err)
	}

	// Open set modal for first entry (uspto.odp.api_key)
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	m = next.(TUIModel)
	if m.mode != modeSetValue1 {
		t.Fatalf("expected modeSetValue1, got %v", m.mode)
	}

	// Type secret value (never shown in View())
	m.input.SetValue("super-secret-value")
	if strings.Contains(m.View(), "super-secret-value") {
		t.Fatalf("TUI leaked secret value in View()!")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(TUIModel)
	if m.mode != modeSetValue2 {
		t.Fatalf("expected modeSetValue2, got %v", m.mode)
	}

	// Confirm secret value
	m.input.SetValue("super-secret-value")
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(TUIModel)
	if m.mode != modeSetExpiry {
		t.Fatalf("expected modeSetExpiry, got %v", m.mode)
	}

	// Set expiry to 1y
	m.input.SetValue("1y")
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(TUIModel)
	if m.mode != modeList || m.statusIsErr {
		t.Fatalf("expected clean save back to modeList, mode=%v err=%v msg=%q", m.mode, m.statusIsErr, m.statusMsg)
	}

	// Verify persisted on disk
	loaded, err := Load(KeyringPath(credsDir))
	if err != nil {
		t.Fatalf("Load after TUI save: %v", err)
	}
	if got := loaded.PrimaryValue("uspto.odp.api_key"); got != "super-secret-value" {
		t.Fatalf("PrimaryValue = %q, want super-secret-value", got)
	}

	// View history and verify no secret leak
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'h'}})
	m = next.(TUIModel)
	if m.mode != modeHistory || len(m.changes) != 1 {
		t.Fatalf("expected 1 change in history view, mode=%v len=%d", m.mode, len(m.changes))
	}
	if strings.Contains(m.View(), "super-secret-value") {
		t.Fatalf("history view leaked secret value!")
	}
}
