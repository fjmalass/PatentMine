// Package backupstore provides a pluggable remote backup-store abstraction
// (starting with Backblaze B2 via rclone or native B2 HTTP API) and a daemon-side
// Manager that coordinates consistent SQLite hot backups and remote uploads.
//
// Thin clients (TUI, REST API) never touch backup credentials or invoke rclone
// directly: they call the daemon over RPC, which delegates to Manager.
package backupstore

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// CheckResult describes connectivity to a remote backup store.
type CheckResult struct {
	Configured bool
	Connected  bool
	Provider   string
	Target     string
	Method     string // "rclone" | "b2-api" | "none"
	Message    string
	Duration   time.Duration
}

// RemoteObject describes one backup file stored remotely.
type RemoteObject struct {
	Name      string
	SizeBytes int64
	ModTime   time.Time
}

// UploadResult summarizes one remote backup upload.
type UploadResult struct {
	RemotePath string
	SizeBytes  int64
	Method     string
	Duration   time.Duration
}

// Store is the pluggable remote backup-store interface (Backblaze B2 today;
// S3/GCS/restic can implement the same interface).
type Store interface {
	Provider() string
	Target() string
	Configured() bool
	Check(ctx context.Context) CheckResult
	Upload(ctx context.Context, localPath, remoteName string) (UploadResult, error)
	List(ctx context.Context, prefix string) ([]RemoteObject, error)
}

// B2Config holds Backblaze B2 settings for B2Store.
type B2Config struct {
	Provider     string
	Bucket       string
	Prefix       string // optional folder prefix inside bucket (default "patentmine-backups")
	KeyID        string
	Secret       string
	APIURL       string // default "https://api.backblazeb2.com"
	RcloneRemote string // default "b2"
}

// B2Store implements Store for Backblaze B2, using rclone when available
// (injecting credentials via environment variables, never argv) and falling
// back to the native Backblaze B2 HTTP API so uploads and checks work even
// without rclone installed.
type B2Store struct {
	cfg        B2Config
	httpClient *http.Client
}

// NewB2Store constructs a Backblaze B2 backup store.
func NewB2Store(cfg B2Config) *B2Store {
	if strings.TrimSpace(cfg.Provider) == "" {
		cfg.Provider = "b2"
	}
	if strings.TrimSpace(cfg.APIURL) == "" {
		cfg.APIURL = "https://api.backblazeb2.com"
	}
	if strings.TrimSpace(cfg.RcloneRemote) == "" {
		cfg.RcloneRemote = "b2"
	}
	if strings.TrimSpace(cfg.Prefix) == "" {
		cfg.Prefix = "patentmine-backups"
	}
	return &B2Store{
		cfg:        cfg,
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

func (s *B2Store) Provider() string { return s.cfg.Provider }

func (s *B2Store) Target() string {
	if strings.TrimSpace(s.cfg.Bucket) == "" {
		return ""
	}
	return s.cfg.RcloneRemote + ":" + s.cfg.Bucket + "/" + strings.Trim(s.cfg.Prefix, "/")
}

func (s *B2Store) Configured() bool {
	if strings.TrimSpace(s.cfg.Bucket) == "" {
		return false
	}
	if strings.TrimSpace(s.cfg.KeyID) != "" && strings.TrimSpace(s.cfg.Secret) != "" {
		return true
	}
	// Allow rclone-only configured remote when rclone is installed.
	_, err := exec.LookPath("rclone")
	return err == nil && strings.TrimSpace(s.cfg.RcloneRemote) != ""
}

func (s *B2Store) hasNativeKeys() bool {
	return strings.TrimSpace(s.cfg.KeyID) != "" && strings.TrimSpace(s.cfg.Secret) != ""
}

func (s *B2Store) rcloneEnv() []string {
	env := os.Environ()
	if !s.hasNativeKeys() {
		return env
	}
	name := rcloneConfigEnvName(s.cfg.RcloneRemote)
	return append(env,
		"RCLONE_CONFIG_"+name+"_TYPE=b2",
		"RCLONE_CONFIG_"+name+"_ACCOUNT="+s.cfg.KeyID,
		"RCLONE_CONFIG_"+name+"_KEY="+s.cfg.Secret,
	)
}

func rcloneConfigEnvName(remote string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(strings.TrimSpace(remote)) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

// Check verifies connectivity to Backblaze B2 via rclone (if installed) or the
// native B2 API (if B2 keys are configured).
func (s *B2Store) Check(ctx context.Context) CheckResult {
	start := time.Now()
	res := CheckResult{
		Configured: s.Configured(),
		Provider:   s.Provider(),
		Target:     s.Target(),
		Method:     "none",
	}
	if !res.Configured {
		res.Message = "backup-store not configured (set PATENTMINE_BACKUP_BUCKET and B2 keys)"
		res.Duration = time.Since(start)
		return res
	}

	if _, err := exec.LookPath("rclone"); err == nil {
		target := s.cfg.RcloneRemote + ":" + s.cfg.Bucket
		cmd := exec.CommandContext(ctx, "rclone", "lsd", target)
		cmd.Env = s.rcloneEnv()
		out, err := cmd.CombinedOutput()
		if err == nil {
			res.Connected = true
			res.Method = "rclone"
			res.Message = "connected via rclone to " + target
			res.Duration = time.Since(start)
			return res
		}
		if !s.hasNativeKeys() {
			res.Method = "rclone"
			res.Message = fmt.Sprintf("rclone failed: %s", firstNonEmptyLine(string(out), err.Error()))
			res.Duration = time.Since(start)
			return res
		}
	}

	// Native Backblaze B2 API check.
	res.Method = "b2-api"
	auth, err := s.b2Authorize(ctx)
	if err != nil {
		res.Message = "B2 authorize failed: " + err.Error()
		res.Duration = time.Since(start)
		return res
	}
	if _, err := s.b2FindBucketID(ctx, auth); err != nil {
		res.Message = "B2 bucket check failed: " + err.Error()
		res.Duration = time.Since(start)
		return res
	}
	res.Connected = true
	res.Message = "connected via B2 API to bucket " + s.cfg.Bucket
	res.Duration = time.Since(start)
	return res
}

// Upload sends localPath to the configured Backblaze B2 bucket under Prefix.
func (s *B2Store) Upload(ctx context.Context, localPath, remoteName string) (UploadResult, error) {
	if !s.Configured() {
		return UploadResult{}, fmt.Errorf("backup-store: not configured")
	}
	info, err := os.Stat(localPath)
	if err != nil {
		return UploadResult{}, fmt.Errorf("backup-store: stat %s: %w", localPath, err)
	}
	start := time.Now()
	keyPath := strings.Trim(s.cfg.Prefix, "/") + "/" + filepath.Base(remoteName)

	if _, err := exec.LookPath("rclone"); err == nil {
		dest := s.cfg.RcloneRemote + ":" + s.cfg.Bucket + "/" + keyPath
		cmd := exec.CommandContext(ctx, "rclone", "copyto", localPath, dest)
		cmd.Env = s.rcloneEnv()
		if out, err := cmd.CombinedOutput(); err == nil {
			return UploadResult{
				RemotePath: dest,
				SizeBytes:  info.Size(),
				Method:     "rclone",
				Duration:   time.Since(start),
			}, nil
		} else if !s.hasNativeKeys() {
			return UploadResult{}, fmt.Errorf("backup-store: rclone upload failed: %s", firstNonEmptyLine(string(out), err.Error()))
		}
	}

	// Fallback: native Backblaze B2 upload API.
	if !s.hasNativeKeys() {
		return UploadResult{}, fmt.Errorf("backup-store: B2 keys required when rclone is unavailable")
	}
	if err := s.b2UploadFile(ctx, localPath, keyPath); err != nil {
		return UploadResult{}, err
	}
	return UploadResult{
		RemotePath: s.cfg.Provider + ":" + s.cfg.Bucket + "/" + keyPath,
		SizeBytes:  info.Size(),
		Method:     "b2-api",
		Duration:   time.Since(start),
	}, nil
}

// List returns backups currently stored in the remote bucket under Prefix.
func (s *B2Store) List(ctx context.Context, prefix string) ([]RemoteObject, error) {
	if !s.Configured() {
		return nil, nil
	}
	if strings.TrimSpace(prefix) == "" {
		prefix = strings.Trim(s.cfg.Prefix, "/")
	}

	if _, err := exec.LookPath("rclone"); err == nil {
		target := s.cfg.RcloneRemote + ":" + s.cfg.Bucket + "/" + strings.Trim(prefix, "/")
		cmd := exec.CommandContext(ctx, "rclone", "lsjson", target)
		cmd.Env = s.rcloneEnv()
		if out, err := cmd.Output(); err == nil {
			var raw []struct {
				Name    string    `json:"Name"`
				Size    int64     `json:"Size"`
				ModTime time.Time `json:"ModTime"`
				IsDir   bool      `json:"IsDir"`
			}
			if err := json.Unmarshal(out, &raw); err == nil {
				var items []RemoteObject
				for _, r := range raw {
					if r.IsDir {
						continue
					}
					items = append(items, RemoteObject{Name: r.Name, SizeBytes: r.Size, ModTime: r.ModTime})
				}
				sort.Slice(items, func(i, j int) bool { return items[i].ModTime.After(items[j].ModTime) })
				return items, nil
			}
		}
	}

	if !s.hasNativeKeys() {
		return nil, nil
	}
	return s.b2ListFiles(ctx, strings.Trim(prefix, "/")+"/")
}

type b2Auth struct {
	AccountID          string `json:"accountId"`
	APIURL             string `json:"apiUrl"`
	AuthorizationToken string `json:"authorizationToken"`
}

func (s *B2Store) b2Authorize(ctx context.Context) (b2Auth, error) {
	endpoint := strings.TrimRight(s.cfg.APIURL, "/") + "/b2api/v2/b2_authorize_account"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return b2Auth{}, err
	}
	cred := base64.StdEncoding.EncodeToString([]byte(s.cfg.KeyID + ":" + s.cfg.Secret))
	req.Header.Set("Authorization", "Basic "+cred)
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return b2Auth{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return b2Auth{}, fmt.Errorf("status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var out b2Auth
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return b2Auth{}, err
	}
	return out, nil
}

func (s *B2Store) b2FindBucketID(ctx context.Context, auth b2Auth) (string, error) {
	payload, _ := json.Marshal(map[string]string{
		"accountId":  auth.AccountID,
		"bucketName": s.cfg.Bucket,
	})
	endpoint := strings.TrimRight(auth.APIURL, "/") + "/b2api/v2/b2_list_buckets"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", auth.AuthorizationToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return "", fmt.Errorf("status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var out struct {
		Buckets []struct {
			BucketID   string `json:"bucketId"`
			BucketName string `json:"bucketName"`
		} `json:"buckets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	for _, b := range out.Buckets {
		if b.BucketName == s.cfg.Bucket {
			return b.BucketID, nil
		}
	}
	return "", fmt.Errorf("bucket %q not found", s.cfg.Bucket)
}

func (s *B2Store) b2UploadFile(ctx context.Context, localPath, keyPath string) error {
	auth, err := s.b2Authorize(ctx)
	if err != nil {
		return fmt.Errorf("b2 authorize: %w", err)
	}
	bucketID, err := s.b2FindBucketID(ctx, auth)
	if err != nil {
		return fmt.Errorf("b2 bucket: %w", err)
	}
	upReqBody, _ := json.Marshal(map[string]string{"bucketId": bucketID})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(auth.APIURL, "/")+"/b2api/v2/b2_get_upload_url", bytes.NewReader(upReqBody))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", auth.AuthorizationToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("b2_get_upload_url status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var upURL struct {
		UploadURL          string `json:"uploadUrl"`
		AuthorizationToken string `json:"authorizationToken"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&upURL); err != nil {
		return err
	}

	data, err := os.ReadFile(localPath)
	if err != nil {
		return err
	}
	sum := sha1.Sum(data)
	uploadReq, err := http.NewRequestWithContext(ctx, http.MethodPost, upURL.UploadURL, bytes.NewReader(data))
	if err != nil {
		return err
	}
	uploadReq.Header.Set("Authorization", upURL.AuthorizationToken)
	uploadReq.Header.Set("X-Bz-File-Name", url.PathEscape(keyPath))
	uploadReq.Header.Set("Content-Type", "application/octet-stream")
	uploadReq.Header.Set("X-Bz-Content-Sha1", hex.EncodeToString(sum[:]))
	uploadResp, err := s.httpClient.Do(uploadReq)
	if err != nil {
		return err
	}
	defer uploadResp.Body.Close()
	if uploadResp.StatusCode < 200 || uploadResp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(uploadResp.Body, 512))
		return fmt.Errorf("b2_upload_file status %d: %s", uploadResp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

func (s *B2Store) b2ListFiles(ctx context.Context, prefix string) ([]RemoteObject, error) {
	auth, err := s.b2Authorize(ctx)
	if err != nil {
		return nil, err
	}
	bucketID, err := s.b2FindBucketID(ctx, auth)
	if err != nil {
		return nil, err
	}
	payload, _ := json.Marshal(map[string]any{
		"bucketId":     bucketID,
		"prefix":       prefix,
		"maxFileCount": 100,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(auth.APIURL, "/")+"/b2api/v2/b2_list_file_names", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", auth.AuthorizationToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("b2_list_file_names status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var out struct {
		Files []struct {
			FileName        string `json:"fileName"`
			ContentLength   int64  `json:"contentLength"`
			UploadTimestamp int64  `json:"uploadTimestamp"`
		} `json:"files"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	items := make([]RemoteObject, 0, len(out.Files))
	for _, f := range out.Files {
		items = append(items, RemoteObject{
			Name:      filepath.Base(f.FileName),
			SizeBytes: f.ContentLength,
			ModTime:   time.UnixMilli(f.UploadTimestamp).UTC(),
		})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ModTime.After(items[j].ModTime) })
	return items, nil
}

func firstNonEmptyLine(s, fallback string) string {
	for _, line := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			return t
		}
	}
	return fallback
}
