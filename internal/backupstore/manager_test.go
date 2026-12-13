package backupstore

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type fakeStore struct {
	configured bool
	connected  bool
	uploaded   []string
	objects    []RemoteObject
}

func (f *fakeStore) Provider() string { return "b2" }
func (f *fakeStore) Target() string   { return "b2:test-bucket/patentmine-backups" }
func (f *fakeStore) Configured() bool { return f.configured }
func (f *fakeStore) Check(_ context.Context) CheckResult {
	return CheckResult{
		Configured: f.configured,
		Connected:  f.connected,
		Provider:   f.Provider(),
		Target:     f.Target(),
		Method:     "b2-api",
		Message:    "ok",
	}
}
func (f *fakeStore) Upload(_ context.Context, localPath, remoteName string) (UploadResult, error) {
	info, err := os.Stat(localPath)
	if err != nil {
		return UploadResult{}, err
	}
	f.uploaded = append(f.uploaded, remoteName)
	f.objects = append(f.objects, RemoteObject{Name: remoteName, SizeBytes: info.Size(), ModTime: time.Now().UTC()})
	return UploadResult{
		RemotePath: f.Target() + "/" + remoteName,
		SizeBytes:  info.Size(),
		Method:     "b2-api",
	}, nil
}
func (f *fakeStore) List(_ context.Context, _ string) ([]RemoteObject, error) {
	return f.objects, nil
}

func TestManagerLocalAndRemoteBackup(t *testing.T) {
	dir := t.TempDir()
	fake := &fakeStore{configured: true, connected: true}
	mgr := &Manager{
		HostRole:   "ctl",
		BackupsDir: filepath.Join(dir, "backups"),
		HotBackup: func(_ context.Context, dest string) error {
			return os.WriteFile(dest, []byte("sqlite-backup-bytes"), 0o600)
		},
		Remote: fake,
	}

	st := mgr.Status(context.Background())
	if st.HostRole != "ctl" || !st.RemoteConfigured || !st.RemoteConnected || st.LocalCount != 0 {
		t.Fatalf("unexpected initial status: %+v", st)
	}

	res, err := mgr.Run(context.Background(), true)
	if err != nil {
		t.Fatalf("Run(pushRemote=true): %v", err)
	}
	if !res.RemoteUsed || res.SizeBytes == 0 || len(fake.uploaded) != 1 {
		t.Fatalf("unexpected run result: %+v uploaded=%v", res, fake.uploaded)
	}

	local, err := mgr.ListLocal()
	if err != nil || len(local) != 1 {
		t.Fatalf("ListLocal: len=%d err=%v", len(local), err)
	}
	remote, err := mgr.ListRemote(context.Background())
	if err != nil || len(remote) != 1 {
		t.Fatalf("ListRemote: len=%d err=%v", len(remote), err)
	}
}
