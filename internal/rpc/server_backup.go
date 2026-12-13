package rpc

import (
	"context"
	"encoding/json"
	"fmt"

	"patentmine/internal/proto"
)

func (s *Server) backupStatus(ctx context.Context, _ json.RawMessage) (any, error) {
	if s.backupManager == nil {
		role := s.hostRole
		if role == "" {
			role = "ctl"
		}
		return proto.BackupStatusResult{
			HostRole:         role,
			RemoteConfigured: s.backupConfigured,
			RemoteMessage:    "backup manager not initialized on daemon",
		}, nil
	}
	st := s.backupManager.Status(ctx)
	return proto.BackupStatusResult{
		HostRole:         st.HostRole,
		BackupsDir:       st.BackupsDir,
		LocalCount:       st.LocalCount,
		LatestLocal:      st.LatestLocal,
		RemoteConfigured: st.RemoteConfigured,
		RemoteConnected:  st.RemoteConnected,
		RemoteProvider:   st.RemoteProvider,
		RemoteTarget:     st.RemoteTarget,
		RemoteMethod:     st.RemoteMethod,
		RemoteMessage:    st.RemoteMessage,
	}, nil
}

func (s *Server) backupRun(ctx context.Context, raw json.RawMessage) (any, error) {
	if s.backupManager == nil {
		return nil, fmt.Errorf("backup manager not initialized on daemon")
	}
	params, err := decodeParams[proto.BackupRunParams](raw)
	if err != nil {
		return nil, err
	}
	res, err := s.backupManager.Run(ctx, params.PushRemote)
	if err != nil {
		return nil, err
	}
	return proto.BackupRunResult{
		LocalPath:  res.LocalPath,
		SizeBytes:  res.SizeBytes,
		RemotePath: res.RemotePath,
		RemoteUsed: res.RemoteUsed,
		Method:     res.Method,
		DurationMS: res.Duration.Milliseconds(),
	}, nil
}

func (s *Server) backupList(ctx context.Context, raw json.RawMessage) (any, error) {
	if s.backupManager == nil {
		return nil, fmt.Errorf("backup manager not initialized on daemon")
	}
	params, err := decodeParams[proto.BackupListParams](raw)
	if err != nil {
		return nil, err
	}
	localItems, err := s.backupManager.ListLocal()
	if err != nil {
		return nil, err
	}
	out := proto.BackupListResult{
		HostRole:   s.backupManager.HostRole,
		BackupsDir: s.backupManager.BackupsDir,
	}
	for _, it := range localItems {
		out.Local = append(out.Local, proto.BackupEntry{
			Name:      it.Name,
			SizeBytes: it.SizeBytes,
			ModTime:   it.ModTime,
		})
	}
	if s.backupManager.Remote != nil {
		out.RemoteTarget = s.backupManager.Remote.Target()
	}
	if params.IncludeRemote {
		remoteItems, rerr := s.backupManager.ListRemote(ctx)
		if rerr != nil {
			out.RemoteError = rerr.Error()
		} else {
			for _, it := range remoteItems {
				out.Remote = append(out.Remote, proto.BackupEntry{
					Name:      it.Name,
					SizeBytes: it.SizeBytes,
					ModTime:   it.ModTime,
				})
			}
		}
	}
	return out, nil
}
