# PatentMine: Patent Renewals & Maintenance-Fee Tracking

This guide covers tracking **which patents to watch for renewal / maintenance-fee
payments** and how reminders are delivered. It is the renewals-focused companion
to [`13_TUI_OFFICE_ACTION.md`](./13_TUI_OFFICE_ACTION.md) (the prosecution-matter
workspace) and shares the unified **deadline** model and the pluggable reminder
engine documented there.

> [!WARNING]
> PatentMine is a **docketing assistant, not a docketing system of record** —
> verify every date against the USPTO, EPO, or the relevant national office.
> This is not legal advice. See [§6 TODO](#6-todo) for remaining polish.

---

## The two clocks (simple)

A patent has **two independent calendars**. Mixing them is how people miss fees
or invent US dates on an EP file.

| Clock | Question | Start date | What we store |
|---|---|---|---|
| **Expiration / term** | When does the right die? | Often an *earlier* filing (CON/CIP/DIV), not this grant | `record.expiration_date` + deadline `context` |
| **Pay / keep-alive** | When is the next fee due? | US: *this* grant. EP/DE/FR/GB: *this* filing, month-end | `deadline` rows (`maintenance_fee` or `annuity`) |

```mermaid
flowchart TD
  P["Patent in the DB"] --> Q{"Country?"}

  Q -->|US granted utility| US["Pay clock: grant + 3.5 / 7.5 / 11.5 yr<br/>Term: earliest CON/CIP/DIV filing + 20 yr<br/>+ PTA + PTE, cap by terminal disclaimer<br/>Provisionals do not start the term"]
  Q -->|EP pending| EPO["Pay clock: filing, year 3…20<br/>Due last day of filing-anniversary month"]
  Q -->|EP granted| VAL{"Country validated?<br/>DE / FR / GB only"}
  VAL -->|yes| NAT["EPO leftover years 3…grantYear-1<br/>+ national years from max firstYear, grantYear+1"]
  VAL -->|no / potential| SKIP["Status only — not payable"]
  Q -->|standalone DE / FR / GB| NAT2["That office calendar from this filing<br/>GB: grant required, first year 5"]

  US --> D["deadline + context.explanation"]
  EPO --> D
  NAT --> D
  NAT2 --> D
  SKIP --> V["patent_validation row only"]
```

**Pay origin (due date)**

- US maintenance → **this patent’s grant date**.
- EPO / DE / FR / GB annuity → **this patent’s application/filing date**, due on
  the last day of that month. Year *N* is the *(N−1)th* anniversary.
- After EP grant, EPO stops in the grant year. National fees start the year
  after. `potential` is never payable.

**Term origin (expiration)**

- Utility/plant → 20 years from **earliest non-provisional** parent filing
  (`CON` / `CIP` / `DIV`). Walk skips provisionals (`60`/`61`/`62`, `PROV`).
- Design → 15 years from **grant**.
- Then add PTA + PTE days; if a terminal disclaimer is earlier, that wins.
- EP/national term is still “filing + 20” unless a computed USPTO date exists
  on a family US member.

The server writes that story on every deadline as `context.explanation`
(and JSON `due_basis` / `parentage` / `origin_patent`). The TUI only displays it.

Full US term math: [`09_EXPIRATION_DATE.md`](./09_EXPIRATION_DATE.md).

---

## 1. What exists today (from the deadlines slice)

- **`deadline` table** — one row per tracked due date. Columns include `kind`
  (`oa_response` / `maintenance_fee` / `annuity` / `custom`), `patent_number`,
  `country` / `authority` / `annuity_year` (EP/national identity), `project_id`
  (optional grouping), `window_opens`, `due_date`, `grace_ends`, `status`
  (`pending` / `done` / `dismissed`).
- **`domain.USMaintenanceDeadlines(patentNumber, grantDate)`** — derives the
  three U.S. utility-patent maintenance windows from the grant date: **3.5 / 7.5 /
  11.5 years**, each with the **6-month pay window before** (`window_opens`) and
  the **6-month surcharge grace after** (`grace_ends`).
- **`:renewal.track [patent-number] [large|small|micro]`** → `engine.TrackRenewals`
  branches by jurisdiction:
  - **US** — three `maintenance_fee` deadlines from the grant date (3.5 / 7.5 /
    11.5 yr).
  - **EP** — `annuity` rows from the **filing** date: EPO years 3…N while
    pending; after grant, leftover unpaid EPO years plus national years for
    **validated** DE / FR / GB countries only.
  - **Standalone DE / FR / GB** — that office's annual calendar.
  Re-running upserts by stable id (`annuity:{number}:{authority}:{year}`) and
  preserves already `done` / `dismissed` rows.
- **`:deadline.show`** — the cross-matter docket: every pending deadline
  (OA responses + US maintenance + EP/national annuities), soonest due first,
  overdue/due-soon cues, country column on annuity rows; the selected row shows
  the **server-built origin sentence** (due basis + expiration + CIP/DIV parent).
  `p` marks done, `x` dismisses. Same payload is `GET /deadlines` and
  `patentmine deadlines --json`.
- **Reminders** — the pluggable `internal/remind` `Notifier` sends an **SMTP email
  digest** at **2 months / 15 days / 7 days** before due (+ overdue), deduped via
  `reminder_log`, on a daily loop. Opt-in via `PATENTMINE_REMINDER_EMAIL_*`; the
  in-app docket always works.

**So today, "the set of patents tracked for renewal" = patents with
`patent_renewal.is_tracked` and pending `maintenance_fee` / `annuity` deadline
rows.** Tracking is per-patent. Remaining polish is in [§6](#6-todo).

---

## 2. The question: how do we designate which patents to track?

A practitioner does **not** pay maintenance on every patent in the database — only
on the issued patents they (or their client) own and choose to keep alive. So we
need an explicit, curated "tracked for renewal" set. Three ways to model it:

### Approach A — A dedicated "Renewals" project (the patents are its members)

Create a special project; add the patents-to-track as members; renewal tracking
applies to that project's membership.

**Pros**
- Reuses the existing **project + membership** machinery and the projects pane.
- A project is already a curated set of patents, so "the tracked set" is just "its
  members."
- Easy to scope `:deadline.show` to one project.

**Cons**
- **Conflates two meanings of "project."** A project today is a *body of work* —
  typically one filing for which an IDS is generated. A maintenance watchlist is a
  different thing (a portfolio of *granted* patents you are paying fees on).
- A patent can belong to **several projects, or none** — but its maintenance
  obligation is singular and intrinsic. Which project "owns" the renewal?
- Forces the portfolio user to create an artificial project; forces the
  prosecution user to mix issued-patent fee-watching into a prosecution matter.
- "Track only *some* members" then needs a per-member flag anyway — so the project
  is not actually the unit of tracking.

### Approach B — Per-patent tracking (the patent/grant is the unit)

A patent is tracked iff it has pending `maintenance_fee` deadlines.
`:renewal.track` creates them (tracks); an untrack action removes/dismisses them.
**This is what is built today.**

**Pros**
- **Matches reality**: maintenance is a property of the *granted patent* (its
  grant date), independent of any project.
- The `deadline` rows already key on `patent_number`; the tracked set falls out
  for free.
- Works for a pure **portfolio** user with no prosecution projects at all.

**Cons**
- No grouping/organization (by client, by matter) unless added.
- "Which patents am I tracking?" needs a dedicated list view (derivable from the
  deadline rows, but not yet surfaced as a watchlist).

### Approach C — Per-patent tracking + *optional* project tag (recommended)

Tracking is per-patent (Approach B is the primitive). When you track from within a
project, the deadline rows are **tagged** with that `project_id` for grouping and
filtering — but a project is **never required**, and a patent can be tracked
standalone. `:deadline.show` is global by default and filterable by the active
project.

**Pros**
- Best of both: the correct per-patent primitive **plus** the optional
  client/matter lens you asked for.
- Directly supports **"a specific project, and only some of its patents"**: inside
  a project you selectively `:renewal.track` the members you want; the deadline
  rows carry the project tag; the rest are untracked.
- No overloading of "project"; reuses the existing `deadline.project_id` column
  (already present, currently unused for renewals).
- Degrades gracefully to pure portfolio tracking (no project tag).

**Cons**
- A little more logic: optional project tagging, a project-filtered docket view, an
  explicit untrack, and a "tracked patents" list.

---

## 3. Recommendation / Design Alignments

**Adopt Approach C** for the database backend, tracking renewals **per-patent** via a dedicated `patent_renewal` configuration table, with optional project tagging via the `deadline` table.

For the TUI layer and reminders, we aligned on the following choices:
- **TUI Column representation (Option 1.2)**: Instead of a text column, we prefix the `NUMBER` column in the patent catalog table with a visual indicator dot (e.g., green dot if tracked, yellow if payment window open/grace, grey if untracked).
- **Global docketing integration (Option 3.2)**: Integrate a tab/toggle inside the global `:deadline.show` view (the main docketing board) that filters the view to show only upcoming renewals.
- **Entity Size assignment**: We assign `large`/`small`/`micro` on a per-renewal basis. This should only be done when validation is sent. Reminders (emails and other notifications) will include the estimated entity size tier.
- **Enabling/Disabling Review Workflow**: An explicit flag/tag can be added to patents to enable or disable the human review workflow state for a given patent or group of patents.

---

## 4. Data model

The implemented schema (version **19**) includes:

### `patent_renewal` table
- `patent_number` TEXT PRIMARY KEY REFERENCES record (number) ON DELETE CASCADE
- `entity_size` TEXT NOT NULL DEFAULT 'large' -- large, small, micro (US)
- `is_tracked` INTEGER NOT NULL DEFAULT 1 -- 1 = active, 0 = disabled/untracked
- `created_at` TEXT NOT NULL DEFAULT ''
- `updated_at` TEXT NOT NULL DEFAULT ''

### `deadline` table
- `id`, `kind` (`maintenance_fee` / `annuity` / `oa_response` / `custom`)
- `patent_number`, `project_id`, `title`
- `country`, `authority`, `annuity_year` — identity for EP/national annuities
  (empty for US maintenance). Stable id is `annuity:{number}:{authority}:{year}`.
- `window_opens`, `due_date`, `grace_ends`
- `status` (`pending` / `done` / `dismissed`), `created_at`, `updated_at`

### `patent_validation` table (schema v18)
- `(patent_number, country)` PRIMARY KEY — EP post-grant country-phase state
  (`potential` / `validated` / `lapsed` / `unknown`)

### `renewal_legal_event` table (schema v18)
- raw EPO OPS / INPADOC events from which validation rows are derived

### `reminder_log` table (existing)
- `subject` (deadline ID), `threshold_days`, `channel`, `sent_at`

---

## 5. Workflow (target)

```mermaid
flowchart TD
    A["Patent in the DB"] -->|":renewal.track <num>"| B["US: 3 maintenance_fee windows\nEP: EPO + validated DE/FR/GB annuities\nDE/FR/GB national: that calendar"]
    B --> C[":deadline.show — global docket\n(tab/filter to show only renewals)"]
    B --> D["Daily reminder loop → email digest\n(remind estimated entity size)"]
    C -->|"p paid / x dismiss"| E["Deadline done/dismissed\n(stops reminding)"]
    A -->|":renewal.untrack <num>"| F["Remove the patent's maintenance deadlines / set is_tracked = 0"]
```

- **TUI Grid Display**: Prepend visual indicators to the `NUMBER` cell.
- **Reminders**: Hydrate the email/SMS notifications with the estimated entity size tier assigned to the renewal.

---

## 6. TODO

Tracking primitive + database schema (Option C):
- [x] **Database Migration & Table**: Implement `patent_renewal` table and schema version 9.
- [x] **Domain Hydration**: Update `domain.Patent` and `domain.PatentRow` to expose renewal configuration.
- [x] **Store/Repository**: Implement `SavePatentRenewal` and `PatentRenewal` in Go store layer and wrappers in cache.

TUI integration:
- [x] **Prefix NUMBER column with indicator dot (Option 1.2)**: Update catalog view row rendering to draw green/yellow/grey dots depending on renewal tracking and window status.
- [x] **Tab on Deadlines view (Option 3.2)**: Modify deadlines view tabs to support filtering to renewals.
- [x] **Toggle tag/flag for renewal tracking**: Enable/disable renewal tracking via `:renewal.track` and `:renewal.untrack`.
- [x] **Per-renewal Entity Size**: Update the tracking command/RPC/DB and engine to assign entity size (large/small/micro) per renewal and include the size tier in reminders.

Correctness / coverage:

- [ ] **Granted-utility guard** — only utility patents accrue U.S. maintenance
  fees; skip design (D), plant (PP), reissue nuances, and any non-granted record,
  with a clear message.
- [ ] **Window-open reminder** — also remind when the 6-month pay window *opens*
  (not only the N-days-before-due thresholds), since paying early avoids surcharge.
- [ ] **Entity size & fee amounts** — capture large/small/micro and surface the
  *current* USPTO fee amount (link to the live fee schedule rather than encode
  dollar values, which change and would go stale).
- [ ] **Paid provenance** — when marking a fee paid, record the date (and
  optionally a receipt/confirmation) rather than only flipping status to `done`.

Beyond U.S.:

- [x] **EP + DE/FR/GB annuities** — jurisdiction registry in
  `internal/domain/annuity.go`; `:renewal.track` on EP/DE/FR/GB; validations
  overlay; national rows only for `validated` DE/FR/GB. See [§8](#8-ep--national-validation-setup).
- [ ] **Other EPC states** — add NL, IT, ES, … to the same registry (dates +
  official fee URL). Do not invent a second model.
- [ ] **Unitary Patent** — `EP-UP` as a later authority (DE/FR participate; UK
  does not). Not a flag on DE/FR validation rows.
- [ ] **National-register fetchers** — INPI / UKIPO / DPMA live status. Manual
  `:renewal.validation.set` remains the source of truth.
- [ ] **Validation file load** — `:renewal.validation.load` for a portfolio list
  of `EP… DE validated` rows (same idea as `:add.file`).

Operational:

- [ ] **Auto-track on grant** (optional) — when a patent is added as / becomes
  granted, offer to start tracking its renewals.
- [ ] **Reminder cadence config** — the thresholds (60/15/7) and the daily-loop
  interval are engine defaults; expose them in config.
- [x] **Tests** — US track/untrack; EP pending/granted + DE validation/lapse;
  paid-row survival on re-track; unimplemented country rejected.
- [ ] **Tests still open** — engine project-tagging; the granted-utility guard;
  window-open reminder logic.

---

## 7. Caveats

- **Docketing assistance, not a system of record.** Missing a maintenance fee can
  abandon a patent; do not rely solely on this. Verify every date against the
  USPTO Patent Maintenance Fees system.
- **Computed schedules** — US maintenance (grant-based) and EP / DE / FR / GB
  annuities (filing-anniversary, month-end due). Other countries store
  validation status only until their calendar is added to the registry.
- **Dates, not dollars** — fee amounts depend on entity size / year and the
  current official schedule and are intentionally not encoded. Reminders carry
  the date; look up the live USPTO / EPO / DPMA / INPI / UKIPO fee page.

---

## 8. EP / National Validation Setup

PatentMine now stores EP post-grant country-phase validation rows separately from
the per-patent renewal tracking flag. The secure credential directory is printed
by `patentmine paths` as `CREDENTIALS` / `secrets`; by default it is
`~/.ssh/patentmine`. For a daemon running on a VPS, use the build/deploy secret
layout in [22_BUILD_DEPLOY_SECRETS.md](./22_BUILD_DEPLOY_SECRETS.md): deploy
runtime credentials under `/etc/patentmine/secrets`, keep admin/payment write
keys on the build machine, and let TUI/GUI clients ask the daemon for redacted
credential status.

Recommended `.env` shape:

```dotenv
PATENTMINE_CREDENTIALS_DIR=~/.ssh/patentmine
PATENTMINE_EPO_OPS_CONSUMER_KEY=file:${PATENTMINE_CREDENTIALS_DIR}/epo_ops_consumer_key
PATENTMINE_EPO_OPS_CONSUMER_SECRET=file:${PATENTMINE_CREDENTIALS_DIR}/epo_ops_consumer_secret
```

TUI commands (patent number optional when a catalog/detail row is focused):

- `:renewal.validation.fetch [EP-number]` pulls EPO OPS legal-status data,
  derives country rows (INPADOC codes + English keywords), and opens the
  validations overlay.
- `:renewal.validation.list [number]` opens the country-phase table (`f` fetch,
  `v` validated, `p` potential, `l` lapsed, `u` unknown, `t` track).
- `:renewal.validation.set <number> <country> <potential|validated|lapsed|unknown>`
  records a manual review result. On a **tracked** EP, `validated` DE/FR/GB
  creates that country's pending annuities; `lapsed` / `potential` / `unknown`
  drops that country's pending annuity rows. Paid (`done`) rows are kept.
- `:renewal.track [number]` on an EP then writes payable `annuity` deadlines
  into `:deadline.show`.

The patent **detail** pane has a Validations field. `:deadline.show` shows the
country code on each annuity row. Catalog NUMBER dots already light up for
pending `annuity` as well as US maintenance.

Designated states remain `potential` until legal-status or manual review confirms
validation; they are not treated as payable national obligations.

Annuity calendars (dates only; verify against the office):

| Authority | First year | Due date | Pay window | Grace | Official fees |
|---|---|---|---|---|---|
| EPO (pending EP) | 3 | last day of filing-anniversary month | 3 months before | 6 months | https://www.epo.org/en/applying/fees |
| DE (DPMA) | 3; after EP grant, year after grant | same month-end rule | 12 months before | 6 months | https://www.dpma.de/english/services/fees/patents/index.html |
| FR (INPI) | 2; after EP grant, year after grant | same | 12 months before | 6 months | https://www.inpi.fr/ |
| GB (UKIPO) | 5; grant required; after EP grant, year after grant | same | 3 months before | 6 months | https://www.gov.uk/renew-patent |

Grant year uses `record.grant_date` (not the exact Bulletin publication day).
Feb 29 filings follow Go `AddDate` then month-end — treat as assistance, not
authoritative.

REST (same proto as the TUI):

- `GET /patents/{number}/validations`
- `POST /patents/{number}/validations/fetch`
- `PUT /patents/{number}/validations` body `{country, status}`
- `POST /patents/{number}/renewals/track` optional body `{entity_size}`
- `POST /patents/{number}/renewals/untrack`
- `GET /deadlines`

Related: [`13_TUI_OFFICE_ACTION.md`](./13_TUI_OFFICE_ACTION.md) (deadline model +
reminder engine), [`09_EXPIRATION_DATE.md`](./09_EXPIRATION_DATE.md) (the term/expiration
math that also keys off the grant date).
