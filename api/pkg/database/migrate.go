package database

// Schema migrations, after koji's migrator (jaracah/koji api/pkg/database),
// cut down to what birdhouse needs: forward-only, no snapshot.
//
//   - Files are NNN_name.sql, applied in name order. The file name is the
//     version.
//   - schema_migrations records each applied version with the sha256 of its
//     body. Editing an applied file is refused: write a new migration.
//   - Each file runs in its own transaction with its bookkeeping row, so a
//     failure leaves nothing half-applied, under lock_timeout 5s (waiting
//     behind a long lock fails fast instead of queueing the API's queries
//     behind it) and statement_timeout 5m.
//   - A session advisory lock serialises runners against one database.
//   - Migrations only expand the schema (add, never drop or rename in the
//     same release), so a rolled-back API still runs against it.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strings"
	"time"

	pgx "github.com/jackc/pgx/v4"
)

const (
	migrationsTable  = "schema_migrations"
	migrationLockKey = 7_242_001 // arbitrary, constant: pg_advisory_lock key
	lockTimeout      = 5 * time.Second
	statementTimeout = 5 * time.Minute
)

var (
	migrationNameRe = regexp.MustCompile(`^\d{3,}_[a-z0-9_]+\.sql$`)

	// ErrChecksum means an applied migration's file was changed afterwards.
	ErrChecksum = errors.New("applied migration was modified")
)

type Migration struct {
	Version  string // file name, e.g. 001_create_devices.sql
	SQL      string
	Checksum string // sha256 of the trimmed body
}

type MigrationStatus struct {
	Version   string
	Applied   bool
	AppliedAt time.Time
	Changed   bool // applied, and the file no longer matches
}

// LoadMigrations reads every *.sql in fsys, in name order.
func LoadMigrations(fsys fs.FS) ([]Migration, error) {
	names, err := fs.Glob(fsys, "*.sql")
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	seen := map[string]string{}
	out := make([]Migration, 0, len(names))
	for _, name := range names {
		if !migrationNameRe.MatchString(name) {
			return nil, fmt.Errorf("%s: migration files are NNN_name.sql (lowercase)", name)
		}
		num := name[:strings.IndexByte(name, '_')]
		if prev, dup := seen[num]; dup {
			return nil, fmt.Errorf("%s and %s share number %s", prev, name, num)
		}
		seen[num] = name
		body, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, err
		}
		sql := strings.TrimSpace(string(body))
		sum := sha256.Sum256([]byte(sql))
		out = append(out, Migration{Version: name, SQL: sql, Checksum: hex.EncodeToString(sum[:])})
	}
	return out, nil
}

type Migrator struct {
	conn *pgx.Conn
}

// NewMigrator opens one dedicated connection (not the pool: the advisory
// lock and the session timeouts belong to a single session).
func NewMigrator(ctx context.Context, opts *PostgresOptions) (*Migrator, error) {
	o := *opts
	// Pool settings are pgxpool's, not libpq's: a plain connection would send
	// them to the server as unknown runtime parameters.
	o.PoolMinConnections, o.PoolMaxConnections = "", ""
	o.PoolMaxConnLife.Duration, o.PoolMaxConnIdle.Duration, o.PoolHealthCheck.Duration = 0, 0, 0
	conn, err := pgx.Connect(ctx, pgDSN(&o))
	if err != nil {
		return nil, fmt.Errorf("connecting: %w", err)
	}
	return &Migrator{conn: conn}, nil
}

func (m *Migrator) Close(ctx context.Context) error { return m.conn.Close(ctx) }

// withLock holds the advisory lock and makes sure the bookkeeping table
// exists for the duration of fn.
func (m *Migrator) withLock(ctx context.Context, fn func() error) error {
	if _, err := m.conn.Exec(ctx, "select pg_advisory_lock($1)", migrationLockKey); err != nil {
		return fmt.Errorf("taking the migration lock: %w", err)
	}
	defer m.conn.Exec(context.Background(), "select pg_advisory_unlock($1)", migrationLockKey) //nolint:errcheck // released on disconnect anyway
	if _, err := m.conn.Exec(ctx, `create table if not exists `+migrationsTable+` (
		version    text        primary key,
		checksum   text        not null,
		applied_at timestamptz not null default now()
	)`); err != nil {
		return fmt.Errorf("creating %s: %w", migrationsTable, err)
	}
	return fn()
}

type appliedRow struct {
	checksum string
	at       time.Time
}

func (m *Migrator) applied(ctx context.Context) (map[string]appliedRow, error) {
	rows, err := m.conn.Query(ctx, `select version, checksum, applied_at from `+migrationsTable)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]appliedRow{}
	for rows.Next() {
		var v string
		var r appliedRow
		if err := rows.Scan(&v, &r.checksum, &r.at); err != nil {
			return nil, err
		}
		out[v] = r
	}
	return out, rows.Err()
}

// Status reports every file as applied or pending, and flags drift.
func (m *Migrator) Status(ctx context.Context, migs []Migration) ([]MigrationStatus, error) {
	var out []MigrationStatus
	err := m.withLock(ctx, func() error {
		done, err := m.applied(ctx)
		if err != nil {
			return err
		}
		for _, mig := range migs {
			row, ok := done[mig.Version]
			out = append(out, MigrationStatus{
				Version:   mig.Version,
				Applied:   ok,
				AppliedAt: row.at,
				Changed:   ok && row.checksum != mig.Checksum,
			})
		}
		return nil
	})
	return out, err
}

// Up applies every pending migration in order and returns the versions it
// applied. It refuses to start if an applied file has changed.
func (m *Migrator) Up(ctx context.Context, migs []Migration) ([]string, error) {
	var ran []string
	err := m.withLock(ctx, func() error {
		done, err := m.applied(ctx)
		if err != nil {
			return err
		}
		for _, mig := range migs {
			if row, ok := done[mig.Version]; ok && row.checksum != mig.Checksum {
				return fmt.Errorf("%s: %w (applied %s, file %s); restore the file and put the change in a new migration",
					mig.Version, ErrChecksum, row.checksum[:12], mig.Checksum[:12])
			}
		}
		for _, mig := range migs {
			if _, ok := done[mig.Version]; ok {
				continue
			}
			if err := m.apply(ctx, mig); err != nil {
				return fmt.Errorf("%s: %w", mig.Version, err)
			}
			ran = append(ran, mig.Version)
		}
		return nil
	})
	return ran, err
}

// MarkAll records every file as applied without running it: adopting a
// database whose schema was applied by hand (psql) before this existed.
func (m *Migrator) MarkAll(ctx context.Context, migs []Migration) ([]string, error) {
	var marked []string
	err := m.withLock(ctx, func() error {
		for _, mig := range migs {
			tag, err := m.conn.Exec(ctx, `insert into `+migrationsTable+` (version, checksum) values ($1, $2) on conflict (version) do nothing`,
				mig.Version, mig.Checksum)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 1 {
				marked = append(marked, mig.Version)
			}
		}
		return nil
	})
	return marked, err
}

func (m *Migrator) apply(ctx context.Context, mig Migration) error {
	tx, err := m.conn.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after Commit
	if _, err := tx.Exec(ctx, fmt.Sprintf("set local lock_timeout = %d; set local statement_timeout = %d",
		lockTimeout.Milliseconds(), statementTimeout.Milliseconds())); err != nil {
		return err
	}
	// No arguments: pgx uses the simple protocol, which runs a multi-
	// statement file in one round trip.
	if _, err := tx.Exec(ctx, mig.SQL); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `insert into `+migrationsTable+` (version, checksum) values ($1, $2)`, mig.Version, mig.Checksum); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
