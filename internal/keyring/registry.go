package keyring

import "sort"

// EntrySpec describes a registered PatentMine credential stored in the
// controller keyring. Every entry name, environment variable fallback, and
// legacy credential filename is declared here as the single source of truth.
type EntrySpec struct {
	Name            string
	Category        string
	Description     string
	EnvVars         []string
	LegacyFile      string
	DefaultLifetime string
	Secret          bool
}

var registry = []EntrySpec{
	{
		Name:            "uspto.odp.api_key",
		Category:        "uspto",
		Description:     "USPTO Open Data Portal API key",
		EnvVars:         []string{"PATENTMINE_USPTO_API_KEY"},
		LegacyFile:      "uspto_odp_key",
		DefaultLifetime: "never",
		Secret:          true,
	},
	{
		Name:            "epo.ops.consumer_key",
		Category:        "epo",
		Description:     "EPO Open Patent Services OAuth consumer key",
		EnvVars:         []string{"PATENTMINE_EPO_OPS_CONSUMER_KEY"},
		LegacyFile:      "epo_ops_consumer_key",
		DefaultLifetime: "never",
		Secret:          true,
	},
	{
		Name:            "epo.ops.consumer_secret",
		Category:        "epo",
		Description:     "EPO Open Patent Services OAuth consumer secret",
		EnvVars:         []string{"PATENTMINE_EPO_OPS_CONSUMER_SECRET"},
		LegacyFile:      "epo_ops_consumer_secret",
		DefaultLifetime: "never",
		Secret:          true,
	},
	{
		Name:            "ai.gemini.api_key",
		Category:        "ai",
		Description:     "Google Gemini Developer API key",
		EnvVars:         []string{"GEMINI_API_KEY"},
		DefaultLifetime: "never",
		Secret:          true,
	},
	{
		Name:            "ai.openai.api_key",
		Category:        "ai",
		Description:     "OpenAI API key",
		EnvVars:         []string{"OPENAI_API_KEY"},
		DefaultLifetime: "never",
		Secret:          true,
	},
	{
		Name:            "backup.b2.key_id",
		Category:        "backup",
		Description:     "Backblaze B2 application key ID",
		EnvVars:         []string{"PATENTMINE_BACKUP_B2_KEY_ID", "PATENTMINE_BACKUP_ACCESS_KEY_ID", "B2_APPLICATION_KEY_ID"},
		LegacyFile:      "b2_key_id",
		DefaultLifetime: "never",
		Secret:          false,
	},
	{
		Name:            "backup.b2.secret",
		Category:        "backup",
		Description:     "Backblaze B2 application key secret",
		EnvVars:         []string{"PATENTMINE_BACKUP_B2_SECRET", "PATENTMINE_BACKUP_SECRET_ACCESS_KEY", "B2_APPLICATION_KEY"},
		LegacyFile:      "b2_secret",
		DefaultLifetime: "never",
		Secret:          true,
	},
	{
		Name:            "reminder.smtp.password",
		Category:        "reminder",
		Description:     "SMTP password for deadline reminder emails",
		EnvVars:         []string{"PATENTMINE_REMINDER_SMTP_PASSWORD"},
		LegacyFile:      "smtp_password",
		DefaultLifetime: "never",
		Secret:          true,
	},
}

// Registry returns a copy of all registered controller keyring entries in
// deterministic order.
func Registry() []EntrySpec {
	out := make([]EntrySpec, len(registry))
	copy(out, registry)
	return out
}

// LookupSpec returns the registry specification for entry name, if registered.
func LookupSpec(name string) (EntrySpec, bool) {
	for _, spec := range registry {
		if spec.Name == name {
			return spec, true
		}
	}
	return EntrySpec{}, false
}

// RegisteredNames returns all registered entry names sorted alphabetically.
func RegisteredNames() []string {
	names := make([]string, len(registry))
	for i, spec := range registry {
		names[i] = spec.Name
	}
	sort.Strings(names)
	return names
}
