package sqlite

import (
	"strings"
	"testing"
)

func TestSchemaSQLMatchesSchemaVersion(t *testing.T) {
	want := "VALUES ('schema_version', '" + SchemaVersion + "')"
	if !strings.Contains(schemaSQL, want) {
		t.Fatalf("schema.sql does not insert SchemaVersion %s; bump schema.sql together with the const", SchemaVersion)
	}
}
