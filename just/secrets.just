# just/secrets.just — controller-only credential & key management recipes.
#
# Secrets live under ~/.ssh/patentmine/ctl/keyring.json (or
# $PATENTMINE_CREDENTIALS_DIR/ctl/keyring.json) with mode 0600 inside a 0700
# directory. Currently controller-only (no VPS forwarding).
#
# Safety model (inspired by FlipVideo):
#   - Write and copy commands preview by default; pass --confirm-value <expected> to apply.
#   - --dry-run always previews (outranks --confirm-value).
#   - --force is refused.
#   - Secrets are never passed in command-line arguments and never printed unless --show-secrets.

[group("6 · Secrets (ctl)")]
[doc("Launch the interactive controller keyring TUI (set/rotate hidden, expiry, clipboard copy with 45s auto-clear, retire, audit history, health check).")]
[script]
ctl-secrets-tui:
    ${PATENTMINE} ctl-secrets tui

[group("6 · Secrets (ctl)")]
[doc("List all registered controller keyring entries with status, key_id, created date, expiry state, and version count (never prints values).")]
[script]
ctl-secrets-keyring-list *args:
    ${PATENTMINE} ctl-secrets keyring-list "$@"

[group("6 · Secrets (ctl)")]
[doc("Verify controller keyring permissions (0700/0600), schema, key_id integrity, and expiry health.")]
[script]
ctl-secrets-keyring-check *args:
    ${PATENTMINE} ctl-secrets keyring-check "$@"

[group("6 · Secrets (ctl)")]
[doc("Record a key value in the controller keyring as primary (retiring the previous primary). Prompts twice hidden on TTY, or reads once from stdin. Previews without --confirm-value <entry>. (Usage: just ctl-secrets-keyring-set --entry uspto.odp.api_key --expires 1y --confirm-value uspto.odp.api_key)")]
[script]
ctl-secrets-keyring-set *args:
    ${PATENTMINE} ctl-secrets keyring-set "$@"

[group("6 · Secrets (ctl)")]
[doc("Copy an entry's current primary value to the clipboard (auto-clears after 45s; --show-secrets prints it). Previews without --confirm-value <entry>.")]
[script]
ctl-secrets-keyring-copy *args:
    ${PATENTMINE} ctl-secrets keyring-copy "$@"

[group("6 · Secrets (ctl)")]
[doc("Update the expiry date (YYYY-MM-DD, span like 90d/6mo/1y, or never) on an entry's primary version without changing its value. Previews without --confirm-value <entry>.")]
[script]
ctl-secrets-keyring-expiry-set *args:
    ${PATENTMINE} ctl-secrets keyring-expiry-set "$@"

[group("6 · Secrets (ctl)")]
[doc("Retire an entry's current primary version (history is preserved). Previews without --confirm-value <entry>.")]
[script]
ctl-secrets-keyring-remove *args:
    ${PATENTMINE} ctl-secrets keyring-remove "$@"

[group("6 · Secrets (ctl)")]
[doc("Show key expiry reminders due today (expired, expiring within 60/30/7 days, or undated).")]
[script]
ctl-secrets-keyring-reminders *args:
    ${PATENTMINE} ctl-secrets keyring-reminders "$@"

[group("6 · Secrets (ctl)")]
[doc("Show controller keyring change history newest first (redacted — never prints values).")]
[script]
ctl-secrets-keyring-changes *args:
    ${PATENTMINE} ctl-secrets keyring-changes "$@"

[group("6 · Secrets (ctl)")]
[doc("Import existing credentials from .env / environment / legacy files in ~/.ssh/patentmine into the controller keyring. Previews without --confirm-value import.")]
[script]
ctl-secrets-keyring-import-env *args:
    ${PATENTMINE} ctl-secrets keyring-import-env "$@"
