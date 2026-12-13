package command

import "patentmine/internal/proto"

func backupCommands() []Command {
	return []Command{
		{
			ID:      BackupStatus,
			Name:    "backup.status",
			Aliases: []string{"backup-status"},
			Usage:   ":backup.status",
			Kind:    KindEngine,
			Method:  proto.MethodBackupStatus,
		},
		{
			ID:      BackupRun,
			Name:    "backup.run",
			Aliases: []string{"backup", "backup-local"},
			Usage:   ":backup.run",
			Kind:    KindEngine,
			Method:  proto.MethodBackupRun,
		},
		{
			ID:      BackupPush,
			Name:    "backup.push",
			Aliases: []string{"backup-store", "backup-b2"},
			Usage:   ":backup.push",
			Kind:    KindEngine,
			Method:  proto.MethodBackupRun,
		},
		{
			ID:      BackupList,
			Name:    "backup.list",
			Aliases: []string{"backups"},
			Usage:   ":backup.list",
			Kind:    KindEngine,
			Method:  proto.MethodBackupList,
		},
	}
}
