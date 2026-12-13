# Multi-Tenant Secrets, Signing, Key Rotation, and Isolation Architecture

> **Status:** Design document. Today PatentMine runs controller-only (`ctl`) on a single workstation with local SQLite and `~/.ssh/patentmine/ctl/keyring.json`. Remote VPS forwarding, multi-tenant placement, PostgreSQL, and Keycloak are planned phases defined below so current `ctl` work does not require a rewrite later.

---

## Contents

1. [Goals & Non-Goals](#1-goals--non-goals)
2. [Topology: Tenant, Host, and Placement](#2-topology-tenant-host-and-placement)
3. [Program Isolation](#3-program-isolation)
4. [Information & Tenant Isolation](#4-information--tenant-isolation)
5. [Secrets Architecture & Scoping](#5-secrets-architecture--scoping)
6. [Key Rotation & Revocation](#6-key-rotation--revocation)
7. [Content Management, RBAC & Signatures](#7-content-management-rbac--signatures)
8. [Phased Rollout](#8-phased-rollout)

---

## 1. Goals & Non-Goals

### Goals
- Support **multiple tenants** without cross-tenant data, credential, or config leakage.
- Support **multiple VPS hosts**, including optional **dedicated DB** and **dedicated Keycloak** servers.
- Enforce **least privilege** for both programs (OS users, split binaries, systemd sandboxing) and secrets (each host receives only the credentials its services need).
- Support **safe key rotation** (zero-downtime where supported, audit history, expiry reminders, and clean revocation).
- Keep **authored**, **generated**, and **runtime** state strictly separated.

### Non-Goals (for Phase 1 / `ctl`-only)
- Pushing secrets or releases to a VPS yet.
- Replacing SQLite on single-workstation local dev.
- Building custom PKI/X.509 or a custom RBAC crypto protocol.

---

## 2. Topology: Tenant, Host, and Placement

Never hardcode `1 tenant = 1 VPS = 1 DB`. Model three independent axes:

- **Tenant (`<t>`)**: Logical customer/organization boundary. Owns its data, Keycloak realm (or isolated group), config overrides, and tenant-scoped secrets.
- **Host (`<h>`)**: A physical or virtual server assigned one or more **host roles**:
  - `ctl` — operator workstation (builds binaries, holds master/signing keys, compiles bundles). Never public.
  - `app` — runs `patentmine serve` and `patentmine api` behind a reverse proxy.
  - `db` — runs PostgreSQL (can initially be co-located on `app`, later moved to a dedicated server).
  - `keycloak` — runs Keycloak IdP (can initially be co-located, later moved to a dedicated server).
  - `proxy` — runs Caddy / TLS termination (typically co-located on `app` or edge).
- **Placement**: Maps each tenant to the hosts serving it (`app_hosts[]`, `db_host`, `keycloak_host`, `keycloak_realm`).

```mermaid
flowchart LR
    subgraph CTL["ctl (Operator Mac — never public)"]
        K["Controller Keyrings<br/>platform + tenants"]
        S["Ed25519 Signing Key<br/>(or TUF root)"]
        B["Compiler / Builder<br/>per-(host,service) bundles"]
    end

    subgraph APP1["VPS: app-1 (app + proxy)"]
        A1["patentmine-vps<br/>(tenant A, B)"]
        S1["/etc/patentmine/bundles/app"]
    end

    subgraph APP2["VPS: app-2 (app + proxy)"]
        A2["patentmine-vps<br/>(tenant C)"]
        S2["/etc/patentmine/bundles/app"]
    end

    subgraph DB["Server: db-1 (db)"]
        PG["PostgreSQL<br/>db_tenant_a / db_tenant_b / db_tenant_c"]
    end

    subgraph KC["Server: kc-1 (keycloak)"]
        KCS["Keycloak<br/>realm-a / realm-b / realm-c"]
    end

    K --> B
    S --> B
    B -. "signed push (future)" .-> S1
    B -. "signed push (future)" .-> S2
    A1 --> PG
    A2 --> PG
    A1 --> KCS
    A2 --> KCS
```

Moving `db` or `keycloak` onto separate servers only changes **placement config** and which host receives which bundle — application code does not change.

---

## 3. Program Isolation

### 3.1 Split Binaries by Host Role
Do not ship controller/admin tooling onto production servers.

| Binary | Runs on | Capabilities |
|---|---|---|
| `patentmine-ctl` (today: `patentmine` on `ctl`) | `ctl` only | Keyring management, bundle compilation, signing, migrations/deploy orchestration, local dev. |
| `patentmine-vps` (future slim runtime binary) | `app` VPS | `serve`, `api`, `tui`, signature verification, health/metrics. **No** key generation, **no** signing private keys, **no** build toolchain. |

### 3.2 OS & Process Isolation on Servers
- **Dedicated unprivileged OS users** per service (`patentmine`, `postgres`, `keycloak`, `caddy`). None has `sudo` or interactive login shells.
- **No build tools on VPS**: Go compiler, git checkout, and `just` stay on `ctl`. VPS runs immutable versioned releases under `/opt/patentmine/releases/<release-id>/` with a `current` symlink flipped only after signature verification.
- **systemd sandboxing** for `patentmine serve` / `patentmine api`:
  - `ProtectSystem=strict`, `ProtectHome=true`, `PrivateTmp=true`, `NoNewPrivileges=true`
  - `ReadWritePaths=/var/lib/patentmine` (only runtime state is writable; release dir and `/etc/patentmine` are read-only)
  - `LoadCredential=` to inject service secrets into a memory-backed `CREDENTIALS_DIRECTORY` readable only by that unit.
- **Thin clients (`tui`, web UI, REST clients)** never read secret files or database files directly — they only talk to `patentmine serve` / `patentmine api`.

---

## 4. Information & Tenant Isolation

### 4.1 Three-Way State Boundary

| Class | Where it lives | Who writes it | Backed up? |
|---|---|---|---|
| **Authored** | Git repo (`defaults/`, `tenants/<t>/authored/`, `templates/`, `deploy/`) | Humans on `ctl` (reviewed via Git) | Git remote |
| **Generated** | Gitignored (`bin/`, `generated/<host>/`) | `ctl` build/compile commands | No (reproducible) |
| **Runtime** | Server storage (`/var/lib/patentmine/`, PostgreSQL, Keycloak DB) | Running services only | Yes (hot backup + encrypted off-site) |

### 4.2 Tenant Isolation Boundaries
- **Database**:
  - Local dev / single-node: SQLite per tenant (`<home>/tenants/<t>/patentmine.db`).
  - Multi-VPS / separate DB server: **PostgreSQL** with **one database (or schema) and one DB role per tenant** (`pm_tenant_<t>`). Even a bug in a SQL query cannot read another tenant's rows when the connection uses a tenant-scoped DB role.
- **Files & Exports**: Partitioned under `/var/lib/patentmine/tenants/<t>/{patents,exports,logs}/` with path-traversal checks enforced in the engine.
- **Authentication**: One **Keycloak realm per tenant** (strongest isolation: separate users, sessions, password policies, and JWKS). Each `app` request validates the JWT against that tenant's realm issuer and binds `(tenant_id, user_id, roles[])` into the request context.
- **Logs & API Responses**: Secrets are never logged, never passed in CLI argv, and never returned by API/RPC endpoints (only redacted status: `present`/`missing`/`expired` + 8-char SHA-256 `key_id`).

---

## 5. Secrets Architecture & Scoping

### 5.1 Controller Keyring Layout (`ctl` only)
Stored under `~/.ssh/patentmine/ctl/` (`0700` dirs, `0600` files), never committed to git and never synced directly to any server:

```text
~/.ssh/patentmine/
  ctl/
    platform/
      keyring.json               # platform-scoped secrets
    tenants/
      <tenant>/
        keyring.json             # tenant-scoped secrets
    keyring-history/
      <scope>-<timestamp>.json   # automatic pre-write snapshot
      changes.jsonl              # redacted audit log (never values)
  generated/                     # gitignored; compiled per-host bundles (future)
    <host>/
      <service>.bundle.json
      <service>.bundle.sig
```

### 5.2 Secret Registry Dimensions
Every credential must be registered in code with four properties:

| Property | Values | Purpose |
|---|---|---|
| `scope` | `platform` \| `tenant` | Determines which keyring file holds it. |
| `target` | `ctl-only` \| `app` \| `db` \| `keycloak` \| `proxy` | Determines which host/service bundle receives it. `ctl-only` is **never** shipped. |
| `rotation` | `overlap` \| `replace` | Whether two versions (`primary` + `active`) can coexist during rotation. |
| `lifetime` | `90d` \| `1y` \| `never` | Default expiry policy for reminders. |

### 5.3 Example Secret Classification

| Entry | Scope | Target | Rotation | Notes |
|---|---|---|---|---|
| `signing.ctl.ed25519` | `platform` | `ctl-only` | `overlap` | Signs releases/configs/bundles; private key never leaves `ctl`. |
| `backup.b2.master_key` | `platform` | `ctl-only` | `replace` | Used only on `ctl` to mint scoped tenant B2 keys. |
| `db.superuser.password` | `platform` | `db` | `overlap` | Never sent to `app` VPSes. |
| `keycloak.admin.password` | `platform` | `keycloak` | `replace` | Never sent to `app` VPSes. |
| `keycloak.db.password` | `platform` | `keycloak` | `overlap` | Keycloak → DB connection only. |
| `db.app.password` | `tenant` | `app`, `db` | `overlap` | Scoped to tenant's DB/schema only. |
| `keycloak.client.secret` | `tenant` | `app`, `keycloak` | `overlap` | OIDC confidential client for tenant's realm. |
| `uspto.odp.api_key` | `tenant` | `app` | `replace` | External provider key. |
| `epo.ops.consumer_key` / `secret` | `tenant` | `app` | `replace` | External provider OAuth pair. |
| `ai.gemini.api_key` / `ai.openai.api_key` | `tenant` | `app` | `replace` | External AI provider key. |
| `reminder.smtp.password` | `tenant` | `app` | `replace` | Outgoing mail credential. |
| `backup.b2.key_id` / `secret` | `tenant` | `app` or `db` | `replace` | Bucket-restricted backup key. |

### 5.4 Operator Safety Rules
- **Preview by default**: all write/copy/push commands describe their changes and exit `0` unless `--confirm-value <expected>` matches the exact target (`<scope>:<entry>` or `<host>`).
- **`--dry-run` outranks `--confirm-value`**; **`--force` is refused**.
- **No secrets in argv or stdout**: input via hidden TTY prompt (twice) or stdin; output via clipboard with 45s hash-checked auto-clear (`--show-secrets` only on explicit request).
- **Integrity on load**: every entry stores `key_id = sha256(value)[:8]` and is verified on load to detect file corruption or manual edits.

---

## 6. Key Rotation & Revocation

### 6.1 Version States
Each keyring entry tracks versions with three states:
- `primary` — used for all new outbound requests / new signatures (at most 1 per entry).
- `active` — accepted for inbound verification / grace-period connections during overlap rotation.
- `retired` — no longer compiled into host bundles; retained only in `ctl` history for auditability.

### 6.2 Rotation Playbooks

#### A. Overlap Rotation (zero-downtime: DB passwords, API tokens, Keycloak client secrets, signing keys)
1. **Mint / Add**: Generate new secret on `ctl` as `primary`, demoting old `primary` → `active`.
2. **Distribute**: Compile and push updated bundles to target hosts (`db`/`keycloak` accept both `primary` and `active`; `app` switches to `primary` on reload/SIGHUP).
3. **Verify**: Run health checks across all target hosts confirming traffic uses the new `key_id`.
4. **Retire**: Mark old `active` → `retired` on `ctl`, re-compile, push, and prune old credential from target services.

#### B. Replace Rotation (single-slot external keys: USPTO, EPO, Gemini, OpenAI, SMTP)
1. Issue replacement key at the external provider.
2. Record it on `ctl` (`ctl-secrets-keyring-set --expires <date|span|never>`): old `primary` → `retired`, new value → `primary`.
3. Push updated `app` bundle and reload `patentmine serve`; run `check-connectivity`.
4. Revoke old key at the external provider.

#### C. Emergency Compromise / Revocation
1. Immediately revoke at the provider (for external keys) or push a bundle with the compromised version marked `retired` (for internal/DB/signing keys).
2. Check `changes.jsonl` and `keyring-history/` to confirm which hosts/tenants held that `key_id`.
3. For a compromised **`ctl` signing key**: execute the out-of-band root/signing key rotation procedure (install new public key on all hosts over root SSH, remove old public key, re-sign active manifests).

### 6.3 Expiry & Reminders
- Every recorded key has an explicit `expires` field (`YYYY-MM-DD` or `never`; empty triggers a warning).
- `ctl-secrets-keyring-reminders` flags keys that are expired, expiring within `[60, 30, 7]` days, or undated.

---

## 7. Content Management, RBAC & Signatures

Keep the three layers cleanly separated — use the right mechanism for each instead of one overloaded custom protocol:

| Layer | Examples | Authority & RBAC | Integrity / Signing |
|---|---|---|---|
| **1. Authored repo content** | Code, drafting templates, fee rules, `Caddyfile`, tenant configs | Git teams + `CODEOWNERS` + branch protection (1 or 2 required reviewers) | SSH-signed Git commits (supports YubiKey / macOS Secure Enclave). |
| **2. Live application content** | Projects, patent records, drafts, notes, IDS packages | **Keycloak** (identity + roles per tenant realm: `admin`, `attorney`, `paralegal`, `readonly`) enforced in `patentmine serve` engine | Engine audit log in DB; optional detached Ed25519 `.sig` on finalized legal exports (e.g., IDS PDF bundles). |
| **3. Machine-to-machine deploys (`ctl` → servers)** | Compiled binaries, config bundles, compiled secret bundles | `ctl` deploy key (single-operator) **or** **TUF (`go-tuf`)** when multiple independent operators/roles must sign offline bundles | Ed25519 signature over deterministic SHA-256 `manifest.json` + **replay protection** (short timestamp window + persisted used-signature/monotonic-version table on each host). |

### Why Replay Protection Is Mandatory on Layer 3
A bare Ed25519 signature never expires. Every server-side verifier must enforce:
1. **Valid signature** against pinned public key(s).
2. **Freshness / Monotonicity**: reject payloads outside the replay window (e.g., `5m` + `1m` clock skew) or with a manifest version `<=` the last applied version.
3. **Replay record**: record applied signature hashes in host state so a captured push cannot be replayed.
4. **Content hash match**: verify every file in `manifest.json` matches its SHA-256 before moving it into place.

---

## 8. Phased Rollout

| Phase | Scope | What changes |
|---|---|---|
| **Phase 1 (Current — `ctl` only)** | Single workstation, local SQLite | `just` task runner, `ctl` keyring (`internal/keyring`), hidden input + clipboard auto-clear, expiry reminders, redacted audit history. **Next small step:** add `scope` (`platform` / `tenant`) and `target` (`ctl-only` / `app` / `db` / `keycloak`) to the keyring registry. |
| **Phase 2 (Single VPS)** | `ctl` → 1 VPS (`app` + `proxy` + local DB) | Split `patentmine-vps` binary, add Ed25519 manifest signing + replay protection, `prepare-to-ship` bundle compiler, systemd `LoadCredential=` units. |
| **Phase 3 (Multi-Tenant + Split DB/Keycloak)** | Multiple tenants, multiple `app` VPSes, dedicated `db` & `keycloak` servers | Placement config, PostgreSQL `internal/store` backend (per-tenant DB/role), Keycloak realm-per-tenant OIDC/JWT middleware + engine RBAC, overlap rotation automation. |
| **Phase 4 (Multi-Operator Signing, if needed)** | Multiple humans signing production deploys independently | Adopt **TUF (`go-tuf`)** for threshold root/targets/snapshot/timestamp delegation instead of a single `ctl` Ed25519 key. |
