// Package tui is the terminal client. The App is the bubbletea root: it owns
// the pane and overlay stacks and routes input, but holds no business state —
// every screen's state lives in its own Pane or Overlay. That decomposition is
// the deliberate structural defence against a god-object UI model.
//
// Input flows through one path. A key chord and a typed command both resolve
// to a command.ID and run through invoke, so the two can never diverge. Every
// command.ID is serviced by exactly one handler — an entry in appHandlers or a
// pane/overlay that lists the ID in Handles — and validateWiring fails the boot
// if any bound key or typed command would resolve to an unhandled ID.
package tui

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"patentmine/internal/ai"
	"patentmine/internal/command"
	"patentmine/internal/config"
	"patentmine/internal/domain"
	"patentmine/internal/keys"
	"patentmine/internal/observability"
	"patentmine/internal/proto"
	"patentmine/internal/rpc"
	"patentmine/internal/text"
	"patentmine/internal/tui/keymap"
	"patentmine/internal/tui/overlay"
	"patentmine/internal/tui/pane"
	"patentmine/internal/tui/render"
	appversion "patentmine/internal/version"
)

// statusRows is the bottom status line the App always draws.
const statusRows = 1

// pingTimeout bounds the startup version probe.
const pingTimeout = 5 * time.Second

// overlay box sizing.
const (
	overlayMaxWidth  = 76
	overlayMaxHeight = 22
	overlayMargin    = 4 // free space kept around the box
	overlayChrome    = 4 // border (2) + horizontal padding (2)
)

// busEventMsg carries a daemon event into the bubbletea update loop.
type busEventMsg struct{ event proto.Event }

// eventsClosedMsg signals that the daemon event stream ended.
type eventsClosedMsg struct{}

// pingLoadedMsg carries the daemon's reported build version and host role.
type pingLoadedMsg struct {
	version          string
	hostRole         string
	usptoConfigured  bool
	backupConfigured bool
	sourceMode       string
	err              error
}

type serviceConnectionLoadedMsg struct {
	uspto      serviceConnectionState
	backup     serviceConnectionState
	usptoInfo  serviceCheckInfo
	backupInfo serviceCheckInfo
}

type serviceCheckInfo struct {
	Duration             time.Duration
	StatusCode           int
	RequestBytes         int64
	ResponseBytes        int64
	Message              string
	Err                  string
	AssignmentsActivated bool
	AssignmentsMessage   string
}

type serviceConnectionState string

type serviceTelemetryStatus int64

const (
	serviceNoKey     serviceConnectionState = "no key"
	serviceChecking  serviceConnectionState = "checking"
	serviceFailed    serviceConnectionState = "failed"
	serviceConnected serviceConnectionState = "connected"

	serviceTelemetryNoKey     serviceTelemetryStatus = 0
	serviceTelemetryConnected serviceTelemetryStatus = 1
	serviceTelemetryChecking  serviceTelemetryStatus = 2
	serviceTelemetryFailed    serviceTelemetryStatus = -1
)

const (
	commandMetricGroup           = "command"
	commandMetricRunCount        = "run_count"
	commandMetricNotHandledCount = "not_handled_count"
	commandMetricHandlingTime    = "handling_time"
)

type historyCheckResultMsg struct {
	targetIndex int
	number      domain.PatentNumber
	exists      bool
	err         error
}

// invocation carries the arguments of one command request: empty for a key
// chord, populated for a typed command.
type invocation struct {
	repeat int
	args   []string
	source string
}

// commandArgProvider lets focused panes/overlays turn their current selection
// into typed command arguments. App handlers use it only when the user did not
// provide explicit args, so visual/row selection can feed commands generically.
type commandArgProvider interface {
	CommandArgs(command.ID) ([]string, bool)
}

// appHandler services one command at the App level. appHandlers is the single
// table of App-handled commands; validateWiring reads it to prove every bound
// key reaches a handler.
type appHandler func(*App, invocation) (tea.Model, tea.Cmd)

var appHandlers = map[command.ID]appHandler{
	command.Quit:                       (*App).cmdQuit,
	command.Help:                       (*App).cmdHelp,
	command.OpenSearch:                 (*App).cmdOpenSearch,
	command.OpenCommand:                (*App).cmdOpenCommand,
	command.OpenMetrics:                (*App).cmdOpenMetrics,
	command.Docs:                       (*App).cmdDocs,
	command.DocsOpen:                   (*App).cmdDocs,
	command.DocsShow:                   (*App).cmdDocsShow,
	command.DocsBrowser:                (*App).cmdDocsBrowser,
	command.BackupStatus:               (*App).cmdBackupStatus,
	command.BackupRun:                  (*App).cmdBackupRun,
	command.BackupPush:                 (*App).cmdBackupPush,
	command.BackupList:                 (*App).cmdBackupList,
	command.OpenPatentNote:             (*App).cmdOpenPatentNote,
	command.JumpMode:                   (*App).cmdJumpMode,
	command.CloseOverlay:               (*App).cmdCloseOverlay,
	command.Back:                       (*App).cmdBack,
	command.OpenDetail:                 (*App).cmdOpenDetail,
	command.OpenFullText:               (*App).cmdOpenFullText,
	command.FullTextSearch:             (*App).cmdFullTextSearch,
	command.OpenBrowser:                (*App).cmdOpenBrowser,
	command.OpenBrowserUSPTO:           (*App).cmdOpenBrowserUSPTO,
	command.OpenBrowserUSPTOGrant:      (*App).cmdOpenBrowserUSPTOGrant,
	command.OpenBrowserUSPTOPGPub:      (*App).cmdOpenBrowserUSPTOPGPub,
	command.OpenBrowserGoogle:          (*App).cmdOpenBrowserGoogle,
	command.OpenCitations:              (*App).cmdOpenCitations,
	command.OpenCitedBy:                (*App).cmdOpenCitedBy,
	command.OpenParents:                (*App).cmdOpenParents,
	command.OpenChildren:               (*App).cmdOpenChildren,
	command.OpenFamilyGraph:            (*App).cmdOpenFamilyGraph,
	command.FamilyExportMermaid:        (*App).cmdFamilyExportMermaid,
	command.OpenIDS:                    (*App).cmdOpenIDS,
	command.OpenProjects:               (*App).cmdOpenProjects,
	command.ProjectActivate:            (*App).cmdProjectActivate,
	command.ProjectClearActive:         (*App).cmdProjectClear,
	command.ProjectCreate:              (*App).cmdProjectCreate,
	command.ProjectIDSHeader:           (*App).cmdEditIDSHeader,
	command.IDSExportPDF:               (*App).cmdIDSExportPDF,
	command.AddToProject:               (*App).cmdAddToProject,
	command.AddUSPTO:                   (*App).cmdAddUSPTO,
	command.AddGoogle:                  (*App).cmdAddGoogle,
	command.AddRelated:                 (*App).cmdAddRelated,
	command.FetchUSPTO:                 (*App).cmdFetchUSPTO,
	command.FetchUSPTOPGPub:            (*App).cmdFetchUSPTOPGPub,
	command.FetchUSPTOGrant:            (*App).cmdFetchUSPTOGrant,
	command.FetchUSPTOAssignments:      (*App).cmdFetchUSPTOAssignments,
	command.FetchAssignmentsProject:    (*App).cmdFetchAssignmentsProject,
	command.Import:                     (*App).cmdImport,
	command.AddFile:                    (*App).cmdAddFile,
	command.ExportAdded:                (*App).cmdExportAdded,
	command.AddOfficeAction:            (*App).cmdAddOfficeAction,
	command.ListOfficeActions:          (*App).cmdListOfficeActions,
	command.AssignOfficeAction:         (*App).cmdAssignOfficeAction,
	command.ReleaseOfficeAction:        (*App).cmdReleaseOfficeAction,
	command.AddDocument:                (*App).cmdAddDocument,
	command.OpenDocuments:              (*App).cmdOpenDocuments,
	command.SetMatterType:              (*App).cmdSetMatterType,
	command.DraftResponse:              (*App).cmdDraftResponse,
	command.LogComm:                    (*App).cmdLogComm,
	command.OpenComms:                  (*App).cmdOpenComms,
	command.FlagConflict:               (*App).cmdFlagConflict,
	command.ListConflicts:              (*App).cmdListConflicts,
	command.LogTime:                    (*App).cmdLogTime,
	command.ValidateTime:               (*App).cmdValidateTime,
	command.ShowTime:                   (*App).cmdShowTime,
	command.ShowDeadlines:              (*App).cmdShowDeadlines,
	command.TrackRenewals:              (*App).cmdTrackRenewals,
	command.UntrackRenewals:            (*App).cmdUntrackRenewals,
	command.FetchRenewalValidations:    (*App).cmdFetchRenewalValidations,
	command.ListRenewalValidations:     (*App).cmdListRenewalValidations,
	command.SetRenewalValidation:       (*App).cmdSetRenewalValidation,
	command.SourceMode:                 (*App).cmdSourceMode,
	command.SourceCompare:              (*App).cmdSourceCompare,
	command.SourceBibs:                 (*App).cmdSourceBibs,
	command.CrawlDepthMax:              (*App).cmdCrawlDepthMax,
	command.MarkActive:                 (*App).cmdMarkActive,
	command.MarkUnderReview:            (*App).cmdMarkUnderReview,
	command.MarkIgnored:                (*App).cmdMarkIgnored,
	command.MarkDeleted:                (*App).cmdMarkDeleted,
	command.Tag:                        (*App).cmdTag,
	command.Untag:                      (*App).cmdUntag,
	command.TagTaxonomyAdd:             (*App).cmdTagTaxonomyAdd,
	command.TagTaxonomyList:            (*App).cmdTagTaxonomyList,
	command.TagPatentManage:            (*App).cmdTagPatentManage,
	command.TagTaxonomyDelete:          (*App).cmdTagTaxonomyDelete,
	command.TagStrict:                  (*App).cmdTagStrict,
	command.UntagStrict:                (*App).cmdUntagStrict,
	command.TagPatentList:              (*App).cmdTagPatentList,
	command.ClassificationTaxonomyList: (*App).cmdClassificationTaxonomyList,
	command.ClassificationLookup:       (*App).cmdClassificationLookup,
	command.OpenPatentClassifications:  (*App).cmdOpenPatentClassifications,
	command.PatentDelete:               (*App).cmdPatentDelete,
	command.ClearPatentCache:           (*App).cmdClearPatentCache,
	command.IDSCycleStatus:             (*App).cmdIDSCycleStatus,
	command.AIAnalyze:                  (*App).cmdAIAnalyze,
	command.SettingsAI:                 (*App).cmdSettingsAI,
	command.OpenAssignees:              (*App).cmdOpenAssignees,
	command.OpenAssigneesProject:       (*App).cmdOpenAssigneesProject,
	command.OpenAllAssigneesHistory:    (*App).cmdOpenAllAssigneesHistory,
	command.PatentExpirationDate:       (*App).cmdPatentExpirationDate,
	command.OpenClassificationStats:    (*App).cmdOpenClassificationStats,
	command.OpenInventors:              (*App).cmdOpenInventors,
	command.OpenInventorsDirect:        (*App).cmdOpenInventorsDirect,
	command.HistoryBack:                (*App).cmdHistoryBack,
	command.HistoryForward:             (*App).cmdHistoryForward,
	command.OpenHistory:                (*App).cmdOpenHistory,
	command.OpenActivity:               (*App).cmdOpenActivity,
	command.OpenAllNotes:               (*App).cmdOpenAllNotes,
	command.OpenOrphans:                (*App).cmdOpenOrphans,
}

// typedAcceptsArgs lists the commands whose typed form takes arguments. Every
// other typed command is rejected with a usage error when given any.
var typedAcceptsArgs = map[command.ID]bool{
	command.AddToProject:            true,
	command.AddUSPTO:                true,
	command.AddGoogle:               true,
	command.ProjectActivate:         true,
	command.ProjectCreate:           true,
	command.Import:                  true,
	command.AddFile:                 true,
	command.ExportAdded:             true,
	command.AddOfficeAction:         true,
	command.AddDocument:             true,
	command.FlagConflict:            true,
	command.SetMatterType:           true,
	command.LogTime:                 true,
	command.TrackRenewals:           true,
	command.UntrackRenewals:         true,
	command.FetchRenewalValidations: true,
	command.ListRenewalValidations:  true,
	command.SetRenewalValidation:    true,
	command.FamilyExportMermaid:     true,
	command.FetchAssignmentsProject: true,
	command.SourceMode:              true,
	command.Tag:                     true,
	command.Untag:                   true,
	command.AssignOfficeAction:      true,
	command.ReleaseOfficeAction:     true,
	command.TagTaxonomyAdd:          true,
	command.TagTaxonomyDelete:       true,
	command.TagStrict:               true,
	command.UntagStrict:             true,
	command.ClassificationLookup:    true,
	command.Filter:                  true,
	command.OpenBrowser:             true,
	command.OpenBrowserUSPTO:        true,
	command.OpenBrowserUSPTOGrant:   true,
	command.OpenBrowserUSPTOPGPub:   true,
	command.OpenBrowserGoogle:       true,
	command.DocsShow:                true,
	command.DocsBrowser:             true,
}

// App is the bubbletea root model.
type App struct {
	client          *rpc.Client
	registry        *command.Registry
	keymaps         *keymap.Keymaps
	hints           *keymap.HintCatalog
	theme           render.Theme
	text            *text.Catalog
	reader          keys.Reader
	saveLastProject func(domain.ProjectID) error

	panes      []pane.Pane
	overlays   []overlay.Overlay
	confirmCmd tea.Cmd // pending action awaiting confirmation

	history       []domain.PatentNumber
	historyCursor int

	status        string
	statusErr     bool
	width         int
	height        int
	activeProject *domain.Project
	lastProjectID domain.ProjectID
	tuiVersion    string
	daemonVersion string
	hostRole      string
	openURL       func(string) error
	notes         *notesAccumulator
	logger        *slog.Logger
	activity      *observability.Recorder
	activityDir   string
	activityMin   time.Duration
	metrics       *observability.Metrics
	focusKey      string
	focusStarted  time.Time
	focusRecorded bool

	aiProvider                ai.Provider
	geminiAPIKey              string
	geminiModel               string
	ollamaHost                string
	ollamaModel               string
	openaiAPIKey              string
	openaiModel               string
	aiTargetPatent            domain.Patent
	usptoAPIKey               string
	xmlBatch                  *xmlBatchState
	usptoConfigured           bool
	usptoConnection           serviceConnectionState
	usptoAssignmentsActivated bool
	backupConfigured          bool
	backupConnection          serviceConnectionState
	backupBucket              string
	backupRemote              string
	geminiAnalyzer            ai.Analyzer
	ollamaAnalyzer            ai.Analyzer
	openaiAnalyzer            ai.Analyzer

	notesExportDir string
	importFromDir  string
	revertPatent   domain.PatentNumber
	sourceMode     string
	lastPickerDirs map[string]string // key: projectID + ":" + purpose, value: last directory path

	// fullTextSearchTargets holds the patents a pending full-text search will
	// scan, captured when the query prompt opens (the prompt returns only text).
	fullTextSearchTargets []domain.PatentNumber

	// search is the active cross-patent full-text search dock (nil when closed).
	search *searchSession
}

// xmlBatchState tracks an in-flight multi-patent XML fetch dispatched from
// the TUI. The App owns it so the message handler can aggregate per-result
// outcomes into one running status line without re-deriving counts from the
// pane stack.
type xmlBatchState struct {
	total      int
	done       int
	cached     int
	downloaded int
	failed     int
	kind       proto.USPTOXMLKind
	startedAt  time.Time
}

type Option func(*App)

func WithLastProject(id domain.ProjectID) Option {
	return func(a *App) { a.lastProjectID = id }
}

func WithLastProjectSaver(save func(domain.ProjectID) error) Option {
	return func(a *App) { a.saveLastProject = save }
}

func WithAIConfig(provider string, geminiKey string, geminiModel string, ollamaHost string, ollamaModel string, openaiKey string, openaiModel string) Option {
	return func(a *App) {
		a.aiProvider = ai.Provider(provider)
		a.geminiAPIKey = geminiKey
		a.geminiModel = geminiModel
		a.ollamaHost = ollamaHost
		a.ollamaModel = ollamaModel
		a.openaiAPIKey = openaiKey
		a.openaiModel = openaiModel
		a.geminiAnalyzer = ai.NewGeminiAnalyzer(geminiKey, geminiModel)
		a.ollamaAnalyzer = ai.NewOllamaAnalyzer(ollamaHost, ollamaModel)
		a.openaiAnalyzer = ai.NewOpenAIAnalyzer(openaiKey, openaiModel)
	}
}

// buildAnalyzer returns the cached analyzer for the active provider.
func (a *App) buildAnalyzer() ai.Analyzer {
	switch a.aiProvider {
	case ai.ProviderGemini:
		if a.geminiAnalyzer == nil {
			a.geminiAnalyzer = ai.NewGeminiAnalyzer(a.geminiAPIKey, a.geminiModel)
		}
		return a.geminiAnalyzer
	case ai.ProviderOpenAI:
		if a.openaiAnalyzer == nil {
			a.openaiAnalyzer = ai.NewOpenAIAnalyzer(a.openaiAPIKey, a.openaiModel)
		}
		return a.openaiAnalyzer
	default:
		if a.ollamaAnalyzer == nil {
			a.ollamaAnalyzer = ai.NewOllamaAnalyzer(a.ollamaHost, a.ollamaModel)
		}
		return a.ollamaAnalyzer
	}
}

func WithUSPTOKey(key string) Option {
	return func(a *App) {
		a.usptoAPIKey = key
		if key != "" {
			a.usptoConfigured = true
			a.usptoConnection = serviceChecking
		} else {
			a.usptoConnection = serviceNoKey
		}
	}
}

func WithBackupConfig(configured bool, remote, bucket string) Option {
	return func(a *App) {
		a.backupConfigured = configured
		a.backupRemote = strings.TrimSpace(remote)
		a.backupBucket = strings.TrimSpace(bucket)
		if configured {
			a.backupConnection = serviceChecking
		} else {
			a.backupConnection = serviceNoKey
		}
	}
}

func (a *App) activeAIString() string {
	switch a.aiProvider {
	case ai.ProviderGemini:
		return "AI: Gemini"
	case ai.ProviderOllama:
		return "AI: Ollama"
	default:
		return "AI: None"
	}
}

func (a *App) activeSearchString() string {
	if a.usptoConnection == serviceConnected && !a.usptoAssignmentsActivated {
		return "USPTO: ⚠️ connected (no post-grant)"
	}
	return "USPTO: " + a.serviceConnectionLabel(a.usptoConnection)
}

func (a *App) activeBackupString() string {
	return "Backup: " + a.serviceConnectionLabel(a.backupConnection)
}

func (a *App) activeDaemonString() string {
	if a.daemonVersion == "connecting" {
		return "Daemon: " + a.serviceConnectionLabel(serviceChecking)
	}
	if a.daemonVersion == "unavailable" {
		return "Daemon: " + a.serviceConnectionLabel(serviceFailed)
	}
	role := a.hostRole
	if role == "" {
		role = config.HostRoleCtl
	}
	return "Daemon: " + a.serviceConnectionLabel(serviceConnected) + " (" + role + ")"
}

func (a *App) serviceConnectionLabel(state serviceConnectionState) string {
	switch state {
	case serviceConnected:
		return a.theme.Glyphs.ServiceConnected + " connected"
	case serviceFailed:
		return a.theme.Glyphs.ServiceFailed + " failed"
	case serviceChecking:
		return a.theme.Glyphs.ServiceChecking + " checking"
	case serviceNoKey:
		return a.theme.Glyphs.ServiceNoKey + " no key"
	default:
		return a.theme.Glyphs.ServiceNoKey + " no key"
	}
}

// WithTelemetry attaches the process observability runtime so the App can log
// structured events and record metrics for user-facing actions.
func WithTelemetry(rt *observability.Runtime) Option {
	return func(a *App) {
		if rt == nil {
			return
		}
		a.logger = rt.Logger
		a.activity = rt.Activity
		a.activityDir = rt.LogsDir
		a.metrics = rt.Metrics
	}
}

// WithActivityMinDuration sets the minimum focused/hover duration before the
// TUI writes an activity record. Values <= 0 keep the default 100ms threshold.
func WithActivityMinDuration(d time.Duration) Option {
	return func(a *App) {
		if d > 0 {
			a.activityMin = d
		}
	}
}

// WithNotesExportDir sets the directory for exported notes .md files.
// Empty string falls back to the user's home directory.
func WithNotesExportDir(dir string) Option {
	return func(a *App) { a.notesExportDir = dir }
}

// WithImportFromDir sets the default starting directory for the file picker.
func WithImportFromDir(dir string) Option {
	return func(a *App) { a.importFromDir = dir }
}

// log returns the App's structured logger, or the process default when no
// telemetry runtime was attached.
func (a *App) log() *slog.Logger {
	var l *slog.Logger
	if a.logger != nil {
		l = a.logger
	} else {
		l = slog.Default()
	}
	if a.sourceMode != "" {
		return l.With(slog.String(observability.AttrSourceMode, a.sourceMode))
	}
	return l
}

// New builds the App with the splash/project selector as the initial pane. It
// fails when the keymap, command registry, and handlers are not consistent —
// see validateWiring — so a wiring mistake is caught at startup.
func New(client *rpc.Client, registry *command.Registry, keymaps *keymap.Keymaps, catalog *text.Catalog, opts ...Option) (*App, error) {
	if err := validateWiring(registry, keymaps, catalog); err != nil {
		return nil, err
	}
	theme := render.NewTheme()
	hints, err := keymap.NewHintCatalog(registry, keymap.DefaultHints())
	if err != nil {
		return nil, err
	}
	app := &App{
		client:         client,
		registry:       registry,
		keymaps:        keymaps,
		hints:          hints,
		theme:          theme,
		text:           catalog,
		tuiVersion:     appversion.String(),
		daemonVersion:  "connecting",
		openURL:        openExternalURL,
		notes:          newNotesAccumulator(),
		activityMin:    100 * time.Millisecond,
		lastPickerDirs: make(map[string]string),
	}
	app.status = catalog.T(text.StatusWelcome)
	for _, opt := range opts {
		opt(app)
	}
	app.panes = []pane.Pane{pane.NewSplash(client, theme, app.lastProjectID,
		app.splashFooterHint(), app.splashEmptyHint(), app.activeAIString(), app.activeSearchString(), app.activeBackupString(), app.activeDaemonString())}
	return app, nil
}

// Init implements tea.Model.
func (a *App) Init() tea.Cmd {
	cmds := []tea.Cmd{
		a.panes[0].Init(),
		a.fetchPing(),
		a.checkServiceConnections(),
		func() tea.Msg {
			return pane.ServiceStatusChangedMsg{
				ActiveAI:     a.activeAIString(),
				ActiveSearch: a.activeSearchString(),
				ActiveBackup: a.activeBackupString(),
				ActiveDaemon: a.activeDaemonString(),
			}
		},
	}
	if a.client != nil {
		cmds = append(cmds, a.listen())
	}
	return tea.Batch(cmds...)
}

func (a *App) checkServiceConnections() tea.Cmd {
	apiKey := a.usptoAPIKey
	backupConfigured := a.backupConfigured
	client := a.client
	return func() tea.Msg {
		key := strings.TrimSpace(apiKey)
		var uspto serviceConnectionState
		var usptoInfo serviceCheckInfo
		if key == "" {
			uspto = serviceNoKey
			a.observeServiceCheck("uspto", uspto, usptoInfo)
		} else {
			resolved, err := config.ResolveAPIKey(key)
			if err != nil {
				uspto = serviceFailed
				usptoInfo = serviceCheckInfo{Err: err.Error()}
				a.log().Error("uspto resolve API key failed", slog.String("error", err.Error()))
				a.observeServiceCheck("uspto", uspto, usptoInfo)
			} else {
				ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
				defer cancel()
				start := time.Now()
				result := config.CheckUSPTOConnection(ctx, resolved)
				usptoInfo = serviceCheckInfo{
					Duration:             time.Since(start),
					StatusCode:           result.StatusCode,
					RequestBytes:         result.RequestBytes,
					ResponseBytes:        result.ResponseBytes,
					Message:              result.Message,
					AssignmentsActivated: result.AssignmentsActivated,
					AssignmentsMessage:   result.AssignmentsMessage,
				}
				if result.Connected {
					uspto = serviceConnected
				} else {
					uspto = serviceFailed
					a.log().Error("uspto connection check failed", slog.String("message", result.Message), slog.Int("status_code", result.StatusCode))
				}
				a.observeServiceCheck("uspto", uspto, usptoInfo)
			}
		}
		backup, backupInfo := checkBackupConnectionViaDaemon(client, backupConfigured)
		a.observeServiceCheck("backup", backup, backupInfo)
		return serviceConnectionLoadedMsg{
			uspto:      uspto,
			backup:     backup,
			usptoInfo:  usptoInfo,
			backupInfo: backupInfo,
		}
	}
}

func (a *App) observeServiceCheck(service string, state serviceConnectionState, info serviceCheckInfo) {
	status := serviceStatusValue(state)
	if a.metrics != nil {
		prefix := string(observability.MetricNamespaceService) + "." + service + "."
		a.metrics.SetGauge(prefix+"status", int64(status))
		if info.StatusCode > 0 {
			a.metrics.SetGauge(prefix+"last_status_code", int64(info.StatusCode))
		}
		if info.RequestBytes > 0 {
			a.metrics.IncCounter(prefix+"sent_bytes_total", info.RequestBytes)
		}
		if info.ResponseBytes > 0 {
			a.metrics.IncCounter(prefix+"received_bytes_total", info.ResponseBytes)
		}
		if info.Duration > 0 {
			a.metrics.ObserveDuration(prefix+"connection_check", info.Duration, state != serviceConnected)
		}
	}

	attrs := []slog.Attr{
		slog.String("service", service),
		slog.String("status", string(state)),
		slog.Int64("status_value", int64(status)),
	}
	if info.Duration > 0 {
		attrs = append(attrs, slog.Int64("duration_ms", info.Duration.Milliseconds()))
	}
	if info.StatusCode > 0 {
		attrs = append(attrs, slog.Int("status_code", info.StatusCode))
	}
	if info.RequestBytes > 0 {
		attrs = append(attrs, slog.Int64("sent_bytes", info.RequestBytes))
	}
	if info.ResponseBytes > 0 {
		attrs = append(attrs, slog.Int64("received_bytes", info.ResponseBytes))
	}
	if info.Message != "" {
		attrs = append(attrs, slog.String("message", info.Message))
	}
	if info.Err != "" {
		attrs = append(attrs, slog.String("error", info.Err))
		a.log().Warn("service connection check failed", attrsToAny(attrs)...)
		return
	}
	a.log().Info("service connection checked", attrsToAny(attrs)...)
}

func serviceStatusValue(state serviceConnectionState) serviceTelemetryStatus {
	switch state {
	case serviceConnected:
		return serviceTelemetryConnected
	case serviceChecking:
		return serviceTelemetryChecking
	case serviceFailed:
		return serviceTelemetryFailed
	default:
		return serviceTelemetryNoKey
	}
}

func attrsToAny(attrs []slog.Attr) []any {
	out := make([]any, len(attrs))
	for i, attr := range attrs {
		out[i] = attr
	}
	return out
}

// checkBackupConnectionViaDaemon asks the daemon over RPC to verify remote
// backup-store connectivity. Thin clients never read backup credentials or
// shell out to rclone directly — the daemon owns secrets and backup-store I/O.
func checkBackupConnectionViaDaemon(client *rpc.Client, configured bool) (serviceConnectionState, serviceCheckInfo) {
	if client == nil {
		if !configured {
			return serviceNoKey, serviceCheckInfo{}
		}
		return serviceChecking, serviceCheckInfo{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	start := time.Now()
	var res proto.BackupStatusResult
	if err := client.Call(ctx, proto.MethodBackupStatus, nil, &res); err != nil {
		return serviceFailed, serviceCheckInfo{
			Duration: time.Since(start),
			Err:      err.Error(),
		}
	}
	if !res.RemoteConfigured {
		return serviceNoKey, serviceCheckInfo{
			Duration: time.Since(start),
			Message:  res.RemoteMessage,
		}
	}
	if res.RemoteConnected {
		return serviceConnected, serviceCheckInfo{
			Duration: time.Since(start),
			Message:  res.RemoteMessage,
		}
	}
	return serviceFailed, serviceCheckInfo{
		Duration: time.Since(start),
		Message:  res.RemoteMessage,
		Err:      res.RemoteMessage,
	}
}

// listen waits for one daemon event and delivers it as a message.
func (a *App) listen() tea.Cmd {
	client := a.client
	return func() tea.Msg {
		ev, ok := <-client.Events()
		if !ok {
			return eventsClosedMsg{}
		}
		return busEventMsg{event: ev}
	}
}

// fetchPing asks the daemon which build version it is running.
func (a *App) fetchPing() tea.Cmd {
	if a.client == nil {
		return nil
	}
	client := a.client
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), pingTimeout)
		defer cancel()
		var res proto.PingResult
		err := client.Call(ctx, proto.MethodPing, nil, &res)
		var modeRes proto.SourceModeResult
		if err == nil {
			_ = client.Call(ctx, proto.MethodSourceModeGet, nil, &modeRes)
		}
		return pingLoadedMsg{
			version:          res.Version,
			hostRole:         res.HostRole,
			usptoConfigured:  res.USPTOConfigured,
			backupConfigured: res.BackupConfigured,
			sourceMode:       modeRes.Mode,
			err:              err,
		}
	}
}

// Update implements tea.Model.
func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m := msg.(type) {
	case idsHeaderSavedMsg:
		saved := m.project
		a.activeProject = &saved
		a.setStatus(text.StatusUsage, "IDS header saved")
		return a, nil
	case aiPatentLoadedMsg:
		if m.err != nil {
			a.setErr(text.StatusAIAnalysisFailed, m.err.Error())
			return a, nil
		}
		a.aiTargetPatent = m.patent
		o := overlay.NewAIMenu(a.theme, m.patent, a.aiProvider, a.buildAnalyzer())
		a.overlays = append(a.overlays, o)
		return a, nil
	case openAssigneesPatentLoadedMsg:
		if m.err != nil {
			a.setErr(text.StatusDaemonUnavailable, m.err.Error())
			return a, nil
		}
		return a.openAssigneeTimeline(m.patent)
	case openAllAssigneesHistoryPatentLoadedMsg:
		if m.err != nil {
			a.setErr(text.StatusDaemonUnavailable, m.err.Error())
			return a, nil
		}
		return a.openAssigneesProject(m.patent)
	case overlay.AIEditConfigMsg:
		return a.openConfigEditInput(m.Field)
	case overlay.AISwitchProviderMsg:
		a.aiProvider = ai.Provider(m.NewProvider)
		if len(a.overlays) > 0 {
			if menu, ok := a.overlays[len(a.overlays)-1].(*overlay.AIMenu); ok {
				a.overlays[len(a.overlays)-1] = overlay.NewAIMenu(a.theme, menu.Patent(), a.aiProvider, a.buildAnalyzer())
			} else if settings, ok := a.overlays[len(a.overlays)-1].(*overlay.SettingsOverlay); ok {
				settings.SetActiveAI(a.aiProvider)
			}
		}
		return a, a.broadcast(pane.ServiceStatusChangedMsg{
			ActiveAI:     a.activeAIString(),
			ActiveSearch: a.activeSearchString(),
			ActiveBackup: a.activeBackupString(),
			ActiveDaemon: a.activeDaemonString(),
		})
	case overlay.AIAnalyzeTriggerMsg:
		a.popOverlay()
		a.setStatus(text.StatusAIAnalysisStarted, m.Patent.Number.String(), string(a.aiProvider))
		return a, a.runAIAnalysis(m.Patent, m.ActionType, m.CustomPrompt)
	case aiAnalysisResultMsg:
		if m.err != nil {
			a.setErr(text.StatusAIAnalysisFailed, m.err.Error())
			return a, nil
		}
		a.notes.Add(m.number, m.locator, time.Now(), m.result)
		a.setStatus(text.StatusAIAnalysisComplete, m.number.String())
		a.overlays = append(a.overlays, newNotesBufferOverlay(a.theme, m.number, m.patent, a))
		return a, nil
	case tea.WindowSizeMsg:
		a.width, a.height = m.Width, m.Height
		return a, tea.Batch(
			a.broadcast(pane.ResizeMsg{Width: m.Width, Height: max(m.Height-statusRows, 1)}),
			a.broadcastOverlays(m),
		)
	case tea.KeyMsg:
		updated, cmd := a.handleKey(m)
		return updated, tea.Batch(cmd, a.observeFocus())
	case focusDwellMsg:
		return a, a.handleFocusDwell(m)
	case overlay.ConfirmAcceptMsg:
		a.popOverlay()
		if vs, ok := a.focusedPane().(pane.VisualSelectionSaver); ok {
			vs.SaveVisualSelection()
		}
		cmd := a.confirmCmd
		a.confirmCmd = nil
		a.revertPatent = domain.PatentNumber{} // Clear the revert target on accept!
		return a, cmd
	case overlay.ConfirmRejectMsg:
		a.popOverlay()
		a.confirmCmd = nil
		if !a.revertPatent.IsZero() {
			pat := a.revertPatent
			a.revertPatent = domain.PatentNumber{} // Clear the revert target!
			// Dispatches the SetReviewStateCmd to set the review state of the patent back to unknown
			return a, pane.SetReviewStateCmd(a.client, a.activeProject.ID, []domain.PatentNumber{pat}, domain.ReviewStateUnknown)
		}
		return a, nil
	case overlay.PromptSubmitMsg:
		a.popOverlay()
		return a.executeTypedCommand(m.Input)
	case overlay.PromptCloseMsg:
		a.popOverlay()
		return a, nil
	case overlay.ExpirationRefreshMsg:
		a.popOverlay()
		_, cmd := a.openExpirationOverlay(m.Number, true)
		return a, cmd
	case sourceModeChangedMsg:
		if m.err != nil {
			a.setErr(text.StatusUsage, m.err.Error())
			return a, nil
		}
		a.sourceMode = m.mode
		a.setStatus(text.StatusUsage, "source mode: "+m.mode)
		return a, nil
	case overlay.TextSubmitMsg:
		a.popOverlay()
		return a.handleTextSubmit(m)
	case overlay.FilePickedMsg:
		a.popOverlay()
		return a.handleFilePicked(m)
	case overlay.OpenOfficeActionMsg:
		// Open the split editor on top of the list, so closing it returns there.
		a.overlays = append(a.overlays, overlay.NewOfficeActionEditor(a.client, a.theme, m.OA))
		return a, nil
	case overlay.OpenDocMsg:
		return a.openDoc(m.ID, "preview")
	case overlay.OpenDocBrowserMsg:
		return a.openDocInBrowser(m.ID)
	case docLoadedMsg:
		if m.err != nil {
			a.setErr(text.StatusGeneric, "open docs failed: "+m.err.Error())
			return a, nil
		}
		title := m.result.Doc.Title
		if title == "" {
			title = m.result.Doc.ID
		}
		a.overlays = append(a.overlays, overlay.NewDocTextViewer(a.theme, title, m.result.Content, m.result.Doc.ID))
		a.setStatus(text.StatusGeneric, "opened doc: "+m.result.Doc.ID)
		return a, nil
	case docBrowserOpenedMsg:
		if m.err != nil {
			a.setErr(text.StatusBrowserOpenFailed, m.err.Error())
			return a, nil
		}
		a.setStatus(text.StatusGeneric, "opened doc preview: "+m.id)
		return a, nil
	case overlay.OfficeActionImportSubmitMsg:
		a.popOverlay()
		loading := overlay.NewConverting(a.theme, "Importing Office Action", "Converting and importing office action…")
		a.overlays = append(a.overlays, loading)
		return a, tea.Batch(loading.Init(), pane.ImportOfficeActionCmd(a.client, m.Params))
	case overlay.OfficeActionEditSubmitMsg:
		a.popOverlay()
		return a, pane.UpdateOfficeActionCmd(a.client, m.Params)
	case overlay.OfficeActionDeleteConfirmMsg:
		a.popOverlay()
		return a, pane.DeleteOfficeActionCmd(a.client, m.OA.ID, m.DeleteFiles)
	case overlay.OpenDocumentTextMsg:
		// Open a read-only viewer on top of the document list.
		a.overlays = append(a.overlays, overlay.NewTextViewer(a.theme, m.Title, m.Text))
		return a, a.recordDocumentOpen(m.ID)
	case overlay.OpenDocumentFileMsg:
		if m.Path != "" {
			_ = openExternalURL(m.Path)
		}
		return a, a.recordDocumentOpen(m.ID)
	case pane.OpenResponseEditorMsg:
		a.overlays = append(a.overlays, overlay.NewResponseEditor(a.client, a.theme, m.Draft, m.Docs))
		a.metrics.IncCounter(observability.MetricTUIOfficeActionRespondOpen, 1)
		return a, nil
	case overlay.MatterEventSubmitMsg:
		a.popOverlay()
		return a, pane.AddMatterEventCmd(a.client, m.Params)
	case pane.UnvalidatedTimeMsg:
		// On reopening a matter with unbilled auto-captured time, prompt the user
		// to review it (only when it belongs to the still-active project).
		if m.Count > 0 && a.activeProject != nil && a.activeProject.ID == m.Project {
			a.setStatus(text.StatusGeneric, fmt.Sprintf("⚠ %d worklog entries need review — run :review.worklog", m.Count))
		}
		return a, nil
	case pane.DueDeadlineMsg:
		// In-app deadline banner: surface overdue / due-soon deadlines on open.
		if m.Count > 0 {
			a.setStatus(text.StatusGeneric, fmt.Sprintf("⏰ %d deadline(s) due soon — run :deadline.show", m.Count))
		}
		return a, nil
	case pane.OpenOfficeActionDetailMsg:
		updated, cmd := a.pushPane(pane.NewOfficeActionDetail(a.client, a.theme, m.OA).WithLogger(a.log()))
		return updated, tea.Batch(cmd, a.recordOfficeActionOpen(m.OA.ID))
	case pane.OpenOfficeActionEditorMsg:
		a.overlays = append(a.overlays, overlay.NewOfficeActionEditor(a.client, a.theme, m.OA))
		return a, nil
	case pane.OpenOfficeActionEditFormMsg:
		a.overlays = append(a.overlays, overlay.NewOfficeActionEditForm(a.theme, m.OA.Project, m.OA))
		return a, nil
	case pane.RequestDeleteOfficeActionMsg:
		a.overlays = append(a.overlays, overlay.NewOfficeActionDeleteConfirm(a.theme, m.OA))
		return a, nil
	case pane.OpenOfficeActionTagOverlayMsg:
		o, cmd := overlay.NewTagOfficeActionOverlay(a.client, a.theme, a.text, m.OA.Project, m.OA)
		a.overlays = append(a.overlays, o)
		return a, cmd
	case pane.OpenOfficeActionPatentsMsg:
		o := overlay.NewOfficeActionPatents(a.client, a.theme, m.OA.Project, m.OA)
		a.overlays = append(a.overlays, o)
		return a, o.Init()
	case pane.OpenOfficeActionDocumentsMsg:
		oa := m.OA
		project := oa.Project
		if project == "" && a.activeProject != nil {
			project = a.activeProject.ID
		}
		o := overlay.NewMatterDocuments(a.client, a.theme, project, &oa)
		a.overlays = append(a.overlays, o)
		return a, o.Init()
	case overlay.IDSHeaderSubmitMsg:
		a.popOverlay()
		return a.handleIDSHeaderSubmit(m.Project)
	case idsExportPreviewedMsg:
		return a.handleIDSExportPreviewed(m)
	case overlay.IDSExportSubmitMsg:
		a.popOverlay()
		return a.handleIDSExportSubmit(m)
	case pane.EditIDSFieldMsg:
		return a.openIDSEditInput(m.Field)
	case pane.SearchAppliedMsg:
		var projectID domain.ProjectID
		if a.activeProject != nil {
			projectID = a.activeProject.ID
		}
		return a, a.recordActivity(observability.Record{
			Action:   observability.ActionFilterApply,
			Entity:   observability.EntityFilter,
			EntityID: m.Query,
			Status:   observability.StatusRequested,
			Attributes: map[string]any{
				observability.AttrSearch:  m.Query,
				observability.AttrProject: projectID,
			},
		})
	case overlay.JumpSelectMsg:
		a.popOverlay()
		if provider, ok := a.focusedPane().(pane.JumpProvider); ok {
			provider.JumpTo(m.Line)
		}
		return a, nil
	case historyCheckResultMsg:
		if m.err != nil || !m.exists {
			isNotFound := false
			var rpcErr *proto.Error
			if errors.As(m.err, &rpcErr) {
				if rpcErr.Code == proto.CodeNotFound {
					isNotFound = true
				}
			}
			if isNotFound {
				if m.targetIndex >= 0 && m.targetIndex < len(a.history) {
					a.history = append(a.history[:m.targetIndex], a.history[m.targetIndex+1:]...)
					if a.historyCursor >= len(a.history) {
						a.historyCursor = len(a.history) - 1
					}
				}
			}
			var errMessage string
			if isNotFound {
				errMessage = fmt.Sprintf("Patent %s is no longer available in the database (it may have been deleted).", m.number.String())
			} else if m.err != nil {
				errMessage = fmt.Sprintf("Failed to load patent %s: %s", m.number.String(), m.err.Error())
			} else {
				errMessage = fmt.Sprintf("Patent %s is not available.", m.number.String())
			}
			a.overlays = append(a.overlays, overlay.NewErrorOverlay(a.theme, errMessage))
			return a, nil
		}
		a.historyCursor = m.targetIndex
		return a.navigateHistory(m.number)
	case overlay.HistoryReplayMsg:
		a.popOverlay()
		return a.handleHistoryReplay(m.Record, false)
	case overlay.HistoryFilterAppliedMsg:
		if a.activity == nil {
			return a, nil
		}
		query := strings.TrimSpace(m.Query)
		attrs := observability.TableFilter{
			Source:      observability.TelemetrySourceHistoryOverlay,
			TableType:   string(domain.TableIDSActivityHistory),
			Search:      query,
			SearchTerms: len(strings.Fields(query)),
		}.Attributes()
		attrs[observability.AttrSortAscending] = m.SortAscending
		attrs[observability.AttrResultCount] = m.ResultCount
		attrs[observability.AttrTotalCount] = m.TotalCount
		return a, a.recordActivity(observability.Record{
			Action:     observability.ActionTableFilterApply,
			Entity:     observability.EntityTableFilter,
			EntityID:   string(domain.TableIDSActivityHistory),
			Status:     observability.StatusRequested,
			Attributes: attrs,
		})
	case overlay.ConfirmHistoryReplayMsg:
		return a.handleHistoryReplay(m.Record, true)
	case overlay.ReplayActivityMsg:
		a.popOverlay()
		var project domain.ProjectID
		if a.activeProject != nil {
			project = a.activeProject.ID
		}
		bound := a.keymaps.BoundLetters(command.ScopeDetail)
		updated, cmd := a.pushPane(pane.NewDetail(a.client, a.theme, m.Number, project, bound).WithLogger(a.log()))
		return updated, tea.Batch(cmd, a.recordReplayHistory(m.Record))
	case overlay.CloseOverlayMsg:
		if len(a.overlays) > 0 {
			if l, ok := a.overlays[len(a.overlays)-1].(*overlay.Loading); ok {
				if l.Finished() && l.RootPatent() != "" && len(l.DoneErrors()) == 0 {
					root := l.RootPatent()
					a.popOverlay()
					if pn, err := domain.ParsePatentNumber(root); err == nil {
						a.revertPatent = pn
						stateStr := "Under Review"
						var project domain.ProjectID
						if a.activeProject != nil {
							project = a.activeProject.ID
						}
						ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
						var res proto.PatentResult
						if err := a.client.Call(ctx, proto.MethodPatentGet, proto.PatentGetParams{Number: pn, Project: project}, &res); err == nil {
							if res.ReviewState == domain.ReviewStateNeedsTriage {
								stateStr = "Needs Triage"
							}
						}
						cancel()
						msg := fmt.Sprintf("Patent %s successfully loaded and promoted to %s. Keep this change?", pn.String(), stateStr)
						a.overlays = append(a.overlays, overlay.NewConfirm(a.theme, msg))
						return a, nil
					}
				}
			}
		}
		a.popOverlay()
		return a, nil
	case overlay.StartDocumentImportMsg:
		return a.cmdAddDocumentFor(invocation{}, m.OfficeActionID)

	case overlay.LoadingCompareSourcesMsg:
		number, err := domain.ParsePatentNumber(m.Patent)
		if err != nil {
			a.setErr(text.StatusInvalidPatentNumber, err.Error())
			return a, nil
		}
		return a.openSourceCompare(number)

	case overlay.SourceComparisonResolveMsg:
		// User accepted choices in the source comparison overlay (default was USPTO).
		// Persist via engine (applies ChosenValue to the patent row + stamps
		// reconciled_* on the SourceDiff rows for audit — Option A).
		if len(a.overlays) > 0 {
			a.popOverlay()
		}
		if a.client == nil {
			a.setErr(text.StatusDaemonUnavailable)
			return a, a.refreshPanes()
		}

		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		params := proto.SourceResolveDiffsParams{
			Number: m.Patent,
			Diffs:  m.Diffs,
		}
		var res proto.SourceResolveDiffsResult
		resolveErr := a.client.Call(ctx, proto.MethodSourceResolveDiffs, params, &res)

		if resolveErr != nil {
			a.metrics.IncCounter("tui.source.resolve.error_total", 1)
			a.setErr(text.StatusGeneric, "resolve failed: "+resolveErr.Error())
			a.log().Error("source resolve failed", slog.String("error", resolveErr.Error()))
			return a, a.refreshPanes()
		}

		a.metrics.IncCounter("tui.source.resolve_total", 1)
		a.metrics.IncCounter("tui.source.resolve.success_total", 1)

		a.recordActivity(observability.Record{
			Action:   observability.ActionSourceResolveDiffs,
			Entity:   observability.EntityPatent,
			EntityID: m.Patent.String(),
			Status:   observability.StatusCommitted,
			Attributes: map[string]any{
				observability.AttrDiffCount: len(m.Diffs),
				observability.AttrVia:       "tui",
			},
		})

		a.setStatus(text.StatusGeneric, "Source comparison reconciled (choices persisted).")

		a.log().Info("source comparison resolved",
			slog.String("patent", m.Patent.String()),
			slog.Int("diff_count", len(m.Diffs)))

		return a, a.refreshPanes()

	case overlay.OpenPatentDetailMsg:
		a.popOverlay()
		var project domain.ProjectID
		if a.activeProject != nil {
			project = a.activeProject.ID
		}
		bound := a.keymaps.BoundLetters(command.ScopeDetail)
		return a.pushPane(pane.NewDetail(a.client, a.theme, m.Number, project, bound).WithLogger(a.log()))
	case overlay.OpenTagPatentOverlayMsg:
		o, cmd := overlay.NewTagPatentOverlay(a.client, a.theme, a.text, a.activeProject.ID, m.Patents)
		a.overlays = append(a.overlays, o)
		return a, cmd
	case overlay.ApplyClassificationFilterMsg:
		if target, ok := a.focusedPane().(pane.ClassificationFilterTarget); ok {
			return a, target.ApplyClassificationFilter(m.Codes)
		}
		return a, nil
	case pane.ExportNotesPreparedMsg:
		a.confirmCmd = m.WriteCmd
		a.overlays = append(a.overlays, overlay.NewExportNotesConfirm(a.theme, m.Path, m.ExistingFiles))
		a.metrics.IncCounter("tui.notes.export.initiated", 1)
		a.log().Info("notes export initiated",
			slog.String("path", m.Path),
			slog.Int("existing_files", len(m.ExistingFiles)))
		return a, nil
	case pane.ExportAddedDoneMsg:
		a.overlays = append(a.overlays, overlay.NewNoticeOverlay(a.theme, "Added List Exported", []string{
			fmt.Sprintf("Exported %d added patent(s).", m.Count),
			"Saved to:",
			"  " + m.Path,
		}))
		a.metrics.IncCounter("tui.added.export.done", 1)
		a.log().Info("added list exported",
			slog.Int("count", m.Count),
			slog.String("path", m.Path))
		return a, nil
	case pane.ConflictFlaggedMsg:
		if m.Err != nil {
			a.setStatus(text.StatusGeneric, "Flag conflict failed: "+m.Err.Error())
			return a, nil
		}
		a.setStatus(text.StatusGeneric, "Flagged "+m.Number+" as conflicting")
		// Reload panes so the ⚠ badge appears on the flagged record.
		return a, a.refreshPanes()
	case pane.OfficeActionImportedMsg:
		a.popConvertingOverlay()
		lines := []string{
			"Imported office action " + m.ID,
			"From:",
			"  " + m.Source,
		}
		if m.StoredAt != "" {
			lines = append(lines, "Copied to:", "  "+m.StoredAt)
		}
		if m.ExtractedChars > 0 {
			lines = append(lines, fmt.Sprintf("Converted text: %d line(s), %d chars in %s", m.ExtractedLines, m.ExtractedChars, formatDurationShort(m.Duration)))
		} else if m.NeedsOCR {
			lines = append(lines, fmt.Sprintf("Converted text: none found in %s", formatDurationShort(m.Duration)), "OCR appears needed but is not implemented")
		} else {
			lines = append(lines, fmt.Sprintf("Converted text: none found in %s", formatDurationShort(m.Duration)))
		}
		a.overlays = append(a.overlays, overlay.NewNoticeOverlay(a.theme, "Office Action Imported", lines))
		a.metrics.IncCounter(observability.MetricTUIOfficeActionImportDone, 1)
		a.log().Info("office action imported",
			slog.String("id", m.ID),
			slog.String("source", m.Source),
			slog.String("stored_at", m.StoredAt))
		return a, nil
	case pane.MatterDocumentImportedMsg:
		a.popConvertingOverlay()
		a.metrics.IncCounter("tui.matter.document.import.done", 1)
		a.log().Info("matter document imported",
			slog.String("id", m.ID),
			slog.String("name", m.Name),
			slog.String("source", m.Source))
		status := "Added document: " + m.Name
		if m.ExtractedChars > 0 {
			status += fmt.Sprintf(" (%d line(s), %d chars converted in %s)", m.ExtractedLines, m.ExtractedChars, formatDurationShort(m.Duration))
		} else if m.NeedsOCR {
			status += fmt.Sprintf(" (no embedded text in %s; OCR appears needed but is not implemented)", formatDurationShort(m.Duration))
		} else {
			status += fmt.Sprintf(" (no extracted text in %s)", formatDurationShort(m.Duration))
		}
		a.setStatus(text.StatusGeneric, status)
		return a, a.broadcastOverlays(m)
	case pane.AddedImportDoneMsg:
		lines := []string{
			fmt.Sprintf("Added %d of %d patent(s) from:", m.Added, m.Total),
			"  " + m.Path,
		}
		if m.Failed > 0 {
			lines = append(lines, "", fmt.Sprintf("%d could not be added:", m.Failed))
			for _, f := range m.Failures {
				lines = append(lines, "  • "+f)
			}
		}
		a.overlays = append(a.overlays, overlay.NewNoticeOverlay(a.theme, "Added List Imported", lines))
		a.metrics.IncCounter("tui.added.import.done", 1)
		a.log().Info("added list imported",
			slog.String("path", m.Path),
			slog.Int("total", m.Total),
			slog.Int("added", m.Added),
			slog.Int("failed", m.Failed))
		return a, nil
	case pane.AddShowMergeWarningMsg:
		a.confirmCmd = pane.AddToProjectFromSourceWithOptionsCmd(a.client, m.Project, m.Patent, m.Source, true)
		a.overlays = append(a.overlays, overlay.NewConfirm(a.theme, m.MergeWarning.Message))
		return a, nil
	case pane.AddShowAlreadyInDBMsg:
		msg := fmt.Sprintf("Patent %s is already in the database (loaded from local cache).", m.Patent.String())
		a.overlays = append(a.overlays, overlay.NewConfirm(a.theme, msg))
		var cmd tea.Cmd
		if !m.FetchStarted {
			cmd = func() tea.Msg { return pane.StatusMsg{Key: text.StatusAddedNoCrawl, Args: []any{m.Patent.String()}} }
		} else if m.JobID != "" {
			cmd = func() tea.Msg {
				return pane.StatusMsg{Key: text.StatusCrawlStarted, Args: []any{m.Patent.String(), m.JobID, 0}}
			}
		} else {
			cmd = func() tea.Msg {
				return pane.StatusMsg{Key: text.StatusAdded, Args: []any{m.Patent.String(), string(m.Project)}}
			}
		}
		return a, cmd
	case pane.AddShowAutoSelectedCandidateMsg:
		msg := fmt.Sprintf("Found USPTO patent %s (%s) for %s — automatically mapped.",
			firstNonEmpty(m.Candidate.GrantNumber, m.Candidate.PublicationNumber, m.Candidate.ApplicationNumber),
			firstNonEmpty(m.Candidate.Title, "No Title"),
			m.Patent.String())
		a.overlays = append(a.overlays, overlay.NewConfirm(a.theme, msg))
		var cmd tea.Cmd
		if !m.FetchStarted {
			cmd = func() tea.Msg { return pane.StatusMsg{Key: text.StatusAddedNoCrawl, Args: []any{m.Patent.String()}} }
		} else if m.JobID != "" {
			cmd = func() tea.Msg {
				return pane.StatusMsg{Key: text.StatusCrawlStarted, Args: []any{m.Patent.String(), m.JobID, 0}}
			}
		} else {
			cmd = func() tea.Msg {
				return pane.StatusMsg{Key: text.StatusAdded, Args: []any{m.Patent.String(), string(m.Project)}}
			}
		}
		return a, cmd
	case pane.AddUSPTOShowCandidatesMsg:
		o := overlay.NewUSPTOCandidatePicker(a.theme, m.Project, m.Candidates, m.Patent)
		a.overlays = append(a.overlays, o)
		return a, nil
	case pane.USPTOXMLFetchedMsg:
		return a.handleUSPTOXMLFetched(m)
	case pane.USPTOAssignmentsFetchedMsg:
		return a.handleUSPTOAssignmentsFetched(m)
	case overlay.USPTOCandidateSelectMsg:
		if len(a.overlays) > 0 {
			a.overlays = a.overlays[:len(a.overlays)-1]
		}
		if len(m.Candidates) == 0 {
			return a, nil
		}
		a.metrics.IncCounter("tui.add.uspto_candidate.selected", int64(len(m.Candidates)))
		a.metrics.IncCounter("tui.add.uspto_candidate.batches", 1)
		cmds := make([]tea.Cmd, 0, len(m.Candidates))
		for _, c := range m.Candidates {
			a.log().Info("tui.add.uspto.candidate_selected",
				slog.String("app_number", c.ApplicationNumber),
				slog.String("original", m.OriginalPatent.String()),
				slog.String("title", c.Title),
				slog.String("filing_date", c.FilingDate),
				slog.Int("batch_size", len(m.Candidates)))
			cmds = append(cmds, pane.AddToProjectWithCandidateCmd(a.client, m.Project, c))
		}
		return a, tea.Batch(cmds...)
	case pane.StatusMsg:
		if m.Error {
			a.popConvertingOverlay()
		}
		if m.Key == text.StatusCrawlStarted && len(m.Args) >= 3 {
			if d, ok := m.Args[2].(int); ok && d < 0 {
				m.Args[2] = 4 // default family crawl depth
			}
		}
		a.status, a.statusErr = a.text.Tf(m.Key, m.Args...), m.Error
		if m.Key == text.StatusNotesExportDone {
			count, _ := m.Args[0].(int)
			path, _ := m.Args[1].(string)
			a.metrics.IncCounter("tui.notes.export.ok", 1)
			a.log().Info("notes exported", slog.Int("count", count), slog.String("path", path))
			var projectID domain.ProjectID
			var projectName string
			if a.activeProject != nil {
				projectID = a.activeProject.ID
				projectName = a.activeProject.Name
			}
			return a, a.recordActivity(observability.Record{
				Action:   observability.ActionNotesExport,
				Entity:   observability.EntityProject,
				EntityID: string(projectID),
				Status:   observability.StatusDone,
				Attributes: map[string]any{
					observability.AttrCount:       count,
					observability.AttrPath:        path,
					observability.AttrProjectName: projectName,
				},
			})
		} else if m.Key == text.StatusNotesExportFailed {
			a.metrics.IncCounter("tui.notes.export.error", 1)
			if len(m.Args) > 0 {
				a.log().Error("notes export failed", slog.String("error", fmt.Sprint(m.Args[0])))
			}
		}
		if m.Key == text.StatusCrawlStarted && len(m.Args) >= 2 {
			jobID, _ := m.Args[1].(string)
			isLookup := len(m.Args) >= 3
			if d, ok := m.Args[2].(int); ok && d == 0 {
				isLookup = true
			}
			verb := "Crawling"
			if isLookup {
				verb = "Looking up"
			}
			patent, _ := m.Args[0].(string)
			title := verb + " " + patent
			if !isLookup {
				if d, ok := m.Args[2].(int); ok && d > 0 {
					title = fmt.Sprintf("Crawling %s (depth %d)", patent, d)
				}
			}
			loading := overlay.NewLoading(a.theme, []string{jobID}, title, isLookup).WithRoot(patent)
			a.overlays = append(a.overlays, loading)
			return a, loading.Init()
		}
		return a, nil
	case pane.ReviewStateChangedMsg:
		if len(m.Patents) == 1 {
			a.setStatus(text.StatusSetState, m.Patents[0].String(), string(m.State), string(m.Project))
		} else {
			a.setStatus(text.StatusSetState, fmt.Sprintf("%d patents", len(m.Patents)), string(m.State), string(m.Project))
		}
		return a, a.broadcast(m)
	case pane.OfficeActionAssignmentsChangedMsg:
		if m.Status.Key != "" {
			a.status, a.statusErr = a.text.Tf(m.Status.Key, m.Status.Args...), m.Status.Error
		}
		return a, a.broadcast(m)
	case pane.IDSEntrySavedMsg:
		if m.Err != nil {
			a.setErr(text.StatusExportFailed, m.Err.Error())
			return a, nil
		}
		a.setStatus(text.StatusFilter, "IDS updated")
		a.log().Info("tui.ids_entry.broadcast.save",
			slog.String("project_id", string(m.Project)),
			slog.String("patent", m.Entry.Patent.String()),
			slog.String("status", string(m.Entry.Status)))

		entryCopy := m.Entry
		return a, a.broadcast(pane.IDSEntryChangedMsg{
			Project: m.Project,
			Patent:  m.Entry.Patent,
			Entry:   &entryCopy,
		})
	case pane.IDSEntryDeletedMsg:
		if m.Err != nil {
			a.setErr(text.StatusExportFailed, m.Err.Error())
			return a, nil
		}
		a.setStatus(text.StatusFilter, "IDS entry removed")
		a.log().Info("tui.ids_entry.broadcast.delete",
			slog.String("project_id", string(m.Project)),
			slog.String("patent", m.Patent.String()))
		return a, a.broadcast(pane.IDSEntryChangedMsg{
			Project: m.Project,
			Patent:  m.Patent,
			Entry:   nil,
		})
	case pane.IDSEntryChangedMsg:
		var statusStr string
		if m.Entry != nil {
			statusStr = string(m.Entry.Status)
		} else {
			statusStr = "deleted"
		}
		a.log().Info("tui.ids_entry.broadcast",
			slog.String("project_id", string(m.Project)),
			slog.String("patent", m.Patent.String()),
			slog.String("status", statusStr))
		return a, a.broadcast(m)
	case overlay.IDSSetStatusMsg:
		a.popOverlay()
		if a.activeProject == nil {
			a.setErr(text.StatusNoActiveProject)
			return a, nil
		}
		if a.client == nil {
			a.setErr(text.StatusDaemonUnavailable)
			return a, nil
		}
		a.metrics.IncCounter("tui.ids_entry.bulk_set_status.requested", 1)
		a.log().Info("tui.ids_entry.bulk_set_status.requested",
			slog.String("project_id", string(a.activeProject.ID)),
			slog.String("status", string(m.Status)),
			slog.Int("patents", len(m.Patents)))
		return a, pane.BulkSetIDSStatusCmd(a.client, a.activeProject.ID, m.Patents, m.Status)
	case pane.IDSEntriesChangedMsg:
		if m.Err != nil {
			a.metrics.IncCounter("tui.ids_entry.bulk_set_status.error", 1)
			a.setErr(text.StatusIDSUpdateFailed, m.Err.Error())
			a.log().Error("tui.ids_entry.bulk_set_status.failed",
				slog.Int("entries", len(m.Entries)),
				slog.String("error", m.Err.Error()))
			return a, nil
		}
		a.metrics.IncCounter("tui.ids_entry.bulk_set_status.ok", 1)
		a.metrics.IncCounter("tui.ids_entry.bulk_set_status.entries", int64(len(m.Entries)))
		a.setStatus(text.StatusIDSCycled, len(m.Entries))
		a.log().Info("tui.ids_entry.bulk_set_status.applied",
			slog.Int("entries", len(m.Entries)))
		return a, a.broadcast(m)
	case pane.MultiCrawlStartedMsg:
		isLookup := m.Depth == 0
		verb := "Crawling"
		if isLookup {
			verb = "Looking up"
		}
		title := fmt.Sprintf("%s %d patents", verb, len(m.Numbers))
		loading := overlay.NewLoading(a.theme, m.JobIDs, title, isLookup).WithErrors(m.Errors)
		a.overlays = append(a.overlays, loading)
		return a, loading.Init()
	case backupStatusLoadedMsg:
		return a.handleBackupStatusLoaded(m)
	case backupRunCompletedMsg:
		return a.handleBackupRunCompleted(m)
	case backupListLoadedMsg:
		return a.handleBackupListLoaded(m)
	case pingLoadedMsg:
		if m.err != nil {
			a.daemonVersion = "unavailable"
			return a, nil
		}
		a.daemonVersion = m.version
		a.hostRole = m.hostRole
		a.usptoConfigured = m.usptoConfigured
		a.backupConfigured = m.backupConfigured
		a.sourceMode = m.sourceMode
		if !m.usptoConfigured {
			a.usptoConnection = serviceNoKey
		} else if a.usptoConnection == "" || a.usptoConnection == serviceNoKey {
			a.usptoConnection = serviceChecking
		}
		if !m.backupConfigured {
			a.backupConnection = serviceNoKey
		} else if a.backupConnection == "" || a.backupConnection == serviceNoKey {
			a.backupConnection = serviceChecking
		}
		return a, a.broadcast(pane.ServiceStatusChangedMsg{
			ActiveAI:     a.activeAIString(),
			ActiveSearch: a.activeSearchString(),
			ActiveBackup: a.activeBackupString(),
			ActiveDaemon: a.activeDaemonString(),
		})
	case serviceConnectionLoadedMsg:
		a.usptoConnection = m.uspto
		a.usptoAssignmentsActivated = m.usptoInfo.AssignmentsActivated
		a.backupConnection = m.backup
		if m.uspto == serviceConnected && !m.usptoInfo.AssignmentsActivated {
			title := "Warning: Patent Assignment API Not Active"
			lines := []string{
				"Your USPTO ODP API Key is connected,",
				"BUT the Patent Assignment Search product is not active.",
				"",
				"To pull post-grant transfers (assignee history),",
				"please log in to developer.uspto.gov and",
				"subscribe your API key to product:",
				"  \"Patent Assignment Search\"",
			}
			a.overlays = append(a.overlays, overlay.NewNoticeOverlay(a.theme, title, lines))
		}
		return a, a.broadcast(pane.ServiceStatusChangedMsg{
			ActiveAI:     a.activeAIString(),
			ActiveSearch: a.activeSearchString(),
			ActiveBackup: a.activeBackupString(),
			ActiveDaemon: a.activeDaemonString(),
		})
	case pane.FullTextLoadedMsg:
		failed := m.Err != nil
		a.metrics.ObserveDuration("tui.fulltext.fetch", m.Duration, failed)
		if failed {
			a.log().Error("full text fetch failed",
				slog.String("number", m.Number.String()),
				slog.Int64("duration_ms", m.Duration.Milliseconds()),
				slog.String("error", m.Err.Error()))
		} else {
			claims, paragraphs := 0, 0
			if m.FullText != nil {
				claims, paragraphs = len(m.FullText.Claims), len(m.FullText.Paragraphs)
			}
			a.log().Info("full text fetched",
				slog.String("number", m.Number.String()),
				slog.Int("claims", claims),
				slog.Int("paragraphs", paragraphs),
				slog.Int64("duration_ms", m.Duration.Milliseconds()))
		}
		return a, tea.Batch(a.broadcast(msg), a.broadcastOverlays(msg))
	case pane.CopyToClipboardMsg:
		if err := copyToClipboard(m.Text); err != nil {
			a.metrics.IncCounter("tui.clipboard.copy.error", 1)
			a.log().Error("clipboard copy failed", slog.String("error", err.Error()))
			a.setErr(text.StatusClipboardFailed, err.Error())
		} else {
			a.metrics.IncCounter("tui.clipboard.copy.ok", 1)
			a.log().Info("copied to clipboard", slog.Int("bytes", len(m.Text)))
			a.setStatus(text.StatusCopiedToClipboard, len(m.Text))
		}
		return a, nil
	case pane.NoteAddMsg:
		if a.notes.Add(m.Number, m.Locator, m.CapturedAt, m.Text) {
			a.metrics.IncCounter("tui.notes.add", 1)
			a.log().Info("note added",
				slog.String("number", m.Number.String()),
				slog.String("locator", m.Locator))
			a.setStatus(text.StatusNotesAdded, m.Locator)
		}
		return a, nil
	case pane.NoteOpenMsg:
		a.overlays = append(a.overlays, newNotesBufferOverlay(a.theme, m.Number, m.Patent, a))
		return a, nil
	case fullTextSearchDoneMsg:
		return a.handleFullTextSearchDone(m)
	case pane.PatentNoteOpenMsg:
		if a.client == nil {
			a.setErr(text.StatusDaemonUnavailable)
			return a, nil
		}
		if a.activeProject == nil {
			a.setErr(text.StatusNoActiveProject)
			return a, nil
		}
		o := overlay.NewPatentNoteEditor(a.client, a.theme, a.activeProject.ID, m.Number)
		a.overlays = append(a.overlays, o)
		return a, o.Init()
	case busEventMsg:
		return a, tea.Batch(
			a.handleEvent(m.event),
			a.broadcastOverlays(m.event),
			a.listen())
	case eventsClosedMsg:
		a.setErr(text.StatusDaemonClosed)
		return a, nil
	default:
		// rpc results, spinner ticks and the like — let every pane/overlay consume what is theirs.
		return a, tea.Batch(a.broadcast(msg), a.broadcastOverlays(msg), a.observeFocus())
	}
}

// broadcast forwards a message to every pane.
func (a *App) broadcast(msg tea.Msg) tea.Cmd {
	var cmds []tea.Cmd
	for i, p := range a.panes {
		updated, cmd := p.Update(msg)
		a.panes[i] = updated
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	return tea.Batch(cmds...)
}

// broadcastOverlays forwards a message to every overlay.
func (a *App) broadcastOverlays(msg tea.Msg) tea.Cmd {
	var cmds []tea.Cmd
	for i, ov := range a.overlays {
		if u, ok := ov.(interface {
			Update(tea.Msg) (overlay.Overlay, tea.Cmd)
		}); ok {
			updated, cmd := u.Update(msg)
			a.overlays[i] = updated
			if cmd != nil {
				cmds = append(cmds, cmd)
			}
		}
	}
	return tea.Batch(cmds...)
}

// handleKey feeds a key press through the chord reader and keymap.
func (a *App) handleKey(m tea.KeyMsg) (tea.Model, tea.Cmd) {
	if len(a.overlays) > 0 {
		if handler, ok := a.focusedOverlay().(overlay.KeyHandler); ok {
			updated, cmd, consumed := handler.HandleKey(m)
			a.overlays[len(a.overlays)-1] = updated
			if consumed {
				return a, cmd
			}
		}
	}
	if a.search != nil && len(a.overlays) == 0 {
		// Tab toggles focus between the preview and the results dock. While the
		// dock has focus its keys drive the list (and the preview follows); while
		// the preview has focus, keys fall through to the normal pane routing.
		if m.String() == "tab" {
			if a.search.focus == focusDock {
				a.search.focus = focusPreview
			} else {
				a.search.focus = focusDock
			}
			return a, nil
		}
		if a.search.focus == focusDock {
			if cmd, ok := a.handleDockKey(m); ok {
				return a, cmd
			}
		}
	}
	if len(a.overlays) == 0 {
		if interceptor, ok := a.focusedPane().(pane.KeyHandler); ok {
			updated, cmd, consumed := interceptor.HandleKey(m)
			a.panes[len(a.panes)-1] = updated
			if consumed {
				return a, cmd
			}
		}
	}
	stack := a.keyStack()
	chord, ok := a.reader.Feed(keys.Key(m.String()), stack.Match)
	if !ok {
		return a, nil // buffered as part of a longer sequence
	}
	id, ok := stack.Resolve(chord.Sequence())
	if !ok {
		return a, nil // unbound sequence
	}
	return a.invoke(id, invocation{repeat: chord.Repeat(), source: "key"})
}

// keyStack composes the active keymap. With an overlay open the pane layer is
// deliberately left out so only the overlay and global bindings apply.
func (a *App) keyStack() *keymap.Stack {
	stack := keymap.NewStack(a.keymaps.Base())
	var scope command.Scope
	if len(a.overlays) > 0 {
		scope = command.ScopeOverlay
	} else {
		scope = a.focusedPane().Scope()
	}
	if layer := a.keymaps.Scope(scope); layer != nil {
		stack.Push(layer)
	}
	return stack
}

// invoke carries out a resolved command. App-level commands run from the
// appHandlers table; everything else is forwarded to the focused overlay or
// pane — but only when that overlay or pane lists the command in Handles, so a
// command can never be silently dropped.
func (a *App) invoke(id command.ID, inv invocation) (tea.Model, tea.Cmd) {
	start := time.Now()
	if handler, ok := appHandlers[id]; ok {
		inv = a.withSelectionArgs(id, inv)
		model, cmd := handler(a, inv)
		a.observeCommand(id, inv, "app", true, time.Since(start))
		return model, cmd
	}
	if len(a.overlays) > 0 {
		ov := a.focusedOverlay()
		if !slices.Contains(ov.Handles(), id) {
			a.observeCommand(id, inv, "overlay", false, time.Since(start))
			return a.unhandled(id)
		}
		updated, cmd := ov.Command(id, inv.repeat)
		a.overlays[len(a.overlays)-1] = updated
		a.observeCommand(id, inv, "overlay", true, time.Since(start))
		return a, cmd
	}
	p := a.focusedPane()
	if !slices.Contains(p.Handles(), id) {
		a.observeCommand(id, inv, "pane", false, time.Since(start))
		return a.unhandled(id)
	}
	updated, cmd := p.Command(id, pane.Invocation{Repeat: inv.repeat, Args: inv.args})
	a.panes[len(a.panes)-1] = updated
	a.observeCommand(id, inv, "pane", true, time.Since(start))
	return a, cmd
}

func (a *App) withSelectionArgs(id command.ID, inv invocation) invocation {
	if len(inv.args) > 0 {
		return inv
	}
	if len(a.overlays) > 0 {
		if provider, ok := a.focusedOverlay().(commandArgProvider); ok {
			if args, ok := provider.CommandArgs(id); ok && len(args) > 0 {
				inv.args = args
				return inv
			}
		}
	}
	if len(a.panes) > 0 {
		if provider, ok := a.focusedPane().(commandArgProvider); ok {
			if args, ok := provider.CommandArgs(id); ok && len(args) > 0 {
				inv.args = args
			}
		}
	}
	return inv
}

func (a *App) observeCommand(id command.ID, inv invocation, target string, handled bool, d time.Duration) {
	source := inv.source
	if source == "" {
		source = "unknown"
	}
	if a.metrics != nil {
		name := commandMetricName(string(id))
		a.metrics.IncCounter(commandMetricName(commandMetricRunCount), 1)
		a.metrics.IncCounter(name+"."+commandMetricRunCount, 1)
		a.metrics.ObserveDuration(name+"."+commandMetricHandlingTime, d, !handled)
		if !handled {
			a.metrics.IncCounter(commandMetricName(commandMetricNotHandledCount), 1)
		}
	}
	attrs := []any{
		slog.String("command_id", string(id)),
		slog.String("source", source),
		slog.String("target", target),
		slog.Int("repeat", inv.repeat),
		slog.Int("args", len(inv.args)),
		slog.Int64("duration_ms", d.Milliseconds()),
	}
	if !handled {
		a.log().Warn("tui command unhandled", attrs...)
		return
	}
	a.log().Info("tui command dispatched", attrs...)
}

func commandMetricName(parts ...string) string {
	name := string(observability.MetricNamespaceTUI) + "." + commandMetricGroup
	for _, part := range parts {
		if part != "" {
			name += "." + part
		}
	}
	return name
}

// unhandled reports a command that reached invoke with no handler. validateWiring
// makes this unreachable for bound keys and typed commands; it stays as a
// visible last line of defence rather than a silent no-op.
func (a *App) unhandled(id command.ID) (tea.Model, tea.Cmd) {
	a.setErr(text.StatusUnhandledCommand, string(id))
	return a, nil
}

type aiAnalysisResultMsg struct {
	number  domain.PatentNumber
	patent  domain.Patent
	locator string
	result  string
	err     error
}

func (a *App) runAIAnalysis(patent domain.Patent, actionType, customPrompt string) tea.Cmd {
	analyzer := a.buildAnalyzer()
	prompt, locator := ai.PromptForAction(actionType, a.aiProvider)
	if customPrompt != "" {
		prompt = customPrompt
		locator = "AI Custom: " + customPrompt
		if len(customPrompt) > 20 {
			locator = "AI Custom: " + customPrompt[:20] + "..."
		}
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		res, err := analyzer.AnalyzePatent(ctx, patent, prompt)
		return aiAnalysisResultMsg{
			number:  patent.Number,
			patent:  patent,
			locator: locator,
			result:  res,
			err:     err,
		}
	}
}

func (a *App) checkPatentExists(targetIndex int, number domain.PatentNumber) tea.Cmd {
	client := a.client
	project := ""
	if a.activeProject != nil {
		project = string(a.activeProject.ID)
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var res proto.PatentResult
		err := client.Call(ctx, proto.MethodPatentGet, proto.PatentGetParams{Number: number, Project: domain.ProjectID(project)}, &res)
		exists := err == nil
		return historyCheckResultMsg{
			targetIndex: targetIndex,
			number:      number,
			exists:      exists,
			err:         err,
		}
	}
}

func (a *App) recordOfficeActionOpen(id string) tea.Cmd {
	client := a.client
	return func() tea.Msg {
		if client == nil || id == "" {
			return nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var res proto.OfficeActionResult
		_ = client.Call(ctx, proto.MethodOfficeActionOpen, proto.OfficeActionIDParams{ID: id}, &res)
		return nil
	}
}

func (a *App) recordDocumentOpen(id string) tea.Cmd {
	client := a.client
	return func() tea.Msg {
		if client == nil || id == "" {
			return nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var res proto.MatterDocumentResult
		_ = client.Call(ctx, proto.MethodMatterDocumentOpen, proto.MatterDocumentIDParams{ID: id}, &res)
		return nil
	}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
