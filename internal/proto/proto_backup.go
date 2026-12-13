package proto

import "time"

// BackupStatusResult reports daemon-owned local backup state and remote
// backup-store connectivity (never raw credentials).
type BackupStatusResult struct {
	HostRole         string `json:"host_role"`
	BackupsDir       string `json:"backups_dir"`
	LocalCount       int    `json:"local_count"`
	LatestLocal      string `json:"latest_local,omitempty"`
	RemoteConfigured bool   `json:"remote_configured"`
	RemoteConnected  bool   `json:"remote_connected"`
	RemoteProvider   string `json:"remote_provider,omitempty"`
	RemoteTarget     string `json:"remote_target,omitempty"`
	RemoteMethod     string `json:"remote_method,omitempty"`
	RemoteMessage    string `json:"remote_message,omitempty"`
}

// BackupRunParams asks the daemon to create a consistent hot SQLite backup and
// optionally upload it to the configured remote backup-store (e.g., B2).
type BackupRunParams struct {
	PushRemote bool `json:"push_remote,omitempty"`
}

// BackupRunResult describes the completed backup and optional remote upload.
type BackupRunResult struct {
	LocalPath  string `json:"local_path"`
	SizeBytes  int64  `json:"size_bytes"`
	RemotePath string `json:"remote_path,omitempty"`
	RemoteUsed bool   `json:"remote_used"`
	Method     string `json:"method,omitempty"`
	DurationMS int64  `json:"duration_ms"`
}

// BackupListParams requests local and optionally remote backup listings.
type BackupListParams struct {
	IncludeRemote bool `json:"include_remote,omitempty"`
}

// BackupEntry describes one local or remote backup file.
type BackupEntry struct {
	Name      string    `json:"name"`
	SizeBytes int64     `json:"size_bytes"`
	ModTime   time.Time `json:"mod_time"`
}

// BackupListResult returns local and remote backups owned by the daemon.
type BackupListResult struct {
	HostRole       string        `json:"host_role"`
	BackupsDir     string        `json:"backups_dir"`
	RemoteTarget   string        `json:"remote_target,omitempty"`
	Local          []BackupEntry `json:"local,omitempty"`
	Remote         []BackupEntry `json:"remote,omitempty"`
	RemoteError    string        `json:"remote_error,omitempty"`
}
