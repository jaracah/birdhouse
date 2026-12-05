package database

import (
	"testing"
	"testing/fstest"

	"api/migrations"
)

// The embedded set must load: catches a misnamed or duplicate-numbered file
// before it reaches a deploy.
func TestEmbeddedMigrationsLoad(t *testing.T) {
	migs, err := LoadMigrations(migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if len(migs) == 0 {
		t.Fatal("no migrations embedded")
	}
	for i := 1; i < len(migs); i++ {
		if migs[i-1].Version >= migs[i].Version {
			t.Errorf("out of order: %s before %s", migs[i-1].Version, migs[i].Version)
		}
	}
}

func TestLoadMigrationsRejects(t *testing.T) {
	cases := map[string]fstest.MapFS{
		"bad name":         {"1_x.sql": {Data: []byte("select 1")}},
		"uppercase":        {"001_Create.sql": {Data: []byte("select 1")}},
		"duplicate number": {"001_a.sql": {Data: []byte("select 1")}, "001_b.sql": {Data: []byte("select 1")}},
	}
	for name, fsys := range cases {
		if _, err := LoadMigrations(fsys); err == nil {
			t.Errorf("%s: loaded, want an error", name)
		}
	}
}

func TestChecksumIgnoresSurroundingWhitespace(t *testing.T) {
	a, _ := LoadMigrations(fstest.MapFS{"001_a.sql": {Data: []byte("select 1;\n")}})
	b, _ := LoadMigrations(fstest.MapFS{"001_a.sql": {Data: []byte("\nselect 1;")}})
	if a[0].Checksum != b[0].Checksum {
		t.Error("checksum changed with surrounding whitespace")
	}
}
