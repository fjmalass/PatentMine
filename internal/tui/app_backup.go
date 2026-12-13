package tui

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"patentmine/internal/config"
	"patentmine/internal/proto"
	"patentmine/internal/text"
	"patentmine/internal/tui/overlay"
	"patentmine/internal/tui/pane"
)

type backupStatusLoadedMsg struct {
	res proto.BackupStatusResult
	err error
}

type backupRunCompletedMsg struct {
	pushRemote bool
	res        proto.BackupRunResult
	err        error
}

type backupListLoadedMsg struct {
	res proto.BackupListResult
	err error
}

func (a *App) cmdBackupStatus(_ invocation) (tea.Model, tea.Cmd) {
	if a.client == nil {
		a.setErr(text.StatusDaemonUnavailable)
		return a, nil
	}
	a.setStatus(text.StatusUsage, "Checking daemon backup & backup-store status…")
	client := a.client
	return a, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var res proto.BackupStatusResult
		err := client.Call(ctx, proto.MethodBackupStatus, nil, &res)
		return backupStatusLoadedMsg{res: res, err: err}
	}
}

func (a *App) cmdBackupRun(_ invocation) (tea.Model, tea.Cmd) {
	return a.runDaemonBackup(false)
}

func (a *App) cmdBackupPush(_ invocation) (tea.Model, tea.Cmd) {
	return a.runDaemonBackup(true)
}

func (a *App) runDaemonBackup(pushRemote bool) (tea.Model, tea.Cmd) {
	if a.client == nil {
		a.setErr(text.StatusDaemonUnavailable)
		return a, nil
	}
	if pushRemote {
		a.setStatus(text.StatusUsage, "Running hot backup on daemon & pushing to backup-store…")
	} else {
		a.setStatus(text.StatusUsage, "Running local hot backup on daemon…")
	}
	client := a.client
	return a, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		var res proto.BackupRunResult
		err := client.Call(ctx, proto.MethodBackupRun, proto.BackupRunParams{PushRemote: pushRemote}, &res)
		return backupRunCompletedMsg{pushRemote: pushRemote, res: res, err: err}
	}
}

func (a *App) cmdBackupList(_ invocation) (tea.Model, tea.Cmd) {
	if a.client == nil {
		a.setErr(text.StatusDaemonUnavailable)
		return a, nil
	}
	a.setStatus(text.StatusUsage, "Listing local & remote backup-store snapshots…")
	client := a.client
	return a, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		var res proto.BackupListResult
		err := client.Call(ctx, proto.MethodBackupList, proto.BackupListParams{IncludeRemote: true}, &res)
		return backupListLoadedMsg{res: res, err: err}
	}
}

func (a *App) handleBackupStatusLoaded(m backupStatusLoadedMsg) (tea.Model, tea.Cmd) {
	if m.err != nil {
		a.setErr(text.StatusGeneric, "backup status failed: "+m.err.Error())
		return a, nil
	}
	st := m.res
	if !st.RemoteConfigured {
		a.backupConnection = serviceNoKey
	} else if st.RemoteConnected {
		a.backupConnection = serviceConnected
	} else {
		a.backupConnection = serviceFailed
	}

	role := st.HostRole
	if role == "" {
		role = config.HostRoleCtl
	}
	lines := []string{
		fmt.Sprintf("Host role      : %s", role),
		fmt.Sprintf("Local dir      : %s", st.BackupsDir),
		fmt.Sprintf("Local backups  : %d (latest: %s)", st.LocalCount, nonEmptyOrDash(st.LatestLocal)),
		"",
		fmt.Sprintf("Backup-store   : %s", nonEmptyOrDash(st.RemoteProvider)),
		fmt.Sprintf("Target         : %s", nonEmptyOrDash(st.RemoteTarget)),
		fmt.Sprintf("Method         : %s", nonEmptyOrDash(st.RemoteMethod)),
		fmt.Sprintf("Status         : %s", nonEmptyOrDash(st.RemoteMessage)),
		"",
		"Commands:",
		"  :backup.run   — create a local SQLite hot backup on the daemon",
		"  :backup.push  — hot backup + upload to backup-store (e.g. Backblaze B2)",
		"  :backup.list  — list local and remote backups",
	}
	if role == config.HostRoleVPS {
		lines = append(lines, "", "VPS mode: secrets are read-only here; manage keys on ctl via `just ctl-secrets-keyring-set`.")
	} else {
		lines = append(lines, "", "Controller mode: manage B2 keys via `just ctl-secrets-keyring-set --entry backup.b2.secret`.")
	}
	a.overlays = append(a.overlays, overlay.NewNoticeOverlay(a.theme, "Backup & Backup-Store Status", lines))
	return a, a.broadcast(pane.ServiceStatusChangedMsg{
		ActiveAI:     a.activeAIString(),
		ActiveSearch: a.activeSearchString(),
		ActiveBackup: a.activeBackupString(),
		ActiveDaemon: a.activeDaemonString(),
	})
}

func (a *App) handleBackupRunCompleted(m backupRunCompletedMsg) (tea.Model, tea.Cmd) {
	if m.err != nil {
		a.setErr(text.StatusGeneric, m.err.Error())
		return a, nil
	}
	sizeKB := float64(m.res.SizeBytes) / 1024.0
	if m.res.RemoteUsed {
		a.backupConnection = serviceConnected
		a.setStatus(text.StatusUsage, fmt.Sprintf("Backed up %s (%.1f KB) -> %s (%s)", filepath.Base(m.res.LocalPath), sizeKB, m.res.RemotePath, m.res.Method))
	} else {
		a.setStatus(text.StatusUsage, fmt.Sprintf("Local hot backup saved: %s (%.1f KB)", filepath.Base(m.res.LocalPath), sizeKB))
	}
	return a, a.broadcast(pane.ServiceStatusChangedMsg{
		ActiveAI:     a.activeAIString(),
		ActiveSearch: a.activeSearchString(),
		ActiveBackup: a.activeBackupString(),
		ActiveDaemon: a.activeDaemonString(),
	})
}

func (a *App) handleBackupListLoaded(m backupListLoadedMsg) (tea.Model, tea.Cmd) {
	if m.err != nil {
		a.setErr(text.StatusGeneric, "backup list failed: "+m.err.Error())
		return a, nil
	}
	res := m.res
	lines := []string{
		fmt.Sprintf("Host role: %s   Local dir: %s", nonEmptyOrDash(res.HostRole), res.BackupsDir),
		"",
		fmt.Sprintf("Local backups (%d):", len(res.Local)),
	}
	if len(res.Local) == 0 {
		lines = append(lines, "  (none — run :backup.run)")
	} else {
		limit := min(len(res.Local), 10)
		for _, it := range res.Local[:limit] {
			lines = append(lines, fmt.Sprintf("  %-36s %8.1f KB  %s", it.Name, float64(it.SizeBytes)/1024.0, it.ModTime.Format("2006-01-02 15:04 UTC")))
		}
	}
	lines = append(lines, "", fmt.Sprintf("Remote backup-store (%s):", nonEmptyOrDash(res.RemoteTarget)))
	if res.RemoteError != "" {
		lines = append(lines, "  error: "+res.RemoteError)
	} else if len(res.Remote) == 0 {
		lines = append(lines, "  (none or not configured — run :backup.push)")
	} else {
		limit := min(len(res.Remote), 10)
		for _, it := range res.Remote[:limit] {
			lines = append(lines, fmt.Sprintf("  %-36s %8.1f KB  %s", it.Name, float64(it.SizeBytes)/1024.0, it.ModTime.Format("2006-01-02 15:04 UTC")))
		}
	}
	a.overlays = append(a.overlays, overlay.NewNoticeOverlay(a.theme, "Backups (Local & Backup-Store)", lines))
	return a, nil
}

func nonEmptyOrDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
