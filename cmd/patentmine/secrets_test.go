package main

import (
	"os"
	"strings"
	"testing"

	"patentmine/internal/config"
	"patentmine/internal/keyring"
)

func TestCtlSecretsForceRefused(t *testing.T) {
	t.Setenv("PATENTMINE_CREDENTIALS_DIR", t.TempDir())
	if code := runCtlSecrets([]string{"keyring-set", "--entry", "uspto.odp.api_key", "--force"}); code != 2 {
		t.Fatalf("expected exit 2 for --force, got %d", code)
	}
}

func TestCtlSecretsPreviewAndApplyViaStdin(t *testing.T) {
	credsDir := t.TempDir()
	t.Setenv("PATENTMINE_CREDENTIALS_DIR", credsDir)

	// Preview by default writes nothing.
	if code := runCtlSecrets([]string{"keyring-set", "--entry", "uspto.odp.api_key", "--expires", "never"}); code != 0 {
		t.Fatalf("preview keyring-set exited %d", code)
	}
	if _, err := os.Stat(keyring.KeyringPath(credsDir)); !os.IsNotExist(err) {
		t.Fatalf("preview should not create keyring file, stat err=%v", err)
	}

	// --dry-run outranks --confirm-value.
	if code := runCtlSecrets([]string{"keyring-set", "--entry", "uspto.odp.api_key", "--expires", "never", "--confirm-value", "uspto.odp.api_key", "--dry-run"}); code != 0 {
		t.Fatalf("dry-run keyring-set exited %d", code)
	}
	if _, err := os.Stat(keyring.KeyringPath(credsDir)); !os.IsNotExist(err) {
		t.Fatalf("--dry-run should not create keyring file")
	}

	// Pipe secret via stdin and confirm.
	origStdin := os.Stdin
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	_, _ = w.WriteString("my-uspto-secret-123\n")
	_ = w.Close()
	os.Stdin = r
	defer func() {
		os.Stdin = origStdin
		_ = r.Close()
	}()

	if code := runCtlSecrets([]string{"keyring-set", "--entry", "uspto.odp.api_key", "--expires", "1y", "--confirm-value", "uspto.odp.api_key"}); code != 0 {
		t.Fatalf("apply keyring-set exited %d", code)
	}

	// Verify keyring file, check, list, changes, and config.Load() fallback.
	if code := runCtlSecrets([]string{"keyring-check"}); code != 0 {
		t.Fatalf("keyring-check exited %d", code)
	}
	if code := runCtlSecrets([]string{"keyring-list"}); code != 0 {
		t.Fatalf("keyring-list exited %d", code)
	}
	if code := runCtlSecrets([]string{"keyring-changes"}); code != 0 {
		t.Fatalf("keyring-changes exited %d", code)
	}
	if code := runCtlSecrets([]string{"keyring-reminders"}); code != 0 {
		t.Fatalf("keyring-reminders exited %d", code)
	}

	// Update expiry
	if code := runCtlSecrets([]string{"keyring-expiry-set", "--entry", "uspto.odp.api_key", "--expires", "never", "--confirm-value", "uspto.odp.api_key"}); code != 0 {
		t.Fatalf("keyring-expiry-set exited %d", code)
	}

	// Verify config.Load() picks up the key from the controller keyring when env var is unset.
	homeDir := t.TempDir()
	t.Setenv("PATENTMINE_HOME", homeDir)
	t.Setenv("PATENTMINE_USPTO_API_KEY", "")
	// Run config.Load() from a temp working dir without a .env file.
	origWD, _ := os.Getwd()
	_ = os.Chdir(homeDir)
	defer func() { _ = os.Chdir(origWD) }()

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	if cfg.USPTOAPIKey != "my-uspto-secret-123" {
		t.Fatalf("config.Load().USPTOAPIKey = %q, want my-uspto-secret-123", cfg.USPTOAPIKey)
	}

	// Retire the key and confirm primary is gone.
	if code := runCtlSecrets([]string{"keyring-remove", "--entry", "uspto.odp.api_key", "--confirm-value", "uspto.odp.api_key"}); code != 0 {
		t.Fatalf("keyring-remove exited %d", code)
	}
	loaded, err := keyring.Load(keyring.KeyringPath(credsDir))
	if err != nil {
		t.Fatalf("keyring.Load: %v", err)
	}
	if _, ok := loaded.Primary("uspto.odp.api_key"); ok {
		t.Fatalf("expected no primary after keyring-remove")
	}

	// Ensure changes.jsonl never contains the secret.
	rawChanges, err := os.ReadFile(keyring.ChangesLogPath(credsDir))
	if err != nil {
		t.Fatalf("read changes: %v", err)
	}
	if strings.Contains(string(rawChanges), "my-uspto-secret-123") {
		t.Fatalf("changes.jsonl leaked secret value")
	}
}
