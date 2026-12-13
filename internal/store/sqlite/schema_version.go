package sqlite

// SchemaVersion is the only current-schema number. Bump this, the INSERT in
// schema.sql, and add one migrateV{n-1}ToV{n} step. Everything that checks
// "are we current?" reads this constant.
const SchemaVersion = "19"

const schemaVersionKey = "schema_version"

func setSchemaVersionSQL(version string) string {
	return "UPDATE schema_meta SET value = '" + version + "' WHERE key = '" + schemaVersionKey + "'"
}
