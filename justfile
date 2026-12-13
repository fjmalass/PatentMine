# PatentMine tasks, run with just (https://just.systems):
#   just           list recipes by group
#   just <recipe>  run a recipe
#
# All CLI recipes invoke ./scripts/patentmine, which builds ./bin/patentmine
# only when source inputs or the git version stamp change.

set positional-arguments := true
set script-interpreter := ["sh", "-e"]
set shell := ["sh", "-ec"]

export APP_NAME := "patentmine"
export BIN_DIR := "./bin"
export PATENTMINE := "./scripts/patentmine"
export API_PID_NAME := "patentmine-api.pid"
export API_ADDR := "127.0.0.1:18080"
export PATENTMINE_DOCS_EXPORT_DIR := justfile_directory() + "/exports"

import "just/secrets.just"

[private]
default:
    @just --list

# ── 0 · Help ──────────────────────────────────────────────────────────────────

[group("0 · Help")]
[doc("Print the everyday PatentMine command cheat-sheet.")]
[script]
howto:
    cat <<'EOF'

    PatentMine — everyday commands   (run with: just <recipe>)
    ==========================================================

    BUILD & CHECKS
      just build              Compile all Go packages
      just build-binary       Build ./bin/patentmine (incremental stamp check)
      just docs-html          Render docs/*.md to HTML (default: ./docs-html; override with PATENTMINE_DOCS_HTML_DIR or --out)
      just ci                 Full check: fmt-check, vet, lint, test
      just version            Print build version

    DAEMON, API & TUI
      just start-daemon       Start engine daemon in the background
      just stop-daemon        Stop engine daemon
      just restart-daemon     Restart engine daemon
      just run-tui            Restart daemon and launch TUI (Ollama/mistral)
      just run-tui-api        Start daemon + API in background, launch TUI
      just start-api          Start web API in the background
      just stop-api           Stop background web API
      just smoke-api          Run temporary API smoke check

    SECRETS (controller-only — ~/.ssh/patentmine/ctl/keyring.json)
      just ctl-secrets-tui                                        Interactive TUI for managing keys
      just ctl-secrets-keyring-list                               List registered keys & expiry state
      just ctl-secrets-keyring-check                              Check perms, hashes, and expiry
      just ctl-secrets-keyring-set --entry <e> --expires 1y --confirm-value <e>
      just ctl-secrets-keyring-copy --entry <e> --confirm-value <e>
      just ctl-secrets-keyring-import-env --confirm-value import  Import from .env / legacy files
      just ctl-secrets-keyring-reminders                          Keys expiring soon or expired
      just ctl-secrets-keyring-changes                            Redacted audit log

    CONNECTIVITY & TOOLS
      just paths              Print resolved runtime paths
      just check              Check external service connectivity
      just lookup <app>       Look up a patent by USPTO application number
      just deadlines          List pending deadlines
      just expiration-date    Compute/compare patent expiration dates

    Full list: just --list
    EOF

# ── 1 · Build & CI ────────────────────────────────────────────────────────────

[group("1 · Build & CI")]
[doc("Compile all Go packages with git version ldflags.")]
[script]
build:
    PM_DESCRIBE="$(git describe --always --dirty --tags 2>/dev/null || git rev-parse --short HEAD)"
    PM_COMMIT="$(git rev-parse --short HEAD)"
    PM_BRANCH="$(git rev-parse --abbrev-ref HEAD)"
    PM_LDFLAGS="-X patentmine/internal/version.Describe=$PM_DESCRIBE -X patentmine/internal/version.Commit=$PM_COMMIT -X patentmine/internal/version.Branch=$PM_BRANCH"
    echo "building patentmine $PM_DESCRIBE branch=$PM_BRANCH commit=$PM_COMMIT"
    go build -ldflags "$PM_LDFLAGS" ./...
    echo "built patentmine $PM_DESCRIBE branch=$PM_BRANCH commit=$PM_COMMIT"

[group("1 · Build & CI")]
[doc("Build the patentmine CLI binary into ./bin (skips if inputs unchanged).")]
[script]
build-binary:
    ./scripts/build-program patentmine
    echo "ready: ${BIN_DIR}/${APP_NAME} ($(${BIN_DIR}/${APP_NAME} version))"

[group("1 · Build & CI")]
[doc("Render docs/*.md (plus README.md & CHANGELOG.md) into linked HTML (default: ./docs-html; override via PATENTMINE_DOCS_HTML_DIR or --out <dir>).")]
[script]
docs-html *args:
    ${PATENTMINE} docs-html "$@"

[group("1 · Build & CI")]
[doc("Print the built patentmine version.")]
[script]
version:
    ${PATENTMINE} version

[group("1 · Build & CI")]
[doc("Format all Go source.")]
fmt:
    gofmt -w .

[group("1 · Build & CI")]
[doc("Fail if any Go source is unformatted.")]
[script]
fmt-check:
    unformatted="$(gofmt -l .)"
    if [ -n "$unformatted" ]; then
      echo "unformatted files:"
      echo "$unformatted"
      exit 1
    fi

[group("1 · Build & CI")]
[doc("Run go vet.")]
vet:
    go vet ./...

[group("1 · Build & CI")]
[doc("Run golangci-lint.")]
lint:
    golangci-lint run

[group("1 · Build & CI")]
[doc("Run all unit tests.")]
test:
    go test ./...

[group("1 · Build & CI")]
[doc("Full check: formatting, vet, lint, tests.")]
ci: fmt-check vet lint test

# ── 2 · Daemon, API & TUI ─────────────────────────────────────────────────────

[group("2 · Daemon, API & TUI")]
[doc("Start the engine daemon in the foreground.")]
[script]
run-daemon:
    ${PATENTMINE} serve

[group("2 · Daemon, API & TUI")]
[doc("Stop the engine daemon if it is running.")]
[script]
stop-daemon:
    ${PATENTMINE} stop

[group("2 · Daemon, API & TUI")]
[doc("Start the engine daemon in the background.")]
[script]
start-daemon:
    ./scripts/build-program patentmine
    bin="${BIN_DIR}/${APP_NAME}"
    ver="$("$bin" version)"
    paths="$("$bin" paths)"
    socket="$(echo "$paths" | awk -F= '/^SOCKET=/{print $2}')"
    logs_dir="$(echo "$paths" | awk -F= '/^LOGS=/{print $2}')"
    date_tag="$(date +%F)"
    stdout_log="$logs_dir/daemon-stdout-$date_tag.log"
    echo "starting patentmine daemon $ver"
    nohup "$bin" serve >> "$stdout_log" 2>&1 &
    for _ in $(seq 1 50); do
      if [ -S "$socket" ]; then
        echo "patentmine daemon started ($socket)"
        echo "version: $ver"
        echo "stdout log: $stdout_log"
        echo "structured log: $logs_dir/log-$date_tag.jsonl"
        echo "activity log: $logs_dir/activity-$date_tag.jsonl"
        exit 0
      fi
      sleep 0.1
    done
    echo "patentmine daemon did not create socket: $socket"
    echo "check stdout log: $stdout_log"
    exit 1

[group("2 · Daemon, API & TUI")]
[doc("Restart the engine daemon in the background.")]
[script]
restart-daemon: stop-daemon start-daemon
    echo "restarted patentmine daemon ($(${BIN_DIR}/${APP_NAME} version))"

[group("2 · Daemon, API & TUI")]
[doc("Restart the daemon, then launch the terminal UI (configured to use local Ollama with Mistral).")]
[script]
run-tui:
    export OLLAMA_MODEL=mistral
    export PATENTMINE_AI_PROVIDER=ollama
    just restart-daemon
    ${PATENTMINE} tui

[group("2 · Daemon, API & TUI")]
[doc("Restart the daemon, then start the web API server in the foreground.")]
[script]
run-api: stop-api restart-daemon
    api_addr="${PATENTMINE_API_ADDR:-${API_ADDR}}"
    ${PATENTMINE} api --addr "$api_addr"

[group("2 · Daemon, API & TUI")]
[doc("Start the web API server in the background.")]
[script]
start-api: stop-api restart-daemon
    ./scripts/build-program patentmine
    bin="${BIN_DIR}/${APP_NAME}"
    paths="$("$bin" paths)"
    home_dir="$(echo "$paths" | awk -F= '/^HOME=/{print $2}')"
    logs_dir="$(echo "$paths" | awk -F= '/^LOGS=/{print $2}')"
    api_pid="$home_dir/${API_PID_NAME}"
    api_addr="${PATENTMINE_API_ADDR:-${API_ADDR}}"
    api_host="${api_addr%:*}"
    api_port="${api_addr##*:}"
    date_tag="$(date +%F)"
    stdout_log="$logs_dir/api-stdout-$date_tag.log"

    listener_pid() {
      set -- $(lsof -tiTCP@"$api_host":"$api_port" -sTCP:LISTEN 2>/dev/null || true)
      printf '%s\n' "${1:-}"
    }

    mkdir -p "$home_dir" "$logs_dir"
    if [ -f "$api_pid" ] && kill -0 "$(cat "$api_pid")" >/dev/null 2>&1; then
      echo "patentmine API already running on http://$api_addr (pid $(cat "$api_pid"))"
      exit 0
    fi
    rm -f "$api_pid"

    live_pid="$(listener_pid)"
    if [ -n "$live_pid" ]; then
      live_cmd="$(ps -o command= -p "$live_pid" 2>/dev/null || true)"
      case "$live_cmd" in
        *patentmine*)
          echo "$live_pid" > "$api_pid"
          echo "patentmine API already running on http://$api_addr (pid $live_pid)"
          exit 0
          ;;
        *)
          echo "address $api_addr is already in use by pid $live_pid: $live_cmd"
          exit 1
          ;;
      esac
    fi

    echo "starting patentmine API on http://$api_addr"
    nohup "$bin" api --addr "$api_addr" >> "$stdout_log" 2>&1 &
    echo $! > "$api_pid"

    for _ in $(seq 1 50); do
      if curl -fsS "http://$api_addr/healthz" >/dev/null 2>&1; then
        live_pid="$(listener_pid)"
        if [ -n "$live_pid" ]; then
          echo "$live_pid" > "$api_pid"
        fi
        echo "patentmine API started ($api_addr)"
        echo "pid file: $api_pid"
        echo "stdout log: $stdout_log"
        exit 0
      fi
      sleep 0.2
    done

    echo "patentmine API did not become healthy at http://$api_addr"
    echo "check stdout log: $stdout_log"
    rm -f "$api_pid"
    exit 1

[group("2 · Daemon, API & TUI")]
[doc("Stop the background web API server if it is running.")]
[script]
stop-api:
    paths="$(${PATENTMINE} paths)"
    home_dir="$(echo "$paths" | awk -F= '/^HOME=/{print $2}')"
    api_pid="$home_dir/${API_PID_NAME}"
    api_addr="${PATENTMINE_API_ADDR:-${API_ADDR}}"
    api_host="${api_addr%:*}"
    api_port="${api_addr##*:}"

    listener_pid() {
      set -- $(lsof -tiTCP@"$api_host":"$api_port" -sTCP:LISTEN 2>/dev/null || true)
      printf '%s\n' "${1:-}"
    }

    if [ ! -f "$api_pid" ]; then
      pid_was_stale=0
    else
      pid="$(cat "$api_pid")"
      if kill -0 "$pid" >/dev/null 2>&1; then
        cmd="$(ps -o command= -p "$pid" 2>/dev/null || true)"
        case "$cmd" in
          *patentmine*)
            kill "$pid" >/dev/null 2>&1 || true
            for _ in $(seq 1 50); do
              if ! kill -0 "$pid" >/dev/null 2>&1; then
                rm -f "$api_pid"
                echo "patentmine API stopped"
                exit 0
              fi
              sleep 0.1
            done
            echo "patentmine API did not stop cleanly (pid $pid)"
            exit 1
            ;;
        esac
      fi
      rm -f "$api_pid"
      pid_was_stale=1
    fi

    live_pid="$(listener_pid)"
    if [ -n "$live_pid" ]; then
      live_cmd="$(ps -o command= -p "$live_pid" 2>/dev/null || true)"
      case "$live_cmd" in
        *patentmine*)
          kill "$live_pid" >/dev/null 2>&1 || true
          for _ in $(seq 1 50); do
            if [ -z "$(listener_pid)" ]; then
              rm -f "$api_pid"
              echo "patentmine API stopped"
              exit 0
            fi
            sleep 0.1
          done
          echo "patentmine API did not stop cleanly (pid $live_pid)"
          exit 1
          ;;
        *)
          echo "address $api_addr is in use by non-patentmine process (pid $live_pid): $live_cmd"
          exit 1
          ;;
      esac
    fi

    if [ "$pid_was_stale" -eq 1 ]; then
      echo "patentmine API pid file was stale and has been removed"
      exit 0
    fi

    echo "patentmine API is not running"

[group("2 · Daemon, API & TUI")]
[doc("Restart the background web API server.")]
restart-api: start-api

[group("2 · Daemon, API & TUI")]
[doc("Start daemon and web API in the background, then launch the TUI (Ollama with Mistral).")]
[script]
run-tui-api:
    export OLLAMA_MODEL=mistral
    export PATENTMINE_AI_PROVIDER=ollama
    just start-api
    ${PATENTMINE} tui

[group("2 · Daemon, API & TUI")]
[doc("Start the daemon, launch the web API on a test port, and verify core HTTP endpoints.")]
[script]
smoke-api: restart-daemon
    ./scripts/build-program patentmine
    bin="${BIN_DIR}/${APP_NAME}"
    api_addr="${PATENTMINE_API_ADDR:-${API_ADDR}}"
    api_log="/tmp/patentmine-api-smoke.log"

    cleanup() {
      if [ -n "${api_pid:-}" ]; then
        kill "$api_pid" >/dev/null 2>&1 || true
        wait "$api_pid" >/dev/null 2>&1 || true
      fi
    }
    trap cleanup EXIT

    echo "starting temporary API server on http://$api_addr"
    "$bin" api --addr "$api_addr" > "$api_log" 2>&1 &
    api_pid=$!

    for _ in $(seq 1 50); do
      if curl -fsS "http://$api_addr/healthz" >/dev/null 2>&1; then
        break
      fi
      sleep 0.2
    done

    echo "verifying /healthz"
    curl -fsS "http://$api_addr/healthz"
    echo
    echo "verifying /commands"
    curl -fsS "http://$api_addr/commands" >/dev/null
    echo "ok"
    echo "verifying /assignees/history"
    curl -fsS "http://$api_addr/assignees/history" >/dev/null
    echo "ok"
    echo "verifying /classifications/stats"
    curl -fsS "http://$api_addr/classifications/stats" >/dev/null
    echo "ok"
    echo "API smoke test passed"

# ── 3 · Connectivity & Queries ────────────────────────────────────────────────

[group("3 · Connectivity & Queries")]
[doc("Print resolved PatentMine data paths.")]
[script]
paths:
    ${PATENTMINE} paths

[group("3 · Connectivity & Queries")]
[doc("Check configured external service connectivity.")]
[script]
check *args:
    ${PATENTMINE} check-connectivity "$@"

[group("3 · Connectivity & Queries")]
[doc("Check USPTO API key and connectivity.")]
[script]
check-uspto *args:
    ${PATENTMINE} check-connectivity uspto "$@"

[group("3 · Connectivity & Queries")]
[doc("Check Backblaze B2 access through rclone.")]
[script]
check-b2 *args:
    ${PATENTMINE} check-connectivity b2 "$@"

[group("3 · Connectivity & Queries")]
[doc("Check Backblaze B2 native API key and bucket access.")]
[script]
check-b2-api *args:
    ${PATENTMINE} check-connectivity b2-api "$@"

[group("3 · Connectivity & Queries")]
[doc("Check Backblaze B2 access through rclone only.")]
[script]
check-rclone-b2 *args:
    ${PATENTMINE} check-connectivity rclone-b2 "$@"

[group("3 · Connectivity & Queries")]
[doc("Look up a patent by USPTO application number.")]
[script]
lookup *args:
    ${PATENTMINE} lookup "$@"

[group("3 · Connectivity & Queries")]
[doc("Compute and compare estimated patent expiration dates. Pass --json for machine output.")]
[script]
expiration-date *args:
    ${PATENTMINE} expiration-date "$@"

[group("3 · Connectivity & Queries")]
[doc("List pending deadlines (origin, expiration, CIP/DIV). Pass --json for machine output.")]
[script]
deadlines *args:
    ${PATENTMINE} deadlines "$@"

# ── 4 · Database, Logs & Cache ────────────────────────────────────────────────

[group("4 · Database, Logs & Cache")]
[doc("Create a timestamped backup copy of the configured database using native hot backups.")]
[script]
backup-db:
    ${PATENTMINE} db backup

[group("4 · Database, Logs & Cache")]
[doc("Compact the active SQLite database to reclaim free space.")]
[script]
vacuum-db:
    ${PATENTMINE} db vacuum

[group("4 · Database, Logs & Cache")]
[doc("Check SQLite database file size, integrity, and row counts.")]
[script]
status-db:
    ${PATENTMINE} db status

[group("4 · Database, Logs & Cache")]
[doc("Scan database for duplicate stage patent collisions.")]
[script]
database-validate *args:
    ${PATENTMINE} db validate "$@"

[group("4 · Database, Logs & Cache")]
[doc("Apply database migrations.")]
[script]
migrate:
    ${PATENTMINE} migrate

[group("4 · Database, Logs & Cache")]
[doc("List all existing log and activity files.")]
[script]
list-logs:
    ${PATENTMINE} logs list

[group("4 · Database, Logs & Cache")]
[doc("Compress older log files into a backup archive.")]
[script]
archive-logs:
    ${PATENTMINE} logs archive

[group("4 · Database, Logs & Cache")]
[doc("List files in the patents (XML cache) directory.")]
[script]
list-patents:
    ${PATENTMINE} uspto-manage list

[group("4 · Database, Logs & Cache")]
[doc("Compress the patents/XML cache directory into a timestamped backup archive (in backups/).")]
[script]
archive-patents *args:
    ${PATENTMINE} uspto-manage archive "$@"

[group("4 · Database, Logs & Cache")]
[doc("Remove all cached files from the patents (XML) directory.")]
[script]
clean-patents:
    ${PATENTMINE} uspto-manage clean

[group("4 · Database, Logs & Cache")]
[doc("Remove patents cache contents using path discovery + rm (no CLI).")]
[script]
clean-patents-direct:
    paths="$(${PATENTMINE} paths)"
    patents_dir="$(echo "$paths" | awk -F= '/^PATENTS=/{print $2}')"
    if [ -n "$patents_dir" ] && [ -d "$patents_dir" ]; then
      rm -rf "$patents_dir"/*
      echo "cleaned patents cache: $patents_dir"
    else
      echo "patents directory not found or empty: ${patents_dir:-<unset>}"
    fi

[group("4 · Database, Logs & Cache")]
[doc("Remove dated logs and runtime socket/pid files from the configured app home.")]
[script]
clean-logs:
    paths="$(${PATENTMINE} paths)"
    logs_dir="$(echo "$paths" | awk -F= '/^LOGS=/{print $2}')"
    socket="$(echo "$paths" | awk -F= '/^SOCKET=/{print $2}')"
    pid="$(echo "$paths" | awk -F= '/^PID=/{print $2}')"
    mkdir -p "$logs_dir"
    rm -f "$logs_dir"/* "$socket" "$pid"
    echo "cleaned logs/runtime artifacts under $logs_dir"

[group("4 · Database, Logs & Cache")]
[doc("Remove built CLI binaries from ./bin.")]
[script]
clean-binaries:
    rm -rf "${BIN_DIR}"
    echo "removed ${BIN_DIR}"

[group("4 · Database, Logs & Cache")]
[doc("Stop the daemon, then clean logs and runtime artifacts.")]
clean-runtime: stop-daemon clean-logs

[group("4 · Database, Logs & Cache")]
[doc("Remove local database, logs, runtime files, and patent cache. Prompts unless --force is passed.")]
[script]
clean-data *args:
    ${PATENTMINE} clean-data "$@"

# ── 5 · Drafting & Ollama ─────────────────────────────────────────────────────

[group("5 · Drafting & Ollama")]
[doc("Drafting CLI: new | list | show | export | ai | oa-import | oa-list.")]
[script]
draft *args:
    ${PATENTMINE} draft "$@"

[group("5 · Drafting & Ollama")]
[doc("Provision the local AI drafting path (installs Ollama and pulls the model).")]
draft-setup: ollama-setup

[group("5 · Drafting & Ollama")]
[doc("End-to-end smoke: create a provisional draft in PROJECT_ID and render it to .docx.")]
[script]
draft-demo:
    if [ -z "${PROJECT_ID:-}" ]; then
      echo "Set PROJECT_ID=<existing project id> first (create a project in the TUI or web API),"
      echo "then run: PROJECT_ID=p-123 just draft-demo"
      exit 0
    fi
    echo "Creating a provisional draft in $PROJECT_ID..."
    ${PATENTMINE} draft new --project "$PROJECT_ID" --kind provisional --title "Demo Invention"
    echo
    echo "Listing drafts:"
    ${PATENTMINE} draft list --project "$PROJECT_ID"
    echo
    echo "Tip: copy a draft id from above, then render it:"
    echo "  just draft export --id <draftID>"

[group("5 · Drafting & Ollama")]
[doc("Install Ollama, start the server, and pull the model (honors OLLAMA_MODEL; default mistral).")]
[script]
ollama-setup:
    command -v curl >/dev/null 2>&1 || { echo "ERROR: curl is required to install Ollama."; exit 1; }

    if command -v ollama >/dev/null 2>&1; then
      echo "Ollama already installed: $(ollama --version 2>/dev/null | head -1)"
    else
      echo "Installing Ollama..."
      installer="$(mktemp)"
      curl -fsSL https://ollama.com/install.sh -o "$installer"
      sh "$installer"
      rm -f "$installer"
    fi

    if ! command -v ollama >/dev/null 2>&1; then
      echo "ERROR: 'ollama' is not on PATH after install."
      echo "The installer usually puts it in /usr/local/bin — open a new shell (or add it to PATH) and re-run 'just ollama-setup'."
      exit 1
    fi

    if ! curl -fsS http://localhost:11434/ >/dev/null 2>&1; then
      echo "Starting the Ollama server..."
      if command -v systemctl >/dev/null 2>&1 && systemctl list-unit-files 2>/dev/null | grep -q '^ollama'; then
        sudo systemctl enable --now ollama || true
      else
        nohup ollama serve >/tmp/ollama-serve.log 2>&1 &
      fi
    fi

    echo "Waiting for the Ollama server on http://localhost:11434 ..."
    ready=0
    for _ in $(seq 1 30); do
      if curl -fsS http://localhost:11434/ >/dev/null 2>&1; then ready=1; break; fi
      sleep 1
    done
    if [ "$ready" -ne 1 ]; then
      echo "ERROR: Ollama server did not become ready."
      echo "Check /tmp/ollama-serve.log, or run 'ollama serve' in another terminal, then re-run this task."
      exit 1
    fi

    model="${OLLAMA_MODEL:-mistral}"
    echo "Pulling model: $model"
    ollama pull "$model"

    if ollama list | grep -q "$model"; then
      echo "OK: Ollama is installed and model '$model' is ready for drafting."
    else
      echo "ERROR: model '$model' is not present after pull."
      exit 1
    fi

[group("5 · Drafting & Ollama")]
[doc("Install Ollama and pull the llama3.1 model.")]
[script]
ollama-setup-llama:
    OLLAMA_MODEL=llama3.1 just ollama-setup

[group("5 · Drafting & Ollama")]
[doc("Install Ollama and pull the mistral model.")]
[script]
ollama-setup-mistral:
    OLLAMA_MODEL=mistral just ollama-setup

[group("5 · Drafting & Ollama")]
[doc("Verify (without installing) that Ollama is installed, the server is up, and the model is pulled.")]
[script]
ollama-check:
    model="${OLLAMA_MODEL:-mistral}"
    command -v ollama >/dev/null 2>&1 || { echo "FAIL: ollama is not installed. Run: just ollama-setup"; exit 1; }
    curl -fsS http://localhost:11434/ >/dev/null 2>&1 || { echo "FAIL: Ollama server is not reachable on http://localhost:11434. Start it: ollama serve"; exit 1; }
    ollama list | grep -q "$model" || { echo "FAIL: model '$model' is not pulled. Run: ollama pull $model"; exit 1; }
    echo "OK: ollama installed, server up, model '$model' present."

[group("5 · Drafting & Ollama")]
[doc("Verify that Ollama is running and the llama3.1 model is pulled.")]
[script]
ollama-check-llama:
    OLLAMA_MODEL=llama3.1 just ollama-check

[group("5 · Drafting & Ollama")]
[doc("Verify that Ollama is running and the mistral model is pulled.")]
[script]
ollama-check-mistral:
    OLLAMA_MODEL=mistral just ollama-check

[group("5 · Drafting & Ollama")]
[doc("Update the mistral LLM model and Ollama.")]
[script]
ollama-update:
    echo "Updating Ollama binary..."
    curl -fsSL https://ollama.com/install.sh | sh
    echo "Updating mistral LLM model..."
    ollama pull mistral
    echo "Update complete!"
