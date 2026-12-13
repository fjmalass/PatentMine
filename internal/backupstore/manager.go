package backupstore

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// HotBackupFunc creates a consistent SQLite hot backup at destPath.
type HotBackupFunc func(ctx context.Context, destPath string) error

// LocalBackup describes one local backup file under BackupsDir.
type LocalBackup struct {
	Name      string
	Path      string
	SizeBytes int64
	ModTime   time.Time
}

// Manager coordinates daemon-side local hot backups and optional uploads to a
// remote Store (such as Backblaze B2).
type Manager struct {
	HostRole   string
	BackupsDir string
	HotBackup  HotBackupFunc
	Remote     Store
}

// StatusSummary combines local backup state with remote backup-store health.
type StatusSummary struct {
	HostRole         string
	BackupsDir       string
	LocalCount       int
	LatestLocal      string
	RemoteConfigured bool
	RemoteConnected  bool
	RemoteProvider   string
	RemoteTarget     string
	RemoteMethod     string
	RemoteMessage    string
}

// Status inspects local backups and checks remote backup-store connectivity.
func (m *Manager) Status(ctx context.Context) StatusSummary {
	local, _ := m.ListLocal()
	summary := StatusSummary{
		HostRole:   m.HostRole,
		BackupsDir: m.BackupsDir,
		LocalCount: len(local),
	}
	if len(local) > 0 {
		summary.LatestLocal = local[0].Name
	}
	if m.Remote != nil {
		check := m.Remote.Check(ctx)
		summary.RemoteConfigured = check.Configured
		summary.RemoteConnected = check.Connected
		summary.RemoteProvider = check.Provider
		summary.RemoteTarget = check.Target
		summary.RemoteMethod = check.Method
		summary.RemoteMessage = check.Message
	} else {
		summary.RemoteMessage = "no backup-store configured"
	}
	return summary
}

// RunResult reports the outcome of one backup run.
type RunResult struct {
	LocalPath  string
	SizeBytes  int64
	RemotePath string
	RemoteUsed bool
	Method     string
	Duration   time.Duration
}

// Run creates a timestamped local hot backup and optionally uploads it to the
// remote backup-store.
func (m *Manager) Run(ctx context.Context, pushRemote bool) (RunResult, error) {
	if m.HotBackup == nil {
		return RunResult{}, fmt.Errorf("backup manager: hot backup function not wired")
	}
	if err := os.MkdirAll(m.BackupsDir, 0o755); err != nil {
		return RunResult{}, fmt.Errorf("backup manager: create %s: %w", m.BackupsDir, err)
	}
	start := time.Now()
	name := fmt.Sprintf("patentmine-%s.db", time.Now().UTC().Format("20060102-150405"))
	dest := filepath.Join(m.BackupsDir, name)
	if err := m.HotBackup(ctx, dest); err != nil {
		return RunResult{}, fmt.Errorf("backup manager: hot backup: %w", err)
	}
	info, err := os.Stat(dest)
	if err != nil {
		return RunResult{}, fmt.Errorf("backup manager: stat backup: %w", err)
	}
	res := RunResult{
		LocalPath: dest,
		SizeBytes: info.Size(),
		Duration:  time.Since(start),
	}
	if pushRemote {
		if m.Remote == nil || !m.Remote.Configured() {
			return res, fmt.Errorf("backup created locally at %s, but remote backup-store is not configured", dest)
		}
		up, err := m.Remote.Upload(ctx, dest, name)
		if err != nil {
			return res, fmt.Errorf("backup created locally at %s, but upload to %s failed: %w", dest, m.Remote.Target(), err)
		}
		res.RemotePath = up.RemotePath
		res.RemoteUsed = true
		res.Method = up.Method
		res.Duration = time.Since(start)
	}
	return res, nil
}

// ListLocal lists .db backup files in BackupsDir, newest first.
func (m *Manager) ListLocal() ([]LocalBackup, error) {
	entries, err := os.ReadDir(m.BackupsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []LocalBackup
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".db") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, LocalBackup{
			Name:      e.Name(),
			Path:      filepath.Join(m.BackupsDir, e.Name()),
			SizeBytes: info.Size(),
			ModTime:   info.ModTime().UTC(),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ModTime.After(out[j].ModTime) })
	return out, nil
}

// ListRemote lists backup objects in the remote Store (empty if unconfigured).
func (m *Manager) ListRemote(ctx context.Context) ([]RemoteObject, error) {
	if m.Remote == nil || !m.Remote.Configured() {
		return nil, nil
	}
	return m.Remote.List(ctx, "")
}
