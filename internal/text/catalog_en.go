package text

import "maps"

// Named keys for strings that are not command titles. Command titles and help
// lines are keyed by ID through CmdTitle/CmdHelp and need no constant here.
const (
	// Status-line messages.
	StatusWelcome                   Key = "status.welcome"
	StatusActiveProject             Key = "status.active_project"
	StatusActiveProjectSaveErr      Key = "status.active_project_save_err"
	StatusClearedProject            Key = "status.cleared_project"
	StatusProjectNotFound           Key = "status.project_not_found"
	StatusNoPatentSelected          Key = "status.no_patent_selected"
	StatusNoActiveProject           Key = "status.no_active_project"
	StatusDaemonUnavailable         Key = "status.daemon_unavailable"
	StatusNoProjectSelection        Key = "status.no_project_selection"
	StatusNoProjectSelected         Key = "status.no_project_selected"
	StatusUnknownCommand            Key = "status.unknown_command"
	StatusCommandNotHere            Key = "status.command_not_here"
	StatusUsage                     Key = "status.usage"
	StatusUnhandledCommand          Key = "status.unhandled_command"
	StatusInvalidPatentNumber       Key = "status.invalid_patent_number"
	StatusGeneric                   Key = "status.generic"
	StatusLoadingPatent             Key = "status.loading_patent"
	StatusDaemonClosed              Key = "status.daemon_closed"
	StatusAIAnalysisStarted         Key = "status.ai_analysis_started"
	StatusAIAnalysisFailed          Key = "status.ai_analysis_failed"
	StatusAIAnalysisComplete        Key = "status.ai_analysis_complete"
	StatusCrawlProgress             Key = "status.ingest_progress"
	StatusCrawlFailed               Key = "status.ingest_failed"
	StatusCrawlComplete             Key = "status.ingest_complete"
	StatusCrawlStarted              Key = "status.ingest_started"
	StatusCrawlStartFailed          Key = "status.ingest_start_failed"
	StatusCrawlDepthMax             Key = "status.ingest_depth_max"
	StatusAddFailed                 Key = "status.add_failed"
	StatusAdded                     Key = "status.added"
	StatusAddedNoCrawl              Key = "status.added_no_ingest"
	StatusXMLFetched                Key = "status.xml_fetched"
	StatusXMLCached                 Key = "status.xml_cached"
	StatusXMLFetchFailed            Key = "status.xml_fetch_failed"
	StatusXMLOpenFailed             Key = "status.xml_open_failed"
	StatusXMLOpened                 Key = "status.xml_opened"
	StatusXMLBatchStarted           Key = "status.xml_batch_started"
	StatusXMLBatchProgress          Key = "status.xml_batch_progress"
	StatusXMLBatchDone              Key = "status.xml_batch_done"
	StatusFullTextSearching         Key = "status.fulltext_searching"
	StatusFullTextSearchFailed      Key = "status.fulltext_search_failed"
	StatusFullTextNoMatches         Key = "status.fulltext_no_matches"
	StatusFullTextNoBodies          Key = "status.fulltext_no_bodies"
	StatusFullTextResults           Key = "status.fulltext_results"
	StatusAddBatchStarted           Key = "status.add_batch_started"
	StatusAddRelatedDone            Key = "status.add_related_done"
	StatusAddRelatedFailed          Key = "status.add_related_failed"
	StatusAssignmentsFetched        Key = "status.assignments_fetched"
	StatusAssignmentsFetchFailed    Key = "status.assignments_fetch_failed"
	StatusAssignmentsBatchFetched   Key = "status.assignments_batch_fetched"
	StatusOrphanLoadFailed          Key = "status.orphan_load_failed"
	StatusSetStateFailed            Key = "status.set_state_failed"
	StatusSetState                  Key = "status.set_state"
	StatusIDSUpdateFailed           Key = "status.ids_update_failed"
	StatusIDSCycled                 Key = "status.ids_cycled"
	StatusNotesAdded                Key = "status.notes_added"
	StatusNotesFlushed              Key = "status.notes_flushed"
	StatusNotesSavedToPatentNote    Key = "status.notes_saved_to_patent_note"
	StatusCopiedToClipboard         Key = "status.copied_to_clipboard"
	StatusClipboardFailed           Key = "status.clipboard_failed"
	StatusExportFailed              Key = "status.export_failed"
	StatusExportDone                Key = "status.export_done"
	StatusNotesExportDone           Key = "status.notes_export_done"
	StatusNotesExportFailed         Key = "status.notes_export_failed"
	StatusFamilyExportDone          Key = "status.family_export_done"
	StatusFamilyExportFailed        Key = "status.family_export_failed"
	StatusFamilyExportPDFOpenFailed Key = "status.family_export_pdf_open_failed"
	StatusNotesLoadFailed           Key = "status.notes_load_failed"
	StatusNotesSorted               Key = "status.notes_sorted"
	StatusProjectCreateFailed       Key = "status.project_create_failed"
	StatusProjectCreated            Key = "status.project_created"
	StatusProjectNameEmpty          Key = "status.project_name_empty"
	StatusImportFailed              Key = "status.import_failed"
	StatusImported                  Key = "status.imported"
	StatusAddedExportDone           Key = "status.added_export_done"
	StatusAddedExportFailed         Key = "status.added_export_failed"
	StatusAddedImportFailed         Key = "status.added_import_failed"
	StatusTagFailed                 Key = "status.tag_failed"
	StatusTagged                    Key = "status.tagged"
	StatusUntagFailed               Key = "status.untag_failed"
	StatusUntagged                  Key = "status.untagged"
	StatusDeleteFailed              Key = "status.delete_failed"
	StatusDeleted                   Key = "status.deleted"
	StatusBatchDeleted              Key = "status.batch_deleted"
	StatusClearCacheFailed          Key = "status.clear_cache_failed"
	StatusCacheCleared              Key = "status.cache_cleared"
	StatusAllCacheCleared           Key = "status.all_cache_cleared"
	StatusBatchSetState             Key = "status.batch_set_state"
	StatusBatchAdded                Key = "status.batch_added"
	StatusFilter                    Key = "status.filter"
	StatusBrowserOpenFailed         Key = "status.browser_open_failed"
	StatusBrowserOpened             Key = "status.browser_opened"
	StatusTagTaxonomyAddFailed      Key = "status.tag_taxonomy_add_failed"
	StatusTagTaxonomyAdded          Key = "status.tag_taxonomy_added"
	StatusTagTaxonomyDeleteFailed   Key = "status.tag_taxonomy_delete_failed"
	StatusTagTaxonomyDeleted        Key = "status.tag_taxonomy_deleted"
	StatusTagTaxonomyListFailed     Key = "status.tag_taxonomy_list_failed"
	StatusTagPatentAddFailed        Key = "status.tag_patent_add_failed"
	StatusTagPatentAdded            Key = "status.tag_patent_added"
	StatusTagPatentDeleteFailed     Key = "status.tag_patent_delete_failed"
	StatusTagPatentDeleted          Key = "status.tag_patent_deleted"
	StatusTagPatentListFailed       Key = "status.tag_patent_list_failed"

	// History navigation.
	StatusHistoryEmpty             Key = "status.history_empty"
	StatusHistoryAtEnd             Key = "status.history_at_end"
	StatusHistoryPatentUnavailable Key = "status.history_patent_unavailable"

	// Classification definitions.
	StatusClassificationLookupFailed  Key = "status.classification_lookup_failed"
	StatusClassificationLookupSuccess Key = "status.classification_lookup_success"
	StatusClassificationListFailed    Key = "status.classification_list_failed"
	StatusClassificationDeleteFailed  Key = "status.classification_delete_failed"
	StatusClassificationDeleted       Key = "status.classification_deleted"

	// Header / footer navigation hints.
	HintCommands        Key = "hint.commands"
	HintCommand         Key = "hint.command"
	HintDetail          Key = "hint.detail"
	HintCitations       Key = "hint.citations"
	HintCitedBy         Key = "hint.cited_by"
	HintParents         Key = "hint.parents"
	HintChildren        Key = "hint.children"
	HintFamily          Key = "hint.family"
	HintIDS             Key = "hint.ids"
	HintProjects        Key = "hint.projects"
	HintProjectActions  Key = "hint.project_actions"
	HintBack            Key = "hint.back"
	HintNewProject      Key = "hint.new_project"
	HintSelectProject   Key = "hint.select_project"
	HintSelect          Key = "hint.select"
	HintClearActive     Key = "hint.clear_active"
	HintExportIDS       Key = "hint.export_ids"
	HintExportIDSPDF    Key = "hint.export_ids_pdf"
	HintIDSHeader       Key = "hint.ids_header"
	HintNotes           Key = "hint.notes"
	HintExportNotes     Key = "hint.export_notes"
	HintCopy            Key = "hint.copy"
	HintCopyAll         Key = "hint.copy_all"
	HintStage           Key = "hint.stage"
	HintFind            Key = "hint.find"
	HintCollapse        Key = "hint.collapse"
	HintQuickList       Key = "hint.quicklist"
	HintFullTextSearch  Key = "hint.fulltext_search"
	HintNoteAdd         Key = "hint.note_add"
	HintNoteOpen        Key = "hint.note_open"
	HintCrawl           Key = "hint.ingest"
	HintLookup          Key = "hint.fetch"
	HintClassifications Key = "hint.classifications"
	HintBrowse          Key = "hint.browse"
	HintFullText        Key = "hint.fulltext"
	HintJump            Key = "hint.jump"
	HintHelp            Key = "hint.help"
	HintQuit            Key = "hint.quit"
	HintMove            Key = "hint.move"
	HintSlashCommands   Key = "hint.slash_commands"
	HintHistory         Key = "hint.history"
	HintOAOpen          Key = "hint.oa_open"
	HintOAAdd           Key = "hint.oa_add"
	HintOAAssign        Key = "hint.oa_assign"
	HintOAResponse      Key = "hint.oa_response"
	HintDocuments       Key = "hint.documents"
	HintComms           Key = "hint.comms"
	HintNotesEditor     Key = "hint.notes_editor"
	SplashCreateHint    Key = "splash.create_hint"
	SplashCreateKeyHint Key = "splash.create_key_hint"

	// Overlays.
	OverlayHelpTitle       Key = "overlay.help.title"
	OverlayCommandsTitle   Key = "overlay.commands.title"
	OverlayCommandTitle    Key = "overlay.command.title"
	PromptFilterHint       Key = "overlay.prompt.filter_hint"
	PromptDirectHint       Key = "overlay.prompt.direct_hint"
	PromptNoMatch          Key = "overlay.prompt.no_match"
	PromptRunHint          Key = "overlay.prompt.run_hint"
	HelpSectionGlobal      Key = "help.section.global"
	HelpSectionCatalog     Key = "help.section.catalog"
	HelpSectionDetail      Key = "help.section.detail"
	HelpSectionCitations   Key = "help.section.citations"
	HelpSectionFamily      Key = "help.section.family"
	HelpSectionIDS         Key = "help.section.ids"
	HelpSectionProjects    Key = "help.section.projects"
	HelpSectionOverlay     Key = "help.section.overlay"
	HelpSectionAvailable   Key = "help.section.available"
	NewProjectTitle        Key = "overlay.new_project.title"
	NewProjectCaption      Key = "overlay.new_project.caption"
	AddPatentTitle         Key = "overlay.add_patent.title"
	AddPatentCaption       Key = "overlay.add_patent.caption"
	FullTextSearchTitle    Key = "overlay.fulltext_search.title"
	FullTextSearchCaption  Key = "overlay.fulltext_search.caption"
	EditIDSKindTitle       Key = "overlay.ids.kind.title"
	EditIDSKindCaption     Key = "overlay.ids.kind.caption"
	EditIDSCountryTitle    Key = "overlay.ids.country.title"
	EditIDSCountryCaption  Key = "overlay.ids.country.caption"
	EditIDSPassagesTitle   Key = "overlay.ids.passages.title"
	EditIDSPassagesCaption Key = "overlay.ids.passages.caption"
	EditIDSNotesTitle      Key = "overlay.ids.notes.title"
	EditIDSNotesCaption    Key = "overlay.ids.notes.caption"
	EditPatentNoteTitle    Key = "overlay.patent_note.title"
	EditPatentNoteCaption  Key = "overlay.patent_note.caption"
	EditGeminiKeyTitle     Key = "overlay.edit_gemini_key.title"
	EditGeminiKeyCaption   Key = "overlay.edit_gemini_key.caption"
	EditGeminiModelTitle   Key = "overlay.edit_gemini_model.title"
	EditGeminiModelCaption Key = "overlay.edit_gemini_model.caption"
	EditOllamaHostTitle    Key = "overlay.edit_ollama_host.title"
	EditOllamaHostCaption  Key = "overlay.edit_ollama_host.caption"
	EditOllamaModelTitle   Key = "overlay.edit_ollama_model.title"
	EditOllamaModelCaption Key = "overlay.edit_ollama_model.caption"
	EditOpenAIKeyTitle     Key = "overlay.edit_openai_key.title"
	EditOpenAIKeyCaption   Key = "overlay.edit_openai_key.caption"
	EditOpenAIModelTitle   Key = "overlay.edit_openai_model.title"
	EditOpenAIModelCaption Key = "overlay.edit_openai_model.caption"
	EditUSPTOKeyTitle      Key = "overlay.edit_uspto_key.title"
	EditUSPTOKeyCaption    Key = "overlay.edit_uspto_key.caption"
	TextInputHint          Key = "overlay.text_input.hint"
)

// cmdStrings is the title/help text for every command, keyed by command ID.
// English() expands it into CmdTitle/CmdHelp catalog entries.
var cmdStrings = map[string][2]string{
	"nav.down":                               {"Down", "Move the cursor down one row."},
	"nav.up":                                 {"Up", "Move the cursor up one row."},
	"nav.page-down":                          {"Page down", "Scroll down one page."},
	"nav.page-up":                            {"Page up", "Scroll up one page."},
	"nav.top":                                {"Top", "Jump to the first row."},
	"nav.bottom":                             {"Bottom", "Jump to the last row."},
	"nav.reselect-last":                      {"Reselect last", "Jump back to the last active patent."},
	"view.detail":                            {"Open detail", "Open the selected patent's detail view."},
	"view.ai-menu":                           {"AI Curation Menu", "Open the AI curation and analysis popup menu."},
	"view.settings-ai":                       {"AI & Search Settings", "Open the AI engines and search crawls configuration settings."},
	"view.assignees":                         {"Open assignee timeline", "Open the single-patent ownership timeline showing recorded USPTO assignment details."},
	"view.assignees-project":                 {"Project Assignees Rollup", "Open the active project's assignee rollup: current owners (live patents only) vs. every assignee ever, with live/expired/not-fetched coverage."},
	"view.all-assignees-history":             {"Open all assignees history", "Open the history popup for all assignees, preselecting the current patent's assignee when available."},
	"patent.expiration-date":                 {"Patent expiration analysis", "Compute the statutory U.S. expiration date (filing + 20y, PTA/PTE, terminal disclaimer) and compare it with the Google Patents estimate. Add 'refresh' to re-fetch from the USPTO."},
	"view.classification-stats":              {"Open classification stats", "Open the statistics popup for all classifications, preselecting the current patent's codes when available."},
	"view.inventors":                         {"Open inventors stats", "Open the statistics popup for the patent's inventors when cursor is on the inventors line."},
	"view.inventors.direct":                  {"Open inventors stats direct", "Open the statistics popup for the patent's inventors directly."},
	"view.browser":                           {"Open browser", "Open the selected patent's page in the browser, or a typed patent number when given."},
	"view.browser-uspto":                     {"Browse USPTO", "Open the USPTO grant XML URL, falling back to the publication XML URL."},
	"view.browser-uspto-grant":               {"Browse USPTO grant", "Open the selected patent's USPTO grant XML URL."},
	"view.browser-uspto-pgpub":               {"Browse USPTO publication", "Open the selected patent's USPTO pre-grant publication XML URL."},
	"view.browser-google":                    {"Browse Google", "Open the selected patent on Google Patents, regardless of saved source."},
	"view.metrics":                           {"Metrics", "Open the daemon metrics dashboard overlay."},
	"docs":                                   {"Docs", "Open the project documentation list from the daemon."},
	"docs.open":                              {"Open docs", "Open the project documentation list from the daemon."},
	"docs.show":                              {"Show doc", "Open one project documentation file by ID, such as README.md or docs/00_HOW_TO_TUI.md."},
	"docs.browser":                           {"Open doc in browser", "Render one project documentation file to HTML in the daemon, then open it in the default browser."},
	"backup.status":                          {"Backup status", "Check daemon local backups and remote backup-store connectivity (e.g., Backblaze B2) via RPC."},
	"backup.run":                             {"Backup database (local)", "Create a consistent SQLite hot backup on the daemon host."},
	"backup.push":                            {"Backup & push to backup-store", "Create a consistent SQLite hot backup on the daemon and upload it to the configured backup-store (e.g., Backblaze B2)."},
	"backup.list":                            {"List backups", "List local backups on the daemon and remote backups in the configured backup-store."},
	"view.activity":                          {"Activity replay", "Open the activity journal for review and replay."},
	"view.patent-note":                       {"Open patent note", "Open the project-scoped markdown note editor for the selected patent."},
	"view.citations":                         {"Open citations", "Show patents the selected patent cites."},
	"view.cited-by":                          {"Open cited by", "Show patents that cite the selected patent."},
	"view.parents":                           {"Open parents", "Show parent patents of the selected patent."},
	"view.children":                          {"Open children", "Show child patents of the selected patent."},
	"view.family":                            {"Open family graph", "Show a bounded BFS parent/child family graph for the selected patent."},
	"view.family-depth-more":                 {"Increase family depth", "Increase the family graph BFS depth and reload the graph."},
	"view.family-depth-less":                 {"Decrease family depth", "Decrease the family graph BFS depth and reload the graph."},
	"view.family-export-mermaid":             {"Copy Mermaid graph", "Copy a simplified Mermaid diagram for the current family graph to the clipboard."},
	"crawl.depth.max":                        {"Show crawl depth max", "Show the daemon's default maximum family-crawl depth."},
	"view.ids":                               {"Open IDS", "Open the selected patent's IDS entry editor."},
	"view.projects":                          {"Open projects", "Open the project list."},
	"view.back":                              {"Back", "Return to the previous pane."},
	"view.close-overlay":                     {"Close", "Close the focused overlay."},
	"view.refresh":                           {"Refresh", "Reload the current pane from the daemon."},
	"search.open":                            {"Command palette", "Open the command palette."},
	"command.open":                           {"Command prompt", "Open the command prompt."},
	"view.jump":                              {"Jump to field", "Jump straight to a labelled field in the detail view."},
	"app.quit":                               {"Quit", "Quit the application."},
	"app.help":                               {"Help", "Show the help screen."},
	"patent.list":                            {"List patents", "List stored patents."},
	"patent.get":                             {"Get patent", "Fetch one patent's record."},
	"patent.relations":                       {"Patent relations", "List a patent's family-graph edges."},
	"patent.family_graph":                    {"Patent family graph", "Load a bounded parent/child family DAG around one patent."},
	"project.list":                           {"List projects", "List all projects."},
	"ids.export":                             {"Export IDS", "Build the Information Disclosure Statement for the selected project."},
	"patent.mark-active":                     {"Mark active", "Set the selected patent to the active review state."},
	"patent.mark-under-review":               {"Mark under review", "Set the selected patent to under review."},
	"patent.mark-ignored":                    {"Mark ignored", "Set the selected patent to ignored."},
	"patent.mark-deleted":                    {"Mark deleted", "Soft-delete the selected patent from the project."},
	"patent.delete":                          {"Delete patent", "Permanently remove the selected patent from the database."},
	"patent.clear-cache":                     {"Clear patent cache", "Clear the parsed XML claims and description cache for the selected patent(s)."},
	"select.visual":                          {"Visual select", "Toggle visual mode at the cursor to begin range selection."},
	"select.clear":                           {"Clear selection", "Exit visual mode and clear the selection range."},
	"select.all":                             {"Select all", "Select every patent in the current list."},
	"highlight.family":                       {"Highlight family", "Toggle inline highlight of parent/child rows of the selected patent."},
	"highlight.citations":                    {"Highlight citations", "Toggle inline highlight of citations and cited-by rows of the selected patent."},
	"relation_filter.collapse":               {"Collapse relations", "Collapse catalog view to show only highlighted relation rows."},
	"relation_filter.expand":                 {"Expand relations", "Expand catalog view to show all patents."},
	"col.next":                               {"Next column", "Move the visual focus to the next column."},
	"col.prev":                               {"Prev column", "Move the visual focus to the previous column."},
	"col.sort-apply":                         {"Apply sort", "Apply sorting to the currently focused column."},
	"patent.add-to-project":                  {"Add to project", "Add the selected patent to the active project."},
	"patent.add-uspto":                       {"Add via USPTO", "Add the selected patent and force a single-patent USPTO fetch without Google fallback."},
	"patent.add-google":                      {"Add via Google", "Add the selected patent and force a single-patent Google Patents fetch without USPTO fallback."},
	"patent.add-related":                     {"Add related", "Grant active-project membership to every family-graph neighbor (citations, parents, children) of the selected patent that does not yet have one."},
	"patent.orphan-list":                     {"Orphan patents", "Open the list of patents in the database that are not associated with any project."},
	"patent.fetch-uspto":                     {"Fetch USPTO XML", "Download the best available USPTO XML for the selected patent — the grant when one is on record, otherwise the pre-grant publication."},
	"patent.fetch-uspto-pgpub":               {"Fetch PGPub XML", "Download the pre-grant publication XML for the selected patent from the USPTO bulk dataset."},
	"patent.fetch-uspto-grant":               {"Fetch Grant XML", "Download the grant XML for the selected patent from the USPTO bulk dataset."},
	"patent.fetch-uspto-assignments":         {"Fetch Assignment chain", "Pull the full chain of recorded assignments for the selected patent from the USPTO Patent Assignment Search API."},
	"patent.fetch-uspto-assignments-project": {"Fetch Assignments (project)", "Batch-fetch recorded assignments for every curated member of the active project; expired patents are skipped unless 'include-expired' is given."},
	"patent.tag":                             {"Tag patent", "Tag the selected patent within the active project; an unknown name creates the tag."},
	"patent.untag":                           {"Untag patent", "Remove a tag from the selected patent within the active project."},
	"crawl.family":                           {"Crawl family", "Recursively crawl the selected patent's family graph (parents and children)."},
	"crawl.citations":                        {"Crawl citations", "Crawl patents the selected patent cites."},
	"crawl.citedby":                          {"Crawl cited-by", "Crawl patents that cite the selected patent."},
	"crawl.all":                              {"Crawl all", "Crawl the full family graph including citations and cited-by."},
	"patent.lookup":                          {"Lookup patent", "Fetch the selected patent's record from the web."},
	"patent.import":                          {"Import patent", "Fetch a patent by number (add 'force' to bypass the cache) or load a fixture file by path."},
	"patent.add-file":                        {"Add patents from file", "Bulk-add every patent number listed in a plain-text file into the active project, with manual provenance — the inverse of Export added list. With no path, opens a file picker."},
	"officeaction.add":                       {"Add office action", "Import a USPTO Office Action document into the active project — pass a path, or run with no argument to open a file picker. A form then captures the examiner and dates; the file is copied into the docs export store, hashed, text-extracted, and the response deadline is computed."},
	"officeaction.list":                      {"List office actions", "Open the active project's office-action table; select one to open the split examiner-text / notes editor."},
	"officeaction.assign-patents":            {"Assign to office action", "Assign the selected patent(s) to office action(s) for review. Like :tag.patent.add <name>, pass an office-action name to assign directly (matches its label, case-insensitive); with no argument an office-action picker opens. The assignment shows in the catalog OA column and is filterable with oa:."},
	"officeaction.release-patents":           {"Remove from office action", "Remove the selected patent(s) from office action(s). Pass an office-action name to act directly, or run with no argument to open the picker."},
	"matter.document.add":                    {"Add document", "File a supporting document (a cited reference, a prior response, …) under the active matter — pass a path, or run with no argument to open a file picker. The file is copied into the docs store, hashed, and text-extracted so it can be read and copied from."},
	"matter.document.open":                   {"Open documents", "Open the active matter's document list: every file filed under it (the office action, references, responses). Enter views a document's text, r renames it, d deletes it."},
	"project.matter-type":                    {"Set matter type", "Record the active project's prosecution stage: provisional, nonprovisional, in_prosecution, or issued."},
	"officeaction.respond":                   {"Draft response", "Create an office-action response (a DraftOAResponse linked to the latest office action) and open a split editor: the matter's documents on the left to copy from (ctrl-n/ctrl-p to cycle, yy/p to copy a passage), the REMARKS on the right. ctrl+s saves, ctrl-e exports the .docx."},
	"matter.comm.log":                        {"Log communication", "Record one entry in the matter's communications log — an email, phone call, examiner interview, filing, or note — capturing who it was with and what happened."},
	"matter.comm.open":                       {"Open communications", "Open the matter's communications log: every recorded email, call, interview, filing, and note, newest first. Enter views the full comment, d deletes an entry."},
	"conflict.flag":                          {"Flag conflict", "Flag a record as conflicting within the active matter — material prior art, an interfering application, a reference reading on the claims. Pass the patent number and an optional reason, e.g. :conflict.flag US10000000B2 anticipates claim 1. Conflicting records show a ⚠ badge in the patent list."},
	"conflict.list":                          {"List conflicts", "Open the matter's conflicts list: every record flagged as conflicting, newest first. Enter views the reason, r resolves, w waives, o re-opens, d deletes an entry. Only open conflicts drive the patent-list ⚠ badge."},
	"time.log":                               {"Log time", "Record a manual time entry against the matter: an activity (reading/writing/ai/call/admin), a duration (e.g. 30m, 1h15m, 1:15, or plain minutes), and an optional note. Manual entries are validated on entry."},
	"time.validate":                          {"Validate time", "Review auto-captured time before it is billed: correct each entry's activity/duration/note, then validate (or delete) it. Auto entries (editor focus, AI calls) start unvalidated."},
	"time.show":                              {"Show time", "Show the matter's billing readout: recorded time by activity, the validated/unvalidated split, and AI usage (calls + tokens)."},
	"deadline.show":                          {"Show deadlines", "Open the cross-matter deadlines docket: every pending office-action response and patent maintenance fee, soonest due first, with overdue/due-soon cues. p marks one done, x dismisses it."},
	"deadline.track":                         {"Track renewals", "Track renewal deadlines for the selected or named patent. US granted utilities get the 3.5 / 7.5 / 11.5 maintenance windows (optional entity size large/small/micro). EP applications get EPO annuities from the filing date; granted EPs also get DE/FR/GB national annuities for countries marked validated. Standalone DE/FR/GB patents use that office's calendar."},
	"deadline.untrack":                       {"Untrack renewals", "Stop tracking a patent's U.S. maintenance-fee and EP/national annuity deadlines. Deletes those deadline rows and sets the patent as untracked. Pass a number or use the focused patent."},
	"renewal.validation.fetch":               {"Fetch renewal validations", "Pull EPO OPS legal-status data for an EP patent, derive post-grant national validation country states, and open the validations table. If the patent is already tracked, payable DE/FR/GB annuity deadlines are refreshed."},
	"renewal.validation.list":                {"Show renewal validations", "Open the country-phase validation table for a patent (fetch EPO, set validated/potential/lapsed, track annuities)."},
	"renewal.validation.set":                 {"Set renewal validation", "Manually set one country-phase state: potential, validated, lapsed, or unknown. Validated DE/FR/GB on a tracked EP become payable national annuities; lapsed drops those pending rows."},
	"project.export-added":                   {"Export added list", "Write the active project's manually-added patents to a plain-text list file that Add patents from file can reload. Give a path to write there directly (warning first if it already exists), or omit it to confirm a default location first; a result popup reports how many patents were exported and where."},
	"source.mode":                            {"Source mode", "Show or set provider policy: compare (USPTO + Google cross-check), uspto-first (USPTO, Google fallback), uspto-only, or google-only."},
	"source.compare":                         {"Compare sources", "Review and reconcile differences between data sources (e.g. USPTO vs Google) for the current patent. Opens the split comparison overlay (default choice = USPTO)."},
	"source.bibs":                            {"Source bibliography", "Show every source's bibliographic data side by side for the current patent (USPTO, Google, …), all fields, with differing values highlighted. Read-only."},
	"crawl.cancel":                           {"Cancel crawl", "Cancel a running crawl job."},
	"project.create":                         {"Create project", "Create a new project."},
	"project.activate":                       {"Use project", "Make the selected project the active project for patent actions."},
	"project.clear-active":                   {"Clear active project", "Clear the active project filter and target."},
	"view.filter":                            {"Filter", "Apply a boolean filter to the current list (e.g. :filter tag:prior_art and not state:under_review, :filter class:S04*, :filter inventor:\"Ada Lovelace\" and assignee:Acme* and search:\"widget sensor\")."},
	"find.open":                              {"Find", "Open the inline find bar; type to search, n/N to navigate, Enter to keep, Esc to cancel."},
	"find.next":                              {"Next match", "Jump to the next search match in the full-text viewer."},
	"find.prev":                              {"Previous match", "Jump to the previous search match in the full-text viewer."},
	"ids.edit-field":                         {"Edit IDS field", "Edit the selected IDS field."},
	"ids.toggle-full":                        {"Toggle IDS full", "Toggle whether the full document is cited on the IDS."},
	"ids.cycle-status":                       {"Cycle IDS status", "Cycle the IDS entry status through pending, submitted, and accepted."},
	"ids.delete":                             {"Delete IDS entry", "Remove the current patent from the curated IDS."},
	"view.fulltext":                          {"Full text", "Open the full claims text viewer for the selected patent."},
	"edit.copy":                              {"Copy/yank", "Copy the selection to the clipboard with its locator and capture timestamp."},
	"edit.copy-meta":                         {"Copy with patent info", "Copy the selection to the clipboard with locator, timestamp, and patent attrs."},
	"edit.copy-all":                          {"Copy entire document", "Copy the whole patent (all claims and disclosure) to the clipboard with the patent attrs header — the full document, not just the visible page."},
	"fulltext.stage-next":                    {"Next stage", "Show the next life-cycle stage's full text (application → publication → grant)."},
	"fulltext.stage-prev":                    {"Previous stage", "Show the previous life-cycle stage's full text (grant → publication → application)."},
	"fulltext.collapse-matches":              {"Collapse to matches", "Toggle a collapsed view that shows only the lines matching the current search; press again to expand."},
	"fulltext.quicklist":                     {"Match quicklist", "Toggle a bottom split listing every search match; Tab focuses the list and the body follows the highlighted match. Esc closes it."},
	"search.fulltext":                        {"Search full text", "Search the stored full text of the selected patents for a term and open a quicklist of every match; Enter opens that patent at the match."},
	"edit.note-add":                          {"Add to notes", "Add the selected passage and its locator to the session notes buffer."},
	"edit.note-open":                         {"Open notes", "Show the accumulated notes buffer for this patent."},
	"tag.add":                                {"Create taxonomy tag", "Register a new tag in the project's taxonomy (the `tag.create` command). Distinct from `tag`/`tag.patent.add`, which assign an existing tag to a patent."},
	"tag.list":                               {"List taxonomy tags", "List all tags in the project's taxonomy."},
	"tag.delete":                             {"Delete taxonomy tag", "Remove a tag from the project's taxonomy."},
	"tag.patent.add":                         {"Assign patent tag", "Assign an existing taxonomy tag to the selected patent; unlike `tag`, the tag must already exist."},
	"tag.patent.delete":                      {"Remove patent tag", "Remove a tag assignment from the selected patent."},
	"tag.patent.list":                        {"List patent tags", "List tags assigned to the selected patent."},
	"tag.patent":                             {"Manage patent tags", "Open the interactive tag selector popup for the selected patent(s)."},

	"class.list":             {"List classifications", "List all cached patent classification definitions."},
	"class.lookup":           {"Lookup classification", "Lookup classification code details from the EPO Linked Open Data SPARQL Endpoint."},
	"patent.classifications": {"Show patent classifications", "Open the selected patent's classification codes with their cached descriptions; press L inside to fetch any missing ones."},
	"history.back":           {"History back", "Go back to the previously viewed patent details."},
	"history.forward":        {"History forward", "Go forward in the history of viewed patent details."},
	"view.history":           {"History", "Open the interactive history popup overlay."},
	"view.all-notes":         {"All notes", "Open the all-notes pane listing every project note with sort and export."},
	"notes.sort-toggle":      {"Sort notes", "Toggle note list sort between date (most recent) and patent number."},
	"notes.export-md":        {"Export notes", "Export all project notes to a Markdown file in your home directory."},
	"project.ids-header":     {"Edit IDS header", "Edit the IDS header fields for the active project: application number, filing date, inventor, art unit, examiner, attorney docket number."},
	"ids.export-pdf":         {"Export IDS PDF", "Render the active project's IDS to PDF (PTO/SB/08a + PTO/SB/08c) in the configured exports directory."},
}

// englishNamed is the English text for every named key.
var englishNamed = map[Key]string{
	StatusWelcome:                   "select a project to begin — press ? for help",
	StatusActiveProject:             "active project: %s",
	StatusActiveProjectSaveErr:      "active project: %s (save failed: %s)",
	StatusClearedProject:            "cleared active project",
	StatusProjectNotFound:           "project not found: %s",
	StatusNoPatentSelected:          "no patent selected",
	StatusNoActiveProject:           "select an active project first",
	StatusDaemonUnavailable:         "daemon connection unavailable",
	StatusNoProjectSelection:        "focused pane has no project selection",
	StatusNoProjectSelected:         "no project selected",
	StatusUnknownCommand:            "unknown command: %s",
	StatusCommandNotHere:            "%s is not available here",
	StatusUsage:                     "usage: %s",
	StatusUnhandledCommand:          "unhandled command: %s",
	StatusInvalidPatentNumber:       "invalid patent number: %s",
	StatusGeneric:                   "%s",
	StatusLoadingPatent:             "loading patent %s...",
	StatusDaemonClosed:              "daemon connection closed",
	StatusAIAnalysisStarted:         "AI analysis starting on patent %s via %s...",
	StatusAIAnalysisFailed:          "AI curation failed: %s",
	StatusAIAnalysisComplete:        "AI analysis complete for %s. Report saved in session notes.",
	StatusCrawlProgress:             "crawl %s — depth %d/%d, crawled %d, discovered %d: %s",
	StatusCrawlFailed:               "crawl %s failed: %s  (see activity/logs for source details)",
	StatusCrawlComplete:             "crawl %s complete",
	StatusCrawlStarted:              "crawl started for %s (%s) depth %d",
	StatusCrawlStartFailed:          "crawl failed: %s",
	StatusCrawlDepthMax:             "crawl family depth max: %d",
	StatusAddFailed:                 "add to project failed: %s  (resolution details may be in the error or activity)",
	StatusAdded:                     "added %s to %s",
	StatusAddedNoCrawl:              "added %s — press L to lookup",
	StatusXMLFetched:                "downloaded %s XML to %s (%d bytes, requested %d times)",
	StatusXMLCached:                 "%s XML already on disk: %s (%d bytes, requested %d times)",
	StatusXMLFetchFailed:            "fetch USPTO XML failed: %s",
	StatusXMLOpenFailed:             "open XML failed: %s",
	StatusXMLOpened:                 "opened %s",
	StatusXMLBatchStarted:           "fetching %d USPTO %s XMLs in parallel…",
	StatusXMLBatchProgress:          "USPTO XML batch: %d/%d (cached %d, downloaded %d, failed %d)",
	StatusXMLBatchDone:              "USPTO XML batch done: %d total — downloaded %d, cached %d, failed %d",
	StatusFullTextSearching:         "searching full text of %d patent(s) for %q…",
	StatusFullTextSearchFailed:      "full-text search failed: %s",
	StatusFullTextNoMatches:         "no full-text matches for %q (scanned %d patent(s))",
	StatusFullTextNoBodies:          "no ingested full text for the %d selected patent(s) — fetch USPTO XML first",
	StatusFullTextResults:           "%d full-text match(es) across %d patent(s)%s",
	StatusAddBatchStarted:           "adding %d patents via %s in parallel…",
	StatusAddRelatedDone:            "add.related: granted membership to %d neighbor(s) of %s",
	StatusAddRelatedFailed:          "add.related failed: %s",
	StatusAssignmentsFetched:        "assignments fetched for %s: %d recorded, %d parties",
	StatusAssignmentsFetchFailed:    "fetch assignments failed: %s",
	StatusAssignmentsBatchFetched:   "assignments batch: %d fetched, %d skipped, %d failed (%d recorded)",
	StatusOrphanLoadFailed:          "load orphan patents failed: %s",
	StatusSetStateFailed:            "set state failed: %s",
	StatusSetState:                  "set %s to %s review state in %s",
	StatusIDSUpdateFailed:           "IDS update failed: %s",
	StatusIDSCycled:                 "cycled IDS status for %d patent(s)",
	StatusExportFailed:              "IDS export failed: %s",
	StatusExportDone:                "IDS for %q: %d disclosed reference(s)",
	StatusNotesExportDone:           "exported %d note(s) to %s",
	StatusNotesExportFailed:         "notes export failed: %s",
	StatusFamilyExportDone:          "exported family graph to %s",
	StatusFamilyExportFailed:        "export family graph failed: %s",
	StatusFamilyExportPDFOpenFailed: "exported family graph to %s but failed to open: %s",
	StatusNotesLoadFailed:           "load notes failed: %s",
	StatusNotesSorted:               "sorted by %s",
	StatusProjectCreateFailed:       "create project failed: %s",
	StatusProjectCreated:            "created project %s",
	StatusProjectNameEmpty:          "project name cannot be empty",
	StatusImportFailed:              "import failed: %s",
	StatusImported:                  "imported %s",
	StatusAddedExportDone:           "exported %d added patent(s) to %s",
	StatusAddedExportFailed:         "export added list failed: %s",
	StatusAddedImportFailed:         "load patent list failed: %s",
	StatusTagFailed:                 "tag failed: %s",
	StatusTagged:                    "tagged %s as %q in %s",
	StatusUntagFailed:               "untag failed: %s",
	StatusUntagged:                  "removed tag %q from %s",
	StatusDeleteFailed:              "delete failed: %s",
	StatusDeleted:                   "deleted %s",
	StatusBatchDeleted:              "deleted %d patents",
	StatusClearCacheFailed:          "clear cache failed: %s",
	StatusCacheCleared:              "cleared parsed cache for %d patent(s) (%s reclaimed)",
	StatusAllCacheCleared:           "cleared parsed cache for all %d patent(s) (%s reclaimed)",
	StatusBatchSetState:             "set %d patents to %s in %s",
	StatusBatchAdded:                "added %d patents to %s",
	StatusFilter:                    "%s",
	StatusBrowserOpenFailed:         "open browser failed: %s",
	StatusBrowserOpened:             "opened %d patent page(s) in browser",
	StatusNotesAdded:                "added %s to notes buffer",
	StatusNotesFlushed:              "flushed notes for %s to IDS: %s",
	StatusNotesSavedToPatentNote:    "saved notes for %s to patent note",
	StatusCopiedToClipboard:         "copied to clipboard: %d bytes",
	StatusClipboardFailed:           "clipboard: %s",
	StatusTagTaxonomyAddFailed:      "add tag to taxonomy failed: %s",
	StatusTagTaxonomyAdded:          "added taxonomy tag %q to %s",
	StatusTagTaxonomyDeleteFailed:   "delete tag from taxonomy failed: %s",
	StatusTagTaxonomyDeleted:        "deleted taxonomy tag %q from %s",
	StatusTagTaxonomyListFailed:     "list taxonomy tags failed: %s",
	StatusTagPatentAddFailed:        "assign tag to patent failed: %s",
	StatusTagPatentAdded:            "assigned tag %q to patent %s",
	StatusTagPatentDeleteFailed:     "remove tag from patent failed: %s",
	StatusTagPatentListFailed:       "list patent tags failed: %s",

	StatusHistoryEmpty:             "history is empty",
	StatusHistoryAtEnd:             "reached the end of history",
	StatusHistoryPatentUnavailable: "patent %s is no longer available in the database",

	StatusClassificationLookupFailed:  "classification lookup failed: %s",
	StatusClassificationLookupSuccess: "crawled classification %s: %s",
	StatusClassificationListFailed:    "list classifications failed: %s",
	StatusClassificationDeleteFailed:  "delete classification failed: %s",
	StatusClassificationDeleted:       "deleted classification %s",

	HintCommands:        "commands",
	HintCommand:         "command",
	HintDetail:          "detail",
	HintCitations:       "citations",
	HintCitedBy:         "cited by",
	HintParents:         "parents",
	HintChildren:        "children",
	HintFamily:          "family graph",
	HintIDS:             "IDS",
	HintProjects:        "projects",
	HintProjectActions:  "project actions",
	HintBack:            "back",
	HintNewProject:      "new project",
	HintSelectProject:   "select project",
	HintSelect:          "select",
	HintClearActive:     "clear active",
	HintExportIDS:       "export IDS",
	HintExportIDSPDF:    "export IDS PDF",
	HintIDSHeader:       "IDS header",
	HintNotes:           "all notes",
	HintExportNotes:     "export notes",
	HintCopy:            "copy",
	HintCopyAll:         "copy all",
	HintStage:           "stage",
	HintFind:            "find",
	HintCollapse:        "collapse matches",
	HintQuickList:       "match list",
	HintFullTextSearch:  "search text",
	HintNoteAdd:         "add to notes",
	HintNoteOpen:        "open notes",
	HintFullText:        "full text",
	HintCrawl:           "crawl family",
	HintLookup:          "lookup patent",
	HintClassifications: "classifications",
	HintBrowse:          "open browser",
	HintJump:            "jump",
	HintHelp:            "help",
	HintQuit:            "quit",
	HintMove:            "move",
	HintSlashCommands:   "/ commands",
	HintHistory:         "history",
	HintOAOpen:          "open",
	HintOAAdd:           "add OA",
	HintOAAssign:        "assign OA",
	HintOAResponse:      "respond",
	HintDocuments:       "documents",
	HintComms:           "communications",
	HintNotesEditor:     "notes",
	SplashCreateHint:    "Create one with %s.",
	SplashCreateKeyHint: "Create one with %s or %s.",

	OverlayHelpTitle:       "Help — key bindings",
	OverlayCommandsTitle:   "Commands",
	OverlayCommandTitle:    "Command",
	PromptFilterHint:       "Filter commands",
	PromptDirectHint:       "Type a dot command",
	PromptNoMatch:          "no matching commands",
	PromptRunHint:          "enter runs the selected command · esc closes",
	HelpSectionGlobal:      "Global",
	HelpSectionCatalog:     "Catalog",
	HelpSectionDetail:      "Detail",
	HelpSectionCitations:   "Citations",
	HelpSectionFamily:      "Family Graph",
	HelpSectionIDS:         "IDS",
	HelpSectionProjects:    "Projects",
	HelpSectionOverlay:     "Overlay",
	HelpSectionAvailable:   "Available keys",
	NewProjectTitle:        "New project",
	NewProjectCaption:      "Enter a name for the new project.",
	AddPatentTitle:         "Add patent",
	AddPatentCaption:       "Enter one patent number, or several separated by spaces.",
	FullTextSearchTitle:    "Search full text",
	FullTextSearchCaption:  "Enter a term to search the full text of the selected patents.",
	EditIDSKindTitle:       "IDS kind code",
	EditIDSKindCaption:     "Enter the patent kind code, such as B2 or A1.",
	EditIDSCountryTitle:    "IDS country code",
	EditIDSCountryCaption:  "Enter the patent country code, such as US, EP, or WO.",
	EditIDSPassagesTitle:   "IDS relevant passages",
	EditIDSPassagesCaption: "Enter the cited passages, or leave blank when citing the full document.",
	EditIDSNotesTitle:      "IDS notes",
	EditIDSNotesCaption:    "Enter any IDS note for this patent.",
	EditPatentNoteTitle:    "Patent notes",
	EditPatentNoteCaption:  "Edit the project-scoped markdown note for this patent.",
	EditGeminiKeyTitle:     "Gemini API Key",
	EditGeminiKeyCaption:   "Enter your Google Gemini Developer API Key (or path starting with file:)",
	EditGeminiModelTitle:   "Gemini Model",
	EditGeminiModelCaption: "Enter the Gemini model name (e.g. gemini-2.5-flash or gemini-2.5-pro)",
	EditOllamaHostTitle:    "Ollama Server Host",
	EditOllamaHostCaption:  "Enter the local Ollama server address (e.g. http://localhost:11434)",
	EditOllamaModelTitle:   "Ollama Model",
	EditOllamaModelCaption: "Enter the Ollama model name (e.g. mistral or llama3.1)",
	EditOpenAIKeyTitle:     "OpenAI API Key",
	EditOpenAIKeyCaption:   "Enter your OpenAI API Key (or path starting with file:)",
	EditOpenAIModelTitle:   "OpenAI Model",
	EditOpenAIModelCaption: "Enter the OpenAI model name (e.g. gpt-4o-mini or gpt-4o)",
	EditUSPTOKeyTitle:      "USPTO API Key",
	EditUSPTOKeyCaption:    "Enter your USPTO Open Data Portal API Key (or path starting with file:)",
	TextInputHint:          "enter confirms · esc cancels",
}

// English returns the shipped en catalog: every command's title and help plus
// every named string.
func English() *Catalog {
	entries := make(map[Key]string, len(englishNamed)+2*len(cmdStrings))
	maps.Copy(entries, englishNamed)
	for id, pair := range cmdStrings {
		entries[CmdTitle(id)] = pair[0]
		entries[CmdHelp(id)] = pair[1]
	}
	return New("en", entries)
}
