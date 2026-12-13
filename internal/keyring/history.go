package keyring

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
)

// ChangeRecord is one redacted audit entry in changes.jsonl. It records who
// changed what and when — never any secret value.
type ChangeRecord struct {
	Timestamp     time.Time `json:"timestamp"`
	Entry         string    `json:"entry"`
	Action        string    `json:"action"` // added | rotated | expiry | retired | imported
	KeyIDBefore   string    `json:"key_id_before,omitempty"`
	KeyIDAfter    string    `json:"key_id_after,omitempty"`
	ExpiresBefore string    `json:"expires_before,omitempty"`
	ExpiresAfter  string    `json:"expires_after,omitempty"`
	Command       string    `json:"command,omitempty"`
}

// AppendChange appends one JSON line to changes.jsonl with mode 0600.
func AppendChange(credentialsDir string, rec ChangeRecord) error {
	histDir := HistoryDir(credentialsDir)
	if err := os.MkdirAll(histDir, DirMode); err != nil {
		return err
	}
	line, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	line = append(line, '\n')
	f, err := os.OpenFile(ChangesLogPath(credentialsDir), os.O_CREATE|os.O_APPEND|os.O_WRONLY, FileMode)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Write(line); err != nil {
		return err
	}
	return nil
}

// ReadChanges reads all change records from changes.jsonl, returned newest
// first. Returns an empty slice when no log exists yet.
func ReadChanges(credentialsDir string) ([]ChangeRecord, error) {
	f, err := os.Open(ChangesLogPath(credentialsDir))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var records []ChangeRecord
	scanner := bufio.NewScanner(f)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		text := strings.TrimSpace(scanner.Text())
		if text == "" {
			continue
		}
		var rec ChangeRecord
		if err := json.Unmarshal([]byte(text), &rec); err != nil {
			return nil, fmt.Errorf("parse changes.jsonl line %d: %w", lineNo, err)
		}
		records = append(records, rec)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	slices.Reverse(records)
	return records, nil
}
