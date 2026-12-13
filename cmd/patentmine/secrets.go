package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"patentmine/internal/config"
	"patentmine/internal/keyring"
	"patentmine/internal/secretout"
)

const secretsUsage = `patentmine ctl-secrets — controller-only credential keyring management

Secrets live under <CREDENTIALS>/ctl/keyring.json (mode 0600, never synced to a VPS).
Write and copy commands preview by default; pass --confirm-value <expected> to apply.
--dry-run always previews (outranks --confirm-value). --force is refused.

usage:
  patentmine ctl-secrets tui
  patentmine ctl-secrets keyring-list [--json]
  patentmine ctl-secrets keyring-check [--json]
  patentmine ctl-secrets keyring-set --entry <name> [--expires YYYY-MM-DD|30d|1y|never] [--confirm-value <name>] [--dry-run] [--show-secrets]
  patentmine ctl-secrets keyring-copy --entry <name> [--confirm-value <name>] [--dry-run] [--show-secrets]
  patentmine ctl-secrets keyring-expiry-set --entry <name> --expires <date|span|never> [--confirm-value <name>] [--dry-run]
  patentmine ctl-secrets keyring-remove --entry <name> [--confirm-value <name>] [--dry-run]
  patentmine ctl-secrets keyring-reminders [--json]
  patentmine ctl-secrets keyring-changes [--entry <name>] [--limit N] [--json]
  patentmine ctl-secrets keyring-import-env [--expires YYYY-MM-DD|30d|1y|never] [--confirm-value import] [--dry-run]
`

func runCtlSecrets(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, secretsUsage)
		return 2
	}
	for _, a := range args {
		if a == "--force" || strings.HasPrefix(a, "--force=") {
			fmt.Fprintln(os.Stderr, "patentmine ctl-secrets: --force is refused; use --confirm-value <expected>")
			return 2
		}
	}
	switch args[0] {
	case "tui":
		if err := keyring.RunTUI(config.CredentialsDir()); err != nil {
			return fail(err)
		}
		return 0
	case "keyring-list":
		return runSecretsKeyringList(args[1:])
	case "keyring-check":
		return runSecretsKeyringCheck(args[1:])
	case "keyring-set":
		return runSecretsKeyringSet(args[1:])
	case "keyring-copy":
		return runSecretsKeyringCopy(args[1:])
	case "keyring-expiry-set":
		return runSecretsKeyringExpirySet(args[1:])
	case "keyring-remove":
		return runSecretsKeyringRemove(args[1:])
	case "keyring-reminders":
		return runSecretsKeyringReminders(args[1:])
	case "keyring-changes":
		return runSecretsKeyringChanges(args[1:])
	case "keyring-import-env":
		return runSecretsKeyringImportEnv(args[1:])
	case "help", "-h", "--help":
		fmt.Print(secretsUsage)
		return 0
	default:
		fmt.Fprintf(os.Stderr, "patentmine ctl-secrets: unknown subcommand %q\n\n%s", args[0], secretsUsage)
		return 2
	}
}

func secretsShouldApply(confirmValue, expected string, dryRun bool) bool {
	if dryRun {
		return false
	}
	return confirmValue != "" && confirmValue == expected
}

func printDryRunFooter(w io.Writer, applyHint string) {
	if applyHint != "" {
		fmt.Fprintf(w, "\nTo apply:\n  %s\n", applyHint)
	}
	fmt.Fprintln(os.Stderr, "End of dry-run. Nothing was applied.")
}

func runSecretsKeyringList(args []string) int {
	fs := flag.NewFlagSet("keyring-list", flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	credsDir := config.CredentialsDir()
	path := keyring.KeyringPath(credsDir)
	f, existed, err := keyring.LoadOrEmpty(path)
	if err != nil {
		return fail(err)
	}

	now := time.Now().UTC()
	type row struct {
		Entry       string `json:"entry"`
		Category    string `json:"category"`
		Description string `json:"description"`
		Status      string `json:"status"`
		KeyID       string `json:"key_id,omitempty"`
		Created     string `json:"created,omitempty"`
		Expires     string `json:"expires,omitempty"`
		ExpiryState string `json:"expiry_state,omitempty"`
		Versions    int    `json:"versions"`
	}

	var rows []row
	for _, spec := range keyring.Registry() {
		r := row{
			Entry:       spec.Name,
			Category:    spec.Category,
			Description: spec.Description,
			Status:      "missing",
		}
		if k, ok := f.Keys[spec.Name]; ok {
			r.Versions = len(k.Versions)
		}
		if v, ok := f.Primary(spec.Name); ok {
			state, days := keyring.EvaluateExpiry(v.Expires, now)
			r.Status = "present"
			r.KeyID = v.KeyID
			if !v.Created.IsZero() {
				r.Created = v.Created.Format("2006-01-02")
			}
			r.Expires = v.Expires
			if r.Expires == "" {
				r.Expires = "not set"
			}
			switch state {
			case keyring.ExpiryStateSoon:
				r.ExpiryState = fmt.Sprintf("soon (%dd)", days)
			case keyring.ExpiryStateExpired:
				r.ExpiryState = fmt.Sprintf("EXPIRED (%dd ago)", -days)
			default:
				r.ExpiryState = string(state)
			}
		} else if r.Versions > 0 {
			r.Status = "retired"
		}
		rows = append(rows, r)
	}

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(map[string]any{
			"keyring_path": path,
			"exists":       existed,
			"host":         keyring.HostCtl,
			"entries":      rows,
		})
		return 0
	}

	fmt.Printf("Controller keyring: %s", path)
	if !existed {
		fmt.Print(" (not created yet)")
	}
	fmt.Println()
	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "ENTRY\tSTATUS\tKEY_ID\tCREATED\tEXPIRES\tSTATE\tVERSIONS")
	for _, r := range rows {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%d\n",
			r.Entry, r.Status, dashIfEmpty(r.KeyID), dashIfEmpty(r.Created),
			dashIfEmpty(r.Expires), dashIfEmpty(r.ExpiryState), r.Versions)
	}
	_ = tw.Flush()
	return 0
}

func runSecretsKeyringCheck(args []string) int {
	fs := flag.NewFlagSet("keyring-check", flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	credsDir := config.CredentialsDir()
	findings, err := keyring.Check(credsDir, time.Now().UTC())
	if err != nil {
		return fail(err)
	}

	hasErrors := false
	for _, f := range findings {
		if f.Severity == keyring.SeverityError {
			hasErrors = true
		}
	}

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(map[string]any{
			"keyring_path": keyring.KeyringPath(credsDir),
			"ok":           !hasErrors,
			"findings":     findings,
		})
		if hasErrors {
			return 1
		}
		return 0
	}

	if len(findings) == 0 {
		fmt.Printf("OK: controller keyring %s passed all checks.\n", keyring.KeyringPath(credsDir))
		return 0
	}
	for _, f := range findings {
		prefix := strings.ToUpper(string(f.Severity))
		if f.Entry != "" {
			fmt.Printf("%s [%s]: %s\n", prefix, f.Entry, f.Message)
		} else {
			fmt.Printf("%s: %s\n", prefix, f.Message)
		}
	}
	if hasErrors {
		return 1
	}
	return 0
}

func runSecretsKeyringSet(args []string) int {
	fs := flag.NewFlagSet("keyring-set", flag.ContinueOnError)
	entry := fs.String("entry", "", "registered keyring entry name")
	expires := fs.String("expires", "", "expiry: YYYY-MM-DD, span (30d, 6mo, 1y), or never")
	confirmValue := fs.String("confirm-value", "", "confirmation token (must equal entry name)")
	dryRun := fs.Bool("dry-run", false, "preview without writing")
	showSecrets := fs.Bool("show-secrets", false, "echo typed input on terminal")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *entry == "" {
		fmt.Fprintf(os.Stderr, "patentmine ctl-secrets keyring-set: --entry is required.\nRegistered entries: %s\n",
			strings.Join(keyring.RegisteredNames(), ", "))
		return 2
	}
	spec, ok := keyring.LookupSpec(*entry)
	if !ok {
		fmt.Fprintf(os.Stderr, "patentmine ctl-secrets keyring-set: unknown entry %q.\nRegistered entries: %s\n",
			*entry, strings.Join(keyring.RegisteredNames(), ", "))
		return 2
	}

	credsDir := config.CredentialsDir()
	path := keyring.KeyringPath(credsDir)
	f, _, err := keyring.LoadOrEmpty(path)
	if err != nil {
		return fail(err)
	}

	now := time.Now().UTC()
	resolvedExpiry := ""
	if *expires != "" {
		resolvedExpiry, err = keyring.ParseExpiry(*expires, now)
		if err != nil {
			return fail(err)
		}
	}

	if !secretsShouldApply(*confirmValue, *entry, *dryRun) {
		fmt.Printf("Preview: record a new primary value for %s\n", spec.Name)
		fmt.Printf("  description : %s\n", spec.Description)
		fmt.Printf("  keyring     : %s (%d entries)\n", path, len(f.Keys))
		if prev, hasPrev := f.Primary(spec.Name); hasPrev {
			fmt.Printf("  current     : key_id=%s created=%s expires=%s (will be retired)\n",
				prev.KeyID, prev.Created.Format("2006-01-02"), dashIfEmpty(prev.Expires))
		} else {
			fmt.Printf("  current     : none\n")
		}
		if resolvedExpiry != "" {
			fmt.Printf("  new expiry  : %s\n", resolvedExpiry)
		} else {
			fmt.Printf("  new expiry  : will prompt (or pass --expires YYYY-MM-DD|30d|1y|never)\n")
		}
		fmt.Println("  steps:")
		fmt.Println("    1. Read value from stdin/TTY (never from command arguments)")
		fmt.Println("    2. Snapshot existing keyring into ctl/keyring-history/")
		fmt.Println("    3. Write updated keyring (mode 0600) and append audit record")
		expFlag := ""
		if *expires != "" {
			expFlag = fmt.Sprintf(" --expires %s", *expires)
		}
		printDryRunFooter(os.Stdout, fmt.Sprintf("just ctl-secrets-keyring-set --entry %s%s --confirm-value %s", spec.Name, expFlag, spec.Name))
		return 0
	}

	value, err := readSecretInput(spec.Name, *showSecrets)
	if err != nil {
		return fail(err)
	}
	if resolvedExpiry == "" {
		if !isTerminal(os.Stdin) {
			return fail(fmt.Errorf("--expires is required when reading from piped stdin (e.g. --expires never or --expires 1y)"))
		}
		fmt.Fprintf(os.Stderr, "Expiry for %s (YYYY-MM-DD, span like 90d/1y, or never) [default: %s]: ", spec.Name, spec.DefaultLifetime)
		reader := bufio.NewReader(os.Stdin)
		line, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return fail(err)
		}
		rawExp := strings.TrimSpace(line)
		if rawExp == "" {
			rawExp = spec.DefaultLifetime
		}
		resolvedExpiry, err = keyring.ParseExpiry(rawExp, now)
		if err != nil {
			return fail(err)
		}
	}

	before, after, err := f.SetValue(spec.Name, value, resolvedExpiry, now)
	if err != nil {
		return fail(err)
	}

	rec := keyring.ChangeRecord{
		Timestamp:    now.Truncate(time.Second),
		Entry:        spec.Name,
		Action:       "added",
		KeyIDAfter:   after.KeyID,
		ExpiresAfter: after.Expires,
		Command:      "ctl-secrets keyring-set",
	}
	if before != nil {
		rec.Action = "rotated"
		rec.KeyIDBefore = before.KeyID
		rec.ExpiresBefore = before.Expires
	}

	if err := keyring.Save(credsDir, f, rec); err != nil {
		return fail(err)
	}
	fmt.Printf("OK: %s %s in %s (key_id=%s, expires=%s)\n", spec.Name, rec.Action, path, after.KeyID, after.Expires)
	return 0
}

func runSecretsKeyringCopy(args []string) int {
	fs := flag.NewFlagSet("keyring-copy", flag.ContinueOnError)
	entry := fs.String("entry", "", "registered keyring entry name")
	confirmValue := fs.String("confirm-value", "", "confirmation token (must equal entry name)")
	dryRun := fs.Bool("dry-run", false, "preview without copying")
	showSecrets := fs.Bool("show-secrets", false, "print secret to stdout instead of clipboard")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *entry == "" {
		fmt.Fprintln(os.Stderr, "patentmine ctl-secrets keyring-copy: --entry is required")
		return 2
	}
	if _, ok := keyring.LookupSpec(*entry); !ok {
		return fail(fmt.Errorf("unknown keyring entry %q", *entry))
	}

	credsDir := config.CredentialsDir()
	path := keyring.KeyringPath(credsDir)
	f, err := keyring.Load(path)
	if err != nil {
		return fail(err)
	}
	v, ok := f.Primary(*entry)
	if !ok {
		return fail(fmt.Errorf("entry %q has no primary value in %s", *entry, path))
	}

	if !secretsShouldApply(*confirmValue, *entry, *dryRun) {
		dest := "clipboard (auto-clears after 45s)"
		if *showSecrets {
			dest = "stdout (--show-secrets)"
		}
		fmt.Printf("Preview: hand over primary value for %s (key_id=%s) to %s\n", *entry, v.KeyID, dest)
		printDryRunFooter(os.Stdout, fmt.Sprintf("just ctl-secrets-keyring-copy --entry %s --confirm-value %s", *entry, *entry))
		return 0
	}

	later := fmt.Sprintf("just ctl-secrets-keyring-copy --entry %s --confirm-value %s", *entry, *entry)
	if err := secretout.Deliver(os.Stdout, fmt.Sprintf("%s (key_id=%s)", *entry, v.KeyID), v.Value, *showSecrets, later); err != nil {
		return 1
	}
	return 0
}

func runSecretsKeyringExpirySet(args []string) int {
	fs := flag.NewFlagSet("keyring-expiry-set", flag.ContinueOnError)
	entry := fs.String("entry", "", "registered keyring entry name")
	expires := fs.String("expires", "", "expiry: YYYY-MM-DD, span (30d, 6mo, 1y), or never")
	confirmValue := fs.String("confirm-value", "", "confirmation token (must equal entry name)")
	dryRun := fs.Bool("dry-run", false, "preview without writing")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *entry == "" || *expires == "" {
		fmt.Fprintln(os.Stderr, "patentmine ctl-secrets keyring-expiry-set: --entry and --expires are required")
		return 2
	}
	if _, ok := keyring.LookupSpec(*entry); !ok {
		return fail(fmt.Errorf("unknown keyring entry %q", *entry))
	}

	now := time.Now().UTC()
	parsedExpiry, err := keyring.ParseExpiry(*expires, now)
	if err != nil {
		return fail(err)
	}

	credsDir := config.CredentialsDir()
	path := keyring.KeyringPath(credsDir)
	f, err := keyring.Load(path)
	if err != nil {
		return fail(err)
	}
	v, ok := f.Primary(*entry)
	if !ok {
		return fail(fmt.Errorf("entry %q has no primary value in %s", *entry, path))
	}

	if !secretsShouldApply(*confirmValue, *entry, *dryRun) {
		fmt.Printf("Preview: update expiry for %s (key_id=%s)\n", *entry, v.KeyID)
		fmt.Printf("  expires : %s -> %s\n", dashIfEmpty(v.Expires), parsedExpiry)
		printDryRunFooter(os.Stdout, fmt.Sprintf("just ctl-secrets-keyring-expiry-set --entry %s --expires %s --confirm-value %s", *entry, *expires, *entry))
		return 0
	}

	oldExp, newExp, kid, err := f.SetExpiry(*entry, parsedExpiry, now)
	if err != nil {
		return fail(err)
	}
	rec := keyring.ChangeRecord{
		Timestamp:     now.Truncate(time.Second),
		Entry:         *entry,
		Action:        "expiry",
		KeyIDBefore:   kid,
		KeyIDAfter:    kid,
		ExpiresBefore: oldExp,
		ExpiresAfter:  newExp,
		Command:       "ctl-secrets keyring-expiry-set",
	}
	if err := keyring.Save(credsDir, f, rec); err != nil {
		return fail(err)
	}
	fmt.Printf("OK: %s expiry updated (%s -> %s, key_id=%s)\n", *entry, dashIfEmpty(oldExp), newExp, kid)
	return 0
}

func runSecretsKeyringRemove(args []string) int {
	fs := flag.NewFlagSet("keyring-remove", flag.ContinueOnError)
	entry := fs.String("entry", "", "registered keyring entry name")
	confirmValue := fs.String("confirm-value", "", "confirmation token (must equal entry name)")
	dryRun := fs.Bool("dry-run", false, "preview without writing")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *entry == "" {
		fmt.Fprintln(os.Stderr, "patentmine ctl-secrets keyring-remove: --entry is required")
		return 2
	}
	if _, ok := keyring.LookupSpec(*entry); !ok {
		return fail(fmt.Errorf("unknown keyring entry %q", *entry))
	}

	credsDir := config.CredentialsDir()
	path := keyring.KeyringPath(credsDir)
	f, err := keyring.Load(path)
	if err != nil {
		return fail(err)
	}
	v, ok := f.Primary(*entry)
	if !ok {
		return fail(fmt.Errorf("entry %q has no primary value to retire", *entry))
	}

	if !secretsShouldApply(*confirmValue, *entry, *dryRun) {
		fmt.Printf("Preview: retire primary version of %s (key_id=%s, created=%s)\n",
			*entry, v.KeyID, v.Created.Format("2006-01-02"))
		fmt.Println("  The version will be marked retired; history is preserved.")
		printDryRunFooter(os.Stdout, fmt.Sprintf("just ctl-secrets-keyring-remove --entry %s --confirm-value %s", *entry, *entry))
		return 0
	}

	retired, err := f.RetirePrimary(*entry)
	if err != nil {
		return fail(err)
	}
	rec := keyring.ChangeRecord{
		Timestamp:     time.Now().UTC().Truncate(time.Second),
		Entry:         *entry,
		Action:        "retired",
		KeyIDBefore:   retired.KeyID,
		ExpiresBefore: retired.Expires,
		Command:       "ctl-secrets keyring-remove",
	}
	if err := keyring.Save(credsDir, f, rec); err != nil {
		return fail(err)
	}
	fmt.Printf("OK: retired primary version of %s (key_id=%s)\n", *entry, retired.KeyID)
	return 0
}

func runSecretsKeyringReminders(args []string) int {
	fs := flag.NewFlagSet("keyring-reminders", flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	credsDir := config.CredentialsDir()
	f, _, err := keyring.LoadOrEmpty(keyring.KeyringPath(credsDir))
	if err != nil {
		return fail(err)
	}

	type reminder struct {
		Entry   string `json:"entry"`
		State   string `json:"state"`
		Expires string `json:"expires,omitempty"`
		Days    int    `json:"days,omitempty"`
		Action  string `json:"action"`
	}

	now := time.Now().UTC()
	var due []reminder
	for _, spec := range keyring.Registry() {
		v, ok := f.Primary(spec.Name)
		if !ok {
			continue
		}
		state, days := keyring.EvaluateExpiry(v.Expires, now)
		switch state {
		case keyring.ExpiryStateExpired:
			due = append(due, reminder{
				Entry:   spec.Name,
				State:   "expired",
				Expires: v.Expires,
				Days:    days,
				Action:  fmt.Sprintf("just ctl-secrets-keyring-set --entry %s --confirm-value %s", spec.Name, spec.Name),
			})
		case keyring.ExpiryStateSoon:
			due = append(due, reminder{
				Entry:   spec.Name,
				State:   "soon",
				Expires: v.Expires,
				Days:    days,
				Action:  fmt.Sprintf("just ctl-secrets-keyring-set --entry %s --confirm-value %s", spec.Name, spec.Name),
			})
		case keyring.ExpiryStateUnset:
			due = append(due, reminder{
				Entry:  spec.Name,
				State:  "unset",
				Action: fmt.Sprintf("just ctl-secrets-keyring-expiry-set --entry %s --expires never --confirm-value %s", spec.Name, spec.Name),
			})
		}
	}

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(map[string]any{"reminders": due})
		return 0
	}

	if len(due) == 0 {
		fmt.Println("OK: no key reminders due.")
		return 0
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "ENTRY\tSTATE\tEXPIRES\tACTION")
	for _, r := range due {
		exp := dashIfEmpty(r.Expires)
		if r.State == "soon" {
			exp = fmt.Sprintf("%s (%dd)", r.Expires, r.Days)
		} else if r.State == "expired" {
			exp = fmt.Sprintf("%s (%dd ago)", r.Expires, -r.Days)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", r.Entry, r.State, exp, r.Action)
	}
	_ = tw.Flush()
	return 0
}

func runSecretsKeyringChanges(args []string) int {
	fs := flag.NewFlagSet("keyring-changes", flag.ContinueOnError)
	entryFilter := fs.String("entry", "", "filter by entry name")
	limit := fs.Int("limit", 50, "maximum number of records to display")
	asJSON := fs.Bool("json", false, "output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	credsDir := config.CredentialsDir()
	records, err := keyring.ReadChanges(credsDir)
	if err != nil {
		return fail(err)
	}

	var filtered []keyring.ChangeRecord
	for _, r := range records {
		if *entryFilter != "" && r.Entry != *entryFilter {
			continue
		}
		filtered = append(filtered, r)
		if *limit > 0 && len(filtered) >= *limit {
			break
		}
	}

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(map[string]any{"changes": filtered})
		return 0
	}

	if len(filtered) == 0 {
		fmt.Println("No keyring changes recorded yet.")
		return 0
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "TIMESTAMP\tENTRY\tACTION\tKEY_ID\tEXPIRES\tCOMMAND")
	for _, r := range filtered {
		kid := formatTransition(r.KeyIDBefore, r.KeyIDAfter)
		exp := formatTransition(r.ExpiresBefore, r.ExpiresAfter)
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n",
			r.Timestamp.Format(time.RFC3339), r.Entry, r.Action, kid, exp, dashIfEmpty(r.Command))
	}
	_ = tw.Flush()
	return 0
}

func runSecretsKeyringImportEnv(args []string) int {
	fs := flag.NewFlagSet("keyring-import-env", flag.ContinueOnError)
	expires := fs.String("expires", keyring.ExpiryNever, "expiry for imported entries: YYYY-MM-DD, span, or never")
	confirmValue := fs.String("confirm-value", "", "confirmation token (must be 'import')")
	dryRun := fs.Bool("dry-run", false, "preview without writing")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	now := time.Now().UTC()
	parsedExpiry, err := keyring.ParseExpiry(*expires, now)
	if err != nil {
		return fail(err)
	}

	// Load config so .env and file: references are resolved into environment.
	_, err = config.Load()
	if err != nil {
		return fail(err)
	}

	credsDir := config.CredentialsDir()
	path := keyring.KeyringPath(credsDir)
	f, _, err := keyring.LoadOrEmpty(path)
	if err != nil {
		return fail(err)
	}

	type candidate struct {
		spec   keyring.EntrySpec
		source string
		value  string
		keyID  string
		action string // add | rotate | skip
	}

	var candidates []candidate
	for _, spec := range keyring.Registry() {
		val, src := resolveExternalCredential(credsDir, spec)
		if val == "" {
			continue
		}
		kid := keyring.KeyID(val)
		action := "add"
		if prev, ok := f.Primary(spec.Name); ok {
			if prev.KeyID == kid {
				action = "skip"
			} else {
				action = "rotate"
			}
		}
		candidates = append(candidates, candidate{
			spec:   spec,
			source: src,
			value:  val,
			keyID:  kid,
			action: action,
		})
	}

	if len(candidates) == 0 {
		fmt.Println("No credentials found in environment, .env, or legacy credential files.")
		return 0
	}

	if !secretsShouldApply(*confirmValue, "import", *dryRun) {
		fmt.Printf("Preview: import credentials into %s (expires=%s)\n", path, parsedExpiry)
		tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
		fmt.Fprintln(tw, "ENTRY\tACTION\tKEY_ID\tSOURCE")
		for _, c := range candidates {
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", c.spec.Name, c.action, c.keyID, c.source)
		}
		_ = tw.Flush()
		printDryRunFooter(os.Stdout, fmt.Sprintf("just ctl-secrets-keyring-import-env --expires %s --confirm-value import", *expires))
		return 0
	}

	imported := 0
	for _, c := range candidates {
		if c.action == "skip" {
			fmt.Printf("SKIP: %s (already matches key_id=%s)\n", c.spec.Name, c.keyID)
			continue
		}
		before, after, err := f.SetValue(c.spec.Name, c.value, parsedExpiry, now)
		if err != nil {
			return fail(err)
		}
		rec := keyring.ChangeRecord{
			Timestamp:    now.Truncate(time.Second),
			Entry:        c.spec.Name,
			Action:       "imported",
			KeyIDAfter:   after.KeyID,
			ExpiresAfter: after.Expires,
			Command:      "ctl-secrets keyring-import-env",
		}
		if before != nil {
			rec.KeyIDBefore = before.KeyID
			rec.ExpiresBefore = before.Expires
		}
		if err := keyring.Save(credsDir, f, rec); err != nil {
			return fail(err)
		}
		fmt.Printf("OK: imported %s from %s (key_id=%s, expires=%s)\n", c.spec.Name, c.source, after.KeyID, after.Expires)
		imported++
	}
	fmt.Printf("Done: imported %d credential(s) into %s\n", imported, path)
	return 0
}

func resolveExternalCredential(credsDir string, spec keyring.EntrySpec) (string, string) {
	for _, envName := range spec.EnvVars {
		if v := strings.TrimSpace(os.Getenv(envName)); v != "" {
			if resolved, err := config.ResolveAPIKey(v); err == nil && resolved != "" {
				return resolved, "env:" + envName
			}
		}
	}
	if spec.LegacyFile != "" {
		legacyPath := filepath.Join(credsDir, spec.LegacyFile)
		if data, err := os.ReadFile(legacyPath); err == nil {
			if v := strings.TrimSpace(string(data)); v != "" {
				return v, "file:" + legacyPath
			}
		}
	}
	return "", ""
}

func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return (info.Mode() & os.ModeCharDevice) != 0
}

func readSecretInput(entry string, show bool) (string, error) {
	if !isTerminal(os.Stdin) {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return "", fmt.Errorf("read stdin: %w", err)
		}
		val := strings.TrimSpace(string(data))
		if val == "" {
			return "", fmt.Errorf("empty value on stdin for %s", entry)
		}
		return val, nil
	}

	first, err := promptLine(fmt.Sprintf("Enter value for %s: ", entry), !show)
	if err != nil {
		return "", err
	}
	if first == "" {
		return "", fmt.Errorf("value for %s cannot be empty", entry)
	}
	if !show {
		second, err := promptLine(fmt.Sprintf("Confirm value for %s: ", entry), true)
		if err != nil {
			return "", err
		}
		if first != second {
			return "", fmt.Errorf("values did not match; nothing was written")
		}
	}
	return first, nil
}

func promptLine(prompt string, hidden bool) (string, error) {
	fmt.Fprint(os.Stderr, prompt)
	if hidden {
		_ = setEcho(false)
		defer func() {
			_ = setEcho(true)
			fmt.Fprintln(os.Stderr)
		}()
	}
	reader := bufio.NewReader(os.Stdin)
	line, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

func setEcho(enabled bool) error {
	mode := "echo"
	if !enabled {
		mode = "-echo"
	}
	cmd := exec.Command("stty", mode)
	cmd.Stdin = os.Stdin
	return cmd.Run()
}

func dashIfEmpty(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}

func formatTransition(before, after string) string {
	switch {
	case before == "" && after == "":
		return "-"
	case before == "":
		return after
	case after == "":
		return before + " -> (none)"
	case before == after:
		return after
	default:
		return before + " -> " + after
	}
}
