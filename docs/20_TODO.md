# TODO

Deferred / backlog items. Newest on top.

## EPO / national renewals (EP + DE / FR / GB)

**Done (schema v18 + v19):** country-phase `patent_validation` + raw
`renewal_legal_event`; `deadline.country` / `authority` / `annuity_year`;
jurisdiction registry in `internal/domain/annuity.go` (EPO, DPMA, INPI, UKIPO);
`:renewal.track` branches US vs EP vs standalone DE/FR/GB; validations overlay
(`:renewal.validation.list` / `.fetch`); detail Validations field; REST
`/patents/{number}/validations` and `/renewals/track`; re-track preserves paid
annuity rows; `potential` is never payable. Operator docs:
[`14_TUI_RENEWALS.md`](./14_TUI_RENEWALS.md), [`00_HOW_TO_TUI.md`](./00_HOW_TO_TUI.md).

**Done (origin on deadlines):** each deadline/expiration result now carries
server-built `context`: due-date basis (grant vs filing), expiration, and
CON/CIP/DIV parentage chain + human `explanation`. CLI: `patentmine deadlines
--json`, `patentmine expiration-date --json`. TUI only displays that payload.

**Still pending:**
- Other EPC states (NL, IT, ES, …) — add a row to the jurisdiction registry.
- Unitary Patent (`EP-UP` authority; UK is out).
- National-register fetchers (INPI / UKIPO / DPMA). Manual set stays the
  confirmation path.
- `:renewal.validation.load` file import of country states.
- Official fee *amounts* (link-only today; do not encode euro/pound tables).
- Auto-pay. Keep assisted/manual payment (see
  [`22_BUILD_DEPLOY_SECRETS.md`](./22_BUILD_DEPLOY_SECRETS.md)).
- US granted-utility guard, window-open reminder, paid-receipt provenance
  (listed under [`14_TUI_RENEWALS.md` §6](./14_TUI_RENEWALS.md#6-todo)).

## Assignee / assignment history

**Done (foundation, schema v6 + later wiring):** `assignee_history` table keyed
by `record.id`; `domain.NormalizeAssignee` + history/group/rollup types;
`RebuildAssigneeHistory` (at-grant owner + recorded chain, `is_latest` =
current owner(s)); engine `AssigneeHistory`, `ProjectAssignees`,
`FetchUSPTOAssignmentsBatch` (skip-expired); proto + RPC + REST for those three;
TUI `:open.assignees` / `:open.assignees.project` / assignee timeline overlay;
`:fetch.uspto.assignments.project` batch. See
[`10_TUI_ASSIGNEE_FLOW.md`](./10_TUI_ASSIGNEE_FLOW.md).

**Still pending** (see `TODO(assignee-search)` in
`internal/engine/engine_uspto.go` and `TODO(assignee-commands)` in
`internal/command/catalog_patent.go`):
- Engine/crawl: `SearchAssigneeAssignments` / `SearchUSPTOAssignmentsByAssignee`
  (ODP `assigneeBag.name` query) → `:find.assignee` and `GET /assignees/search`.
- TUI: `:export.assignees [path]`, `:fetch.uspto.assignments.file <path>`.
- `TODO(assignee-atgrant)`: take joint at-grant owners from `uspto_grant_party`
  (role=assignee) instead of only `record.assignee`.
- `TODO(assignee-backfill)`: one-time backfill of `assignee_history` from existing
  `uspto_assignment` rows so old corpora populate without a re-fetch.
- **Manual assignee aliases.** Dedup is on the auto `assignee_norm` key only.
  Add an `assignee_alias` mapping so variants like `Apple Inc` /
  `Apple Computer, Inc.` can be merged. Revisit only if real reports show too
  much splitting.
