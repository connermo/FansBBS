package store

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// A backup is a zip of every table of the database as PostgreSQL's COPY
// text, taken from one snapshot, with a manifest saying which migration the
// schema was at. It is restored into an empty database of the same schema.

const backupFormat = 1

type BackupManifest struct {
	Format    int           `json:"format"`
	Schema    string        `json:"schema" doc:"The last migration the database had."`
	CreatedAt time.Time     `json:"created_at"`
	Tables    []BackupTable `json:"tables" doc:"In the order they are restored in."`
}

type BackupTable struct {
	Name string `json:"name"`
	Rows int64  `json:"rows"`
}

// ErrBackupSchema means the backup was taken at another migration than
// the database it is restored into.
var ErrBackupSchema = errors.New("backup schema differs")

// ErrNotEmpty means a restore was attempted into a database that already
// has accounts.
var ErrNotEmpty = errors.New("database is not empty")

// tableOrder returns the tables of the schema with every table after those
// it refers to, so that rows can be loaded in that order. The site's log is
// not among them: it is not the site's content, and it is large; nor are
// link previews, which are fetched again.
func tableOrder(ctx context.Context, q pgx.Tx) ([]string, error) {
	rows, err := q.Query(ctx,
		`SELECT c.relname,
		        COALESCE(array_agg(DISTINCT r.relname) FILTER (WHERE r.relname IS NOT NULL AND r.relname <> c.relname), '{}')
		 FROM pg_class c
		 JOIN pg_namespace n ON n.oid = c.relnamespace AND n.nspname = current_schema()
		 LEFT JOIN pg_constraint k ON k.conrelid = c.oid AND k.contype = 'f'
		 LEFT JOIN pg_class r ON r.oid = k.confrelid
		 WHERE c.relkind = 'r' AND c.relname <> 'schema_migrations' AND NOT c.relispartition
		   AND c.relname NOT IN ('log_events', 'log_requests', 'log_minutes', 'link_previews')
		 GROUP BY c.relname ORDER BY c.relname`)
	if err != nil {
		return nil, err
	}
	deps := map[string][]string{}
	var names []string
	for rows.Next() {
		var name string
		var refs []string
		if err := rows.Scan(&name, &refs); err != nil {
			rows.Close()
			return nil, err
		}
		names = append(names, name)
		deps[name] = refs
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var order []string
	done := map[string]bool{}
	var visit func(string, int) error
	visit = func(name string, depth int) error {
		if done[name] {
			return nil
		}
		if depth > len(names) {
			return fmt.Errorf("tables refer to each other in a cycle through %s", name)
		}
		for _, d := range deps[name] {
			if err := visit(d, depth+1); err != nil {
				return err
			}
		}
		done[name] = true
		order = append(order, name)
		return nil
	}
	for _, n := range names {
		if err := visit(n, 0); err != nil {
			return nil, err
		}
	}
	return order, nil
}

func latestMigration(ctx context.Context, q pgx.Tx) (string, error) {
	var v string
	err := q.QueryRow(ctx, `SELECT max(version) FROM schema_migrations`).Scan(&v)
	return v, err
}

// Backup writes a backup of the whole database to w.
func (s *Store) Backup(ctx context.Context, w io.Writer) (*BackupManifest, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	m := &BackupManifest{Format: backupFormat, CreatedAt: time.Now().UTC()}
	if m.Schema, err = latestMigration(ctx, tx); err != nil {
		return nil, err
	}
	tables, err := tableOrder(ctx, tx)
	if err != nil {
		return nil, err
	}
	zw := zip.NewWriter(w)
	for _, t := range tables {
		f, err := zw.Create("tables/" + t + ".copy")
		if err != nil {
			return nil, err
		}
		tag, err := tx.Conn().PgConn().CopyTo(ctx, f, `COPY `+pgx.Identifier{t}.Sanitize()+` TO STDOUT`)
		if err != nil {
			return nil, fmt.Errorf("table %s: %w", t, err)
		}
		m.Tables = append(m.Tables, BackupTable{Name: t, Rows: tag.RowsAffected()})
	}
	f, err := zw.Create("manifest.json")
	if err != nil {
		return nil, err
	}
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if err := enc.Encode(m); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return m, tx.Commit(ctx)
}

// Restore loads a backup into this database, which must have its schema at
// the same migration and no accounts yet. Rows put there by migrations are
// replaced by the backup's. It runs in one transaction: it loads all or
// nothing.
func (s *Store) Restore(ctx context.Context, r io.ReaderAt, size int64) (*BackupManifest, error) {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, err
	}
	files := map[string]*zip.File{}
	for _, f := range zr.File {
		files[f.Name] = f
	}
	mf := files["manifest.json"]
	if mf == nil {
		return nil, errors.New("not a backup: no manifest.json")
	}
	var m BackupManifest
	rc, err := mf.Open()
	if err != nil {
		return nil, err
	}
	err = json.NewDecoder(rc).Decode(&m)
	rc.Close()
	if err != nil {
		return nil, fmt.Errorf("manifest: %w", err)
	}
	if m.Format != backupFormat {
		return nil, fmt.Errorf("backup format %d is not known", m.Format)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	schema, err := latestMigration(ctx, tx)
	if err != nil {
		return nil, err
	}
	if schema != m.Schema {
		return nil, fmt.Errorf("%w: the backup is at %s, this database at %s", ErrBackupSchema, m.Schema, schema)
	}
	var users int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&users); err != nil {
		return nil, err
	}
	if users > 0 {
		return nil, ErrNotEmpty
	}
	tables, err := tableOrder(ctx, tx)
	if err != nil {
		return nil, err
	}
	for _, t := range m.Tables {
		if !slices.Contains(tables, t.Name) {
			return nil, fmt.Errorf("the backup has a table %s this database does not", t.Name)
		}
	}
	quoted := make([]string, len(m.Tables))
	for i, t := range m.Tables {
		quoted[i] = pgx.Identifier{t.Name}.Sanitize()
	}
	if len(quoted) > 0 {
		if _, err := tx.Exec(ctx, `TRUNCATE `+strings.Join(quoted, ", ")+` RESTART IDENTITY CASCADE`); err != nil {
			return nil, err
		}
	}
	for i, t := range m.Tables {
		f := files["tables/"+t.Name+".copy"]
		if f == nil {
			return nil, fmt.Errorf("the backup lacks the rows of %s", t.Name)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		tag, err := tx.Conn().PgConn().CopyFrom(ctx, rc, `COPY `+quoted[i]+` FROM STDIN`)
		rc.Close()
		if err != nil {
			return nil, fmt.Errorf("table %s: %w", t.Name, err)
		}
		if tag.RowsAffected() != t.Rows {
			return nil, fmt.Errorf("table %s: loaded %d rows, the backup says %d", t.Name, tag.RowsAffected(), t.Rows)
		}
	}
	// Identity columns go on from the highest ID restored.
	rows, err := tx.Query(ctx,
		`SELECT table_name, column_name FROM information_schema.columns
		 WHERE table_schema = current_schema() AND is_identity = 'YES'`)
	if err != nil {
		return nil, err
	}
	var idents [][2]string
	for rows.Next() {
		var t, c string
		if err := rows.Scan(&t, &c); err != nil {
			rows.Close()
			return nil, err
		}
		idents = append(idents, [2]string{t, c})
	}
	rows.Close()
	for _, ic := range idents {
		table, col := pgx.Identifier{ic[0]}.Sanitize(), pgx.Identifier{ic[1]}.Sanitize()
		if _, err := tx.Exec(ctx, fmt.Sprintf(
			`SELECT setval(pg_get_serial_sequence('%s', '%s'), COALESCE((SELECT max(%s) FROM %s), 0) + 1, false)`,
			ic[0], ic[1], col, table)); err != nil {
			return nil, err
		}
	}
	return &m, tx.Commit(ctx)
}

// BackupRecord is one backup taken through the site.
type BackupRecord struct {
	ID        int64     `json:"id"`
	By        Author    `json:"by"`
	Schema    string    `json:"schema"`
	Rows      int64     `json:"rows" doc:"Rows across all tables."`
	Bytes     int64     `json:"bytes" doc:"Size of the archive downloaded."`
	CreatedAt time.Time `json:"created_at"`
}

// RecordBackup notes a backup that was taken and downloaded whole.
func (s *Store) RecordBackup(ctx context.Context, by int64, m *BackupManifest, bytes int64) error {
	var rows int64
	for _, t := range m.Tables {
		rows += t.Rows
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO backups (user_id, schema_version, row_count, byte_count) VALUES ($1, $2, $3, $4)`,
		by, m.Schema, rows, bytes)
	return err
}

// ListBackups returns the backups taken, newest first.
func (s *Store) ListBackups(ctx context.Context, limit int) ([]BackupRecord, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT b.id, u.id, u.username, u.display_name, u.avatar_url, b.schema_version, b.row_count, b.byte_count, b.created_at
		 FROM backups b JOIN users u ON u.id = b.user_id ORDER BY b.id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BackupRecord{}
	for rows.Next() {
		var b BackupRecord
		if err := rows.Scan(&b.ID, &b.By.ID, &b.By.Username, &b.By.DisplayName, &b.By.AvatarURL, &b.Schema, &b.Rows, &b.Bytes, &b.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
