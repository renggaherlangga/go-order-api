package database

import (
	"io/fs"
	"path"
	"reflect"
	"regexp"
	"testing"
)

func TestSplitStatements(t *testing.T) {
	got := splitStatements(`-- a comment; with a semicolon
CREATE TABLE a (id INT);

  -- indented comment
INSERT INTO a VALUES (1);
`)
	want := []string{"CREATE TABLE a (id INT)", "INSERT INTO a VALUES (1)"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Migrations run in file name order, so every name must start with a 4-digit number.
func TestMigrationFileNames(t *testing.T) {
	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil || len(names) == 0 {
		t.Fatalf("no migrations found: %v", err)
	}
	valid := regexp.MustCompile(`^\d{4}_[a-z0-9_]+\.sql$`)
	for _, name := range names {
		if !valid.MatchString(path.Base(name)) {
			t.Errorf("%s should look like 0004_add_something.sql", name)
		}
		body, _ := migrationFiles.ReadFile(name)
		if len(splitStatements(string(body))) == 0 {
			t.Errorf("%s has no statements", name)
		}
	}
}
