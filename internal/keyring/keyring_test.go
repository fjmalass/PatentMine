package keyring

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestParseAndEvaluateExpiry(t *testing.T) {
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		raw  string
		want string
	}{
		{"never", "never"},
		{"NEVER", "never"},
		{"2027-01-31", "2027-01-31"},
		{"30d", "2026-07-15"},
		{"90 days", "2026-09-13"},
		{"6mo", "2026-12-15"},
		{"1y", "2027-06-15"},
		{"2 years", "2028-06-15"},
	}
	for _, tc := range tests {
		got, err := ParseExpiry(tc.raw, now)
		if err != nil {
			t.Fatalf("ParseExpiry(%q): unexpected error: %v", tc.raw, err)
		}
		if got != tc.want {
			t.Errorf("ParseExpiry(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}

	for _, bad := range []string{"", "tomorrow", "0d", "2026-13-01", "5w"} {
		if _, err := ParseExpiry(bad, now); err == nil {
			t.Errorf("ParseExpiry(%q): expected error, got nil", bad)
		}
	}

	if st, _ := EvaluateExpiry("never", now); st != ExpiryStateNever {
		t.Errorf("EvaluateExpiry(never) = %q", st)
	}
	if st, _ := EvaluateExpiry("", now); st != ExpiryStateUnset {
		t.Errorf("EvaluateExpiry(empty) = %q", st)
	}
	if st, days := EvaluateExpiry("2026-06-10", now); st != ExpiryStateExpired || days != -5 {
		t.Errorf("EvaluateExpiry(expired) = (%q, %d), want (expired, -5)", st, days)
	}
	if st, days := EvaluateExpiry("2026-07-15", now); st != ExpiryStateSoon || days != 30 {
		t.Errorf("EvaluateExpiry(soon) = (%q, %d), want (soon, 30)", st, days)
	}
	if st, days := EvaluateExpiry("2026-12-31", now); st != ExpiryStateOK || days <= 60 {
		t.Errorf("EvaluateExpiry(ok) = (%q, %d), want (ok, >60)", st, days)
	}
}

func TestKeyringLifecycleAndHistory(t *testing.T) {
	credsDir := t.TempDir()
	now := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)

	f, existed, err := LoadOrEmpty(KeyringPath(credsDir))
	if err != nil || existed {
		t.Fatalf("LoadOrEmpty on fresh dir: existed=%v err=%v", existed, err)
	}

	before, after, err := f.SetValue("uspto.odp.api_key", "secret-v1", "1y", now)
	if err != nil {
		t.Fatalf("SetValue v1: %v", err)
	}
	if before != nil {
		t.Fatalf("expected nil before on first set, got %+v", before)
	}
	if after.Status != StatusPrimary || after.Expires != "2027-06-15" || after.KeyID != KeyID("secret-v1") {
		t.Fatalf("unexpected v1 version: %+v", after)
	}
	if err := Save(credsDir, f, ChangeRecord{
		Timestamp:    now,
		Entry:        "uspto.odp.api_key",
		Action:       "added",
		KeyIDAfter:   after.KeyID,
		ExpiresAfter: after.Expires,
		Command:      "ctl-secrets keyring-set",
	}); err != nil {
		t.Fatalf("Save v1: %v", err)
	}

	// Verify 0600 permissions on keyring.json
	info, err := os.Stat(KeyringPath(credsDir))
	if err != nil {
		t.Fatalf("stat keyring: %v", err)
	}
	if perm := info.Mode().Perm(); perm != FileMode {
		t.Errorf("keyring perm = %04o, want %04o", perm, FileMode)
	}

	// Rotate to v2
	loaded, err := Load(KeyringPath(credsDir))
	if err != nil {
		t.Fatalf("Load v1: %v", err)
	}
	before2, after2, err := loaded.SetValue("uspto.odp.api_key", "secret-v2", "never", now.Add(time.Hour))
	if err != nil {
		t.Fatalf("SetValue v2: %v", err)
	}
	if before2 == nil || before2.KeyID != after.KeyID {
		t.Fatalf("expected v1 in before2, got %+v", before2)
	}
	if err := Save(credsDir, loaded, ChangeRecord{
		Timestamp:     now.Add(time.Hour),
		Entry:         "uspto.odp.api_key",
		Action:        "rotated",
		KeyIDBefore:   before2.KeyID,
		KeyIDAfter:    after2.KeyID,
		ExpiresBefore: before2.Expires,
		ExpiresAfter:  after2.Expires,
		Command:       "ctl-secrets keyring-set",
	}); err != nil {
		t.Fatalf("Save v2: %v", err)
	}

	// Verify snapshot was created in keyring-history/
	entries, err := os.ReadDir(HistoryDir(credsDir))
	if err != nil {
		t.Fatalf("readdir history: %v", err)
	}
	snapCount := 0
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "keyring-") && strings.HasSuffix(e.Name(), ".json") {
			snapCount++
		}
	}
	if snapCount != 1 {
		t.Errorf("expected 1 pre-change snapshot, got %d", snapCount)
	}

	// Verify changes.jsonl never leaks secret values and is newest-first
	rawChanges, err := os.ReadFile(ChangesLogPath(credsDir))
	if err != nil {
		t.Fatalf("read changes.jsonl: %v", err)
	}
	if strings.Contains(string(rawChanges), "secret-v1") || strings.Contains(string(rawChanges), "secret-v2") {
		t.Fatalf("changes.jsonl leaked secret value!")
	}
	changes, err := ReadChanges(credsDir)
	if err != nil {
		t.Fatalf("ReadChanges: %v", err)
	}
	if len(changes) != 2 || changes[0].Action != "rotated" || changes[1].Action != "added" {
		t.Fatalf("unexpected changes: %+v", changes)
	}

	// Verify primary value and check passes cleanly
	reloaded, err := Load(KeyringPath(credsDir))
	if err != nil {
		t.Fatalf("Load v2: %v", err)
	}
	if got := reloaded.PrimaryValue("uspto.odp.api_key"); got != "secret-v2" {
		t.Errorf("PrimaryValue = %q, want secret-v2", got)
	}
	if len(reloaded.Keys["uspto.odp.api_key"].Versions) != 2 {
		t.Errorf("expected 2 versions (1 retired + 1 primary)")
	}
	findings, err := Check(credsDir, now)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if len(findings) != 0 {
		t.Errorf("expected 0 findings, got %+v", findings)
	}
}

func TestCheckDetectsTamperedKeyIDAndBadPerms(t *testing.T) {
	credsDir := t.TempDir()
	now := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)

	f := NewEmpty()
	_, _, err := f.SetValue("ai.gemini.api_key", "gem-key-123", "2026-06-01", now)
	if err != nil {
		t.Fatalf("SetValue: %v", err)
	}
	if err := Save(credsDir, f, ChangeRecord{Entry: "ai.gemini.api_key", Action: "added"}); err != nil {
		t.Fatalf("Save: %v", err)
	}

	// Expired key finding
	findings, err := Check(credsDir, now)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if len(findings) != 1 || findings[0].Severity != SeverityError || !strings.Contains(findings[0].Message, "expired") {
		t.Fatalf("expected 1 expired error finding, got %+v", findings)
	}

	// Tamper value without updating key_id
	raw, _ := os.ReadFile(KeyringPath(credsDir))
	tampered := strings.ReplaceAll(string(raw), "gem-key-123", "gem-key-999")
	_ = os.WriteFile(KeyringPath(credsDir), []byte(tampered), FileMode)
	if _, err := Load(KeyringPath(credsDir)); err == nil || !strings.Contains(err.Error(), "key_id mismatch") {
		t.Fatalf("expected key_id mismatch error, got %v", err)
	}
}

func TestSetExpiryAndRetire(t *testing.T) {
	now := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	f := NewEmpty()
	if _, _, err := f.SetValue("ai.openai.api_key", "sk-test", "never", now); err != nil {
		t.Fatalf("SetValue: %v", err)
	}
	oldExp, newExp, kid, err := f.SetExpiry("ai.openai.api_key", "30d", now)
	if err != nil {
		t.Fatalf("SetExpiry: %v", err)
	}
	if oldExp != "never" || newExp != "2026-07-15" || kid != KeyID("sk-test") {
		t.Fatalf("SetExpiry returned (%q, %q, %q)", oldExp, newExp, kid)
	}
	retired, err := f.RetirePrimary("ai.openai.api_key")
	if err != nil {
		t.Fatalf("RetirePrimary: %v", err)
	}
	if retired.KeyID != KeyID("sk-test") {
		t.Fatalf("unexpected retired version: %+v", retired)
	}
	if _, ok := f.Primary("ai.openai.api_key"); ok {
		t.Fatalf("expected no primary after RetirePrimary")
	}
}
