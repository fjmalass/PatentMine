package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"patentmine/internal/ai"
	"patentmine/internal/backupstore"
	"patentmine/internal/config"
	"patentmine/internal/crawl"
	"patentmine/internal/domain"
	"patentmine/internal/engine"
	"patentmine/internal/epo"
	"patentmine/internal/observability"
	"patentmine/internal/remind"
	"patentmine/internal/rpc"
	"patentmine/internal/store"
	"patentmine/internal/store/sqlite"
	appversion "patentmine/internal/version"
)

// runServe starts the engine daemon: it owns the database and serves every
// thin client over a unix socket until it receives an interrupt.
func runServe(_ []string) int {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		return fail(err)
	}
	telemetry, err := openObservability(cfg, "daemon")
	if err != nil {
		return fail(err)
	}
	defer func() { _ = telemetry.Close() }()
	fmt.Printf("patentmine daemon %s starting\n", appversion.String())
	reportPaths(os.Stdout, cfg)
	telemetry.Logger.InfoContext(ctx, "daemon starting",
		slog.String("build_version", appversion.String()),
		slog.String("db_path", string(cfg.DBPath)),
		slog.String("socket_path", string(cfg.SocketPath)),
		slog.String("logs_dir", string(cfg.LogsDir)))

	repo, err := sqlite.OpenWithMetrics(ctx, string(cfg.DBPath), telemetry.Metrics)
	if err != nil {
		telemetry.Logger.ErrorContext(ctx, "open sqlite failed", slog.String("error", err.Error()))
		return fail(err)
	}
	defer func() { _ = repo.Close() }()

	eng, err := buildEngine(ctx, cfg, repo, telemetry)
	if err != nil {
		telemetry.Logger.ErrorContext(ctx, "build engine failed", slog.String("error", err.Error()))
		return fail(err)
	}
	defer eng.Close()

	if err := writePIDFile(cfg.PIDPath); err != nil {
		telemetry.Logger.ErrorContext(ctx, "write pid file failed", slog.String("pid_path", string(cfg.PIDPath)), slog.String("error", err.Error()))
		return fail(err)
	}
	defer func() { _ = os.Remove(string(cfg.PIDPath)) }()

	// Clear a socket left behind by a previous run before binding.
	if err := os.Remove(string(cfg.SocketPath)); err != nil && !os.IsNotExist(err) {
		telemetry.Logger.ErrorContext(ctx, "remove stale socket failed", slog.String("socket_path", string(cfg.SocketPath)), slog.String("error", err.Error()))
		return fail(err)
	}
	ln, err := net.Listen("unix", string(cfg.SocketPath))
	if err != nil {
		telemetry.Logger.ErrorContext(ctx, "listen failed", slog.String("socket_path", string(cfg.SocketPath)), slog.String("error", err.Error()))
		return fail(err)
	}
	defer func() { _ = os.Remove(string(cfg.SocketPath)) }()

	backupMgr := &backupstore.Manager{
		HostRole:   cfg.HostRole,
		BackupsDir: filepath.Join(string(cfg.HomeDir), "backups"),
		HotBackup:  repo.Backup,
		Remote: backupstore.NewB2Store(backupstore.B2Config{
			Provider:     cfg.BackupProvider,
			Bucket:       cfg.BackupBucket,
			KeyID:        cfg.BackupB2KeyID,
			Secret:       cfg.BackupB2Secret,
			APIURL:       cfg.BackupB2APIURL,
			RcloneRemote: cfg.BackupRcloneRemote,
		}),
	}

	fmt.Printf("patentmine daemon %s (%s) listening on %s\n", appversion.String(), cfg.HostRole, cfg.SocketPath)
	telemetry.Logger.InfoContext(ctx, "daemon listening", slog.String("host_role", cfg.HostRole), slog.String("socket_path", string(cfg.SocketPath)))
	if err := rpc.NewServer(eng, cfg.USPTOAPIKey != "",
		rpc.WithHostRole(cfg.HostRole),
		rpc.WithBackupManager(backupMgr),
		rpc.WithActivityLogsDir(string(cfg.LogsDir)),
		rpc.WithBackupConfigured(cfg.BackupConfigured())).Serve(ctx, ln); err != nil {
		telemetry.Logger.ErrorContext(ctx, "rpc server stopped with error", slog.String("error", err.Error()))
		return fail(err)
	}
	fmt.Println("patentmine daemon stopped")
	telemetry.Logger.InfoContext(ctx, "daemon stopped")

	// Perform clean shutdown database backup using a fresh context with timeout
	backupsDir := filepath.Join(string(cfg.HomeDir), "backups")
	_ = os.MkdirAll(backupsDir, 0755)
	shutdownBackupName := fmt.Sprintf("patentmine-shutdown-%s.db", time.Now().Format(domain.FileTimestampLayout))
	shutdownBackupPath := filepath.Join(backupsDir, shutdownBackupName)

	backupCtx, backupCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer backupCancel()

	telemetry.Logger.InfoContext(backupCtx, "performing clean shutdown database backup", slog.String("path", shutdownBackupPath))
	fmt.Printf("Performing clean shutdown database backup to %s...\n", shutdownBackupPath)
	if err := repo.Backup(backupCtx, shutdownBackupPath); err != nil {
		telemetry.Logger.WarnContext(backupCtx, "shutdown backup failed", slog.String("error", err.Error()))
		fmt.Fprintf(os.Stderr, "warning: shutdown database backup failed: %v\n", err)
	} else {
		telemetry.Logger.InfoContext(backupCtx, "shutdown database backup created successfully", slog.String("path", shutdownBackupPath))
		fmt.Printf("Shutdown database backup created successfully: %s\n", shutdownBackupPath)
	}

	return 0
}

// buildEngine assembles the ingest pipeline and the engine.
func buildEngine(ctx context.Context, cfg config.Config, repo *sqlite.Repo, telemetry *observability.Runtime) (*engine.Engine, error) {
	// patentsDir is pre-created by config.Load; no need to MkdirAll here.
	patentsDir := string(cfg.PatentsDir)
	sources := []crawl.Source{
		crawl.NewFileSource(patentsDir),
		crawl.NewUSPTOSource(cfg.USPTOAPIKey),
		crawl.NewGoogleSource(),
	}
	registry := crawl.NewRegistry(sources...).WithSourceMode(string(cfg.SourceMode)).WithMetrics(telemetry.Metrics).WithLogger(telemetry.Logger)
	cachingRepo := store.NewCache(repo)
	crawler := crawl.NewCrawler(registry, cachingRepo, crawl.CrawlConfig{}).WithMetrics(telemetry.Metrics).WithLogger(telemetry.Logger)
	crawl.Metrics = telemetry.Metrics
	crawlCfg := crawler.Config()
	// The drafting subsystem reuses the configured AI provider (local Ollama or
	// cloud Gemini) and writes rendered .docx into the IDS export base.
	drafter := ai.NewDrafter(ai.DrafterConfig{
		Provider:     cfg.AIProvider,
		GeminiAPIKey: cfg.GeminiAPIKey,
		GeminiModel:  cfg.GeminiModel,
		OllamaHost:   cfg.OllamaHost,
		OllamaModel:  cfg.OllamaModel,
		OpenAIAPIKey: cfg.OpenAIAPIKey,
		OpenAIModel:  cfg.OpenAIModel,
	})
	// Deadline reminders: an opt-in SMTP email notifier, otherwise a no-op (the
	// in-app deadline surface is always available).
	notifier := remind.NewNotifier(remind.EmailConfig{
		Enabled:  cfg.ReminderEmailEnabled,
		Host:     cfg.ReminderSMTPHost,
		Port:     cfg.ReminderSMTPPort,
		Username: cfg.ReminderSMTPUser,
		Password: cfg.ReminderSMTPPassword,
		From:     cfg.ReminderEmailFrom,
		To:       cfg.ReminderEmailTo,
	})
	eng := engine.New(ctx, cachingRepo, crawl.Factory(crawler),
		engine.WithFileImporter(crawler),
		engine.WithNotifier(notifier),
		engine.WithCrawlMaxDepth(crawlCfg.MaxDepth),
		engine.WithCrawlWorkers(cfg.CrawlWorkers),
		engine.WithCPCLookup(crawl.LookupCPCDescription),
		engine.WithLogger(telemetry.Logger),
		engine.WithActivityRecorder(telemetry.Activity),
		engine.WithMetrics(telemetry.Metrics),
		engine.WithSourceModeController(registry),
		engine.WithDocsDir(cfg.DocsDir),
		engine.WithDocsExportDir(cfg.DocsExportDir),
		engine.WithDrafter(drafter),
		engine.WithUSPTOAPIKey(cfg.USPTOAPIKey),
		engine.WithPatentsDir(patentsDir),
		engine.WithUSPTOSearcher(func(ctx context.Context, number domain.PatentNumber) ([]domain.USPTOCandidate, error) {
			return crawl.SearchUSPTO(ctx, cfg.USPTOAPIKey, number)
		}),
		engine.WithUSPTOAssignmentFetcher(crawl.FetchUSPTOAssignments),
		engine.WithEPORenewalValidationFetcher(func(ctx context.Context, number domain.PatentNumber) ([]domain.PatentValidation, []domain.RenewalLegalEvent, error) {
			return epo.FetchValidations(ctx, cfg.EPOOPSBaseURL, cfg.EPOOPSConsumerKey, cfg.EPOOPSConsumerSecret, number)
		}),
	)
	// Deliver deadline reminders on a daily tick when an email channel is
	// configured; the in-app deadline surface needs no loop.
	if notifier.Enabled() {
		eng.StartReminderLoop(ctx, 24*time.Hour)
	}
	return eng, nil
}

// fail prints err and returns the failure exit code.
func fail(err error) int {
	fmt.Fprintln(os.Stderr, "patentmine:", err)
	return 1
}

func writePIDFile(path config.Path) error {
	return os.WriteFile(string(path), []byte(strconv.Itoa(os.Getpid())+"\n"), 0o644)
}
