// Package keyring manages the controller-only credential keyring for
// PatentMine. It is stored under <CredentialsDir>/ctl/keyring.json (mode 0600
// inside a 0700 directory) and is never pushed or forwarded to a remote host.
//
// Every mutation saves a timestamped pre-write snapshot in
// <CredentialsDir>/ctl/keyring-history/ and appends a redacted audit record
// (never containing secret values) to changes.jsonl.
package keyring

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	// Schema identifies the PatentMine controller keyring file format.
	Schema = "pm-keyring/1"
	// HostCtl marks a keyring as controller-only.
	HostCtl = "ctl"

	// StatusPrimary is the active version used for new requests.
	StatusPrimary = "primary"
	// StatusActive is a non-primary version kept for verification/grace periods.
	StatusActive = "active"
	// StatusRetired is a superseded version retained for auditability.
	StatusRetired = "retired"

	// KeyIDHexLen is the number of hex chars of SHA-256(value) used as key_id.
	KeyIDHexLen = 8

	// FileMode is the required permission mode for keyring and history files.
	FileMode os.FileMode = 0o600
	// DirMode is the required permission mode for keyring directories.
	DirMode os.FileMode = 0o700
)

// File is the on-disk controller keyring document.
type File struct {
	Schema string         `json:"schema"`
	Host   string         `json:"host"`
	Keys   map[string]Key `json:"keys"`
}

// Key holds one registered credential entry and its version history.
type Key struct {
	Description string    `json:"description"`
	Category    string    `json:"category"`
	Versions    []Version `json:"versions"`
}

// Version is a single recorded value for a Key.
type Version struct {
	Status  string    `json:"status"`
	KeyID   string    `json:"key_id"`
	Created time.Time `json:"created"`
	Expires string    `json:"expires,omitempty"`
	Value   string    `json:"value"`
}

// FindingSeverity classifies a keyring check result.
type FindingSeverity string

const (
	SeverityError FindingSeverity = "error"
	SeverityWarn  FindingSeverity = "warn"
)

// Finding describes one issue detected by Check.
type Finding struct {
	Severity FindingSeverity `json:"severity"`
	Entry    string          `json:"entry,omitempty"`
	Message  string          `json:"message"`
}

// CtlDir returns the controller-only secrets directory under credentialsDir.
func CtlDir(credentialsDir string) string {
	return filepath.Join(credentialsDir, HostCtl)
}

// KeyringPath returns the path to the controller keyring file.
func KeyringPath(credentialsDir string) string {
	return filepath.Join(CtlDir(credentialsDir), "keyring.json")
}

// HistoryDir returns the directory storing pre-write keyring snapshots and the
// change audit log.
func HistoryDir(credentialsDir string) string {
	return filepath.Join(CtlDir(credentialsDir), "keyring-history")
}

// ChangesLogPath returns the path to the JSONL audit log of keyring mutations.
func ChangesLogPath(credentialsDir string) string {
	return filepath.Join(HistoryDir(credentialsDir), "changes.jsonl")
}

// KeyID returns the short SHA-256 fingerprint of a secret value.
func KeyID(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])[:KeyIDHexLen]
}

// NewEmpty returns an initialized, empty controller keyring.
func NewEmpty() *File {
	return &File{
		Schema: Schema,
		Host:   HostCtl,
		Keys:   make(map[string]Key),
	}
}

// Load reads and validates the controller keyring file at path.
func Load(path string) (*File, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f File
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("decode keyring %s: %w", path, err)
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return nil, fmt.Errorf("decode keyring %s: trailing data", path)
	}
	if f.Keys == nil {
		f.Keys = make(map[string]Key)
	}
	if err := f.Validate(); err != nil {
		return nil, fmt.Errorf("validate keyring %s: %w", path, err)
	}
	return &f, nil
}

// LoadOrEmpty loads the controller keyring at path, or returns an empty keyring
// if the file does not yet exist.
func LoadOrEmpty(path string) (*File, bool, error) {
	f, err := Load(path)
	if errors.Is(err, os.ErrNotExist) {
		return NewEmpty(), false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return f, true, nil
}

// Validate checks schema, host, registered entries, version statuses, expiry
// syntax, and key_id hashes.
func (f *File) Validate() error {
	if f.Schema != Schema {
		return fmt.Errorf("unsupported schema %q (want %q)", f.Schema, Schema)
	}
	if f.Host != HostCtl {
		return fmt.Errorf("unsupported host %q (want %q)", f.Host, HostCtl)
	}
	for name, k := range f.Keys {
		if _, ok := LookupSpec(name); !ok {
			return fmt.Errorf("unknown keyring entry %q", name)
		}
		primaries := 0
		for i, v := range k.Versions {
			switch v.Status {
			case StatusPrimary:
				primaries++
			case StatusActive, StatusRetired:
			default:
				return fmt.Errorf("entry %q version[%d]: invalid status %q", name, i, v.Status)
			}
			if v.Value == "" {
				return fmt.Errorf("entry %q version[%d]: empty value", name, i)
			}
			wantID := KeyID(v.Value)
			if v.KeyID != wantID {
				return fmt.Errorf("entry %q version[%d]: key_id mismatch (got %q, want %q)", name, i, v.KeyID, wantID)
			}
			if err := ValidateStoredExpiry(v.Expires); err != nil {
				return fmt.Errorf("entry %q version[%d]: %w", name, i, err)
			}
		}
		if primaries > 1 {
			return fmt.Errorf("entry %q has %d primary versions (max 1)", name, primaries)
		}
	}
	return nil
}

// Primary returns the current primary version for entry, if present.
func (f *File) Primary(entry string) (Version, bool) {
	if f == nil {
		return Version{}, false
	}
	k, ok := f.Keys[entry]
	if !ok {
		return Version{}, false
	}
	for _, v := range k.Versions {
		if v.Status == StatusPrimary {
			return v, true
		}
	}
	return Version{}, false
}

// PrimaryValue returns the current primary value for entry, or "" if absent.
func (f *File) PrimaryValue(entry string) string {
	v, ok := f.Primary(entry)
	if !ok {
		return ""
	}
	return v.Value
}

// SetValue records a new primary version for entry, retiring any existing
// primary version. The previous primary version (if any) is returned in before.
func (f *File) SetValue(entry, value, expires string, now time.Time) (before *Version, after Version, err error) {
	spec, ok := LookupSpec(entry)
	if !ok {
		return nil, Version{}, fmt.Errorf("unknown keyring entry %q", entry)
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, Version{}, fmt.Errorf("value for %q cannot be empty", entry)
	}
	parsedExpiry, err := ParseExpiry(expires, now)
	if err != nil {
		return nil, Version{}, err
	}

	k := f.Keys[entry]
	k.Description = spec.Description
	k.Category = spec.Category

	for i := range k.Versions {
		if k.Versions[i].Status == StatusPrimary {
			prev := k.Versions[i]
			before = &prev
			k.Versions[i].Status = StatusRetired
		}
	}

	after = Version{
		Status:  StatusPrimary,
		KeyID:   KeyID(value),
		Created: now.UTC().Truncate(time.Second),
		Expires: parsedExpiry,
		Value:   value,
	}
	k.Versions = append(k.Versions, after)
	f.Keys[entry] = k
	return before, after, nil
}

// SetExpiry updates the expiry date on entry's primary version without changing
// its value.
func (f *File) SetExpiry(entry, expires string, now time.Time) (oldExpiry, newExpiry, keyID string, err error) {
	if _, ok := LookupSpec(entry); !ok {
		return "", "", "", fmt.Errorf("unknown keyring entry %q", entry)
	}
	parsedExpiry, err := ParseExpiry(expires, now)
	if err != nil {
		return "", "", "", err
	}
	k, ok := f.Keys[entry]
	if !ok {
		return "", "", "", fmt.Errorf("entry %q has no recorded value", entry)
	}
	for i := range k.Versions {
		if k.Versions[i].Status == StatusPrimary {
			oldExpiry = k.Versions[i].Expires
			k.Versions[i].Expires = parsedExpiry
			keyID = k.Versions[i].KeyID
			f.Keys[entry] = k
			return oldExpiry, parsedExpiry, keyID, nil
		}
	}
	return "", "", "", fmt.Errorf("entry %q has no primary version", entry)
}

// RetirePrimary marks entry's current primary version as retired so it is no
// longer active. Historical versions remain for auditability.
func (f *File) RetirePrimary(entry string) (*Version, error) {
	if _, ok := LookupSpec(entry); !ok {
		return nil, fmt.Errorf("unknown keyring entry %q", entry)
	}
	k, ok := f.Keys[entry]
	if !ok {
		return nil, fmt.Errorf("entry %q has no recorded value", entry)
	}
	for i := range k.Versions {
		if k.Versions[i].Status == StatusPrimary {
			prev := k.Versions[i]
			k.Versions[i].Status = StatusRetired
			f.Keys[entry] = k
			return &prev, nil
		}
	}
	return nil, fmt.Errorf("entry %q has no primary version", entry)
}

// Save atomically persists the keyring to <credentialsDir>/ctl/keyring.json
// with mode 0600, saving a timestamped pre-write snapshot and appending a
// redacted change record to changes.jsonl.
func Save(credentialsDir string, f *File, change ChangeRecord) error {
	if err := f.Validate(); err != nil {
		return err
	}
	ctlDir := CtlDir(credentialsDir)
	histDir := HistoryDir(credentialsDir)
	if err := os.MkdirAll(credentialsDir, DirMode); err != nil {
		return fmt.Errorf("create credentials dir: %w", err)
	}
	if err := os.MkdirAll(ctlDir, DirMode); err != nil {
		return fmt.Errorf("create ctl dir: %w", err)
	}
	if err := os.MkdirAll(histDir, DirMode); err != nil {
		return fmt.Errorf("create history dir: %w", err)
	}

	target := KeyringPath(credentialsDir)
	if existing, err := os.ReadFile(target); err == nil {
		snapName := fmt.Sprintf("keyring-%s.json", time.Now().UTC().Format("20060102T150405.000000000Z"))
		snapPath := filepath.Join(histDir, snapName)
		if err := os.WriteFile(snapPath, existing, FileMode); err != nil {
			return fmt.Errorf("write pre-change snapshot: %w", err)
		}
	}

	encoded, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return fmt.Errorf("encode keyring: %w", err)
	}
	encoded = append(encoded, '\n')

	tmp, err := os.CreateTemp(ctlDir, ".keyring-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp keyring: %w", err)
	}
	tmpPath := tmp.Name()
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()
	if err := tmp.Chmod(FileMode); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp keyring: %w", err)
	}
	if _, err := tmp.Write(encoded); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp keyring: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp keyring: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp keyring: %w", err)
	}
	if err := os.Rename(tmpPath, target); err != nil {
		return fmt.Errorf("install keyring: %w", err)
	}
	cleanupTmp = false

	if change.Entry != "" || change.Action != "" {
		if change.Timestamp.IsZero() {
			change.Timestamp = time.Now().UTC().Truncate(time.Second)
		}
		if err := AppendChange(credentialsDir, change); err != nil {
			return fmt.Errorf("record keyring change: %w", err)
		}
	}
	return nil
}

// Check inspects the controller keyring on disk for permissions, integrity,
// and expiry issues.
func Check(credentialsDir string, now time.Time) ([]Finding, error) {
	var findings []Finding
	ctlDir := CtlDir(credentialsDir)
	path := KeyringPath(credentialsDir)

	if info, err := os.Stat(ctlDir); err == nil {
		if perm := info.Mode().Perm(); perm&0o077 != 0 {
			findings = append(findings, Finding{
				Severity: SeverityError,
				Message:  fmt.Sprintf("%s has mode %04o (must be 0700)", ctlDir, perm),
			})
		}
	}

	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		findings = append(findings, Finding{
			Severity: SeverityWarn,
			Message:  fmt.Sprintf("controller keyring does not exist yet at %s (run: just ctl-secrets-keyring-set)", path),
		})
		return findings, nil
	}
	if err != nil {
		return nil, err
	}
	if perm := info.Mode().Perm(); perm&0o077 != 0 {
		findings = append(findings, Finding{
			Severity: SeverityError,
			Message:  fmt.Sprintf("%s has mode %04o (must be 0600)", path, perm),
		})
	}

	f, err := Load(path)
	if err != nil {
		findings = append(findings, Finding{
			Severity: SeverityError,
			Message:  err.Error(),
		})
		return findings, nil
	}

	names := make([]string, 0, len(f.Keys))
	for name := range f.Keys {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		v, ok := f.Primary(name)
		if !ok {
			continue
		}
		state, days := EvaluateExpiry(v.Expires, now)
		switch state {
		case ExpiryStateExpired:
			findings = append(findings, Finding{
				Severity: SeverityError,
				Entry:    name,
				Message:  fmt.Sprintf("expired %d days ago (%s)", -days, v.Expires),
			})
		case ExpiryStateSoon:
			findings = append(findings, Finding{
				Severity: SeverityWarn,
				Entry:    name,
				Message:  fmt.Sprintf("expires in %d days (%s)", days, v.Expires),
			})
		case ExpiryStateUnset:
			findings = append(findings, Finding{
				Severity: SeverityWarn,
				Entry:    name,
				Message:  "expiry is not set (run: just ctl-secrets-keyring-expiry-set)",
			})
		}
	}
	return findings, nil
}
