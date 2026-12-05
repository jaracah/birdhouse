package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"api/internal/api"
	"api/migrations"
	"api/pkg/database"
)

// runMigrate is `api migrate <up|status|mark-all>`. It reads the same config
// and env overrides as the server (CONFIG_PATH, DB_*), so the Cloud Run Job
// that runs it carries exactly the service's database settings. Exit code 0
// only when the action fully succeeded: the deploy gates the service update
// on it.
//
//	up        apply pending migrations, in order
//	status    applied and pending, and any applied file that changed
//	mark-all  record every file as applied without running it (adopting a
//	          database whose schema was applied by hand)
func runMigrate(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: api migrate <up|status|mark-all>")
		return 2
	}

	configPath := os.Getenv("CONFIG_PATH")
	if configPath == "" {
		configPath = "config/config.dev.json"
	}
	cfg, err := api.LoadConfig(configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "migrate: %v\n", err)
		return 1
	}
	if cfg.Database.Type != "postgres" {
		fmt.Fprintf(os.Stderr, "migrate: database type %q is not postgres\n", cfg.Database.Type)
		return 1
	}
	var opts database.PostgresOptions
	if err := json.Unmarshal(cfg.Database.Options, &opts); err != nil {
		fmt.Fprintf(os.Stderr, "migrate: parsing postgres options: %v\n", err)
		return 1
	}
	opts.Password = cfg.Database.Password

	migs, err := database.LoadMigrations(migrations.FS)
	if err != nil {
		fmt.Fprintf(os.Stderr, "migrate: %v\n", err)
		return 1
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	m, err := database.NewMigrator(ctx, &opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "migrate: %v\n", err)
		return 1
	}
	defer m.Close(context.Background()) //nolint:errcheck

	switch args[0] {
	case "up":
		ran, err := m.Up(ctx, migs)
		for _, v := range ran {
			fmt.Printf("applied %s\n", v)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "migrate up: %v\n", err)
			return 1
		}
		fmt.Printf("migrate up: %d applied, schema current (%d migrations)\n", len(ran), len(migs))
	case "status":
		statuses, err := m.Status(ctx, migs)
		if err != nil {
			fmt.Fprintf(os.Stderr, "migrate status: %v\n", err)
			return 1
		}
		drift := false
		for _, s := range statuses {
			switch {
			case s.Changed:
				drift = true
				fmt.Printf("CHANGED  %s (applied %s; the file differs)\n", s.Version, s.AppliedAt.Format(time.RFC3339))
			case s.Applied:
				fmt.Printf("applied  %s (%s)\n", s.Version, s.AppliedAt.Format(time.RFC3339))
			default:
				fmt.Printf("pending  %s\n", s.Version)
			}
		}
		if drift {
			return 1
		}
	case "mark-all":
		marked, err := m.MarkAll(ctx, migs)
		if err != nil {
			fmt.Fprintf(os.Stderr, "migrate mark-all: %v\n", err)
			return 1
		}
		fmt.Printf("migrate mark-all: %d recorded as applied\n", len(marked))
	default:
		fmt.Fprintln(os.Stderr, "usage: api migrate <up|status|mark-all>")
		return 2
	}
	return 0
}
