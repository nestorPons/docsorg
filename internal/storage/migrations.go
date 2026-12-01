package storage

import (
	"database/sql"
	"fmt"
	"time"
)

type migration struct {
	version int
	up      []string
}

var migrations = []migration{
	{
		version: 1,
		up: []string{
			`CREATE TABLE documents (
				id           TEXT PRIMARY KEY,
				path         TEXT NOT NULL,
				kind         TEXT NOT NULL DEFAULT 'markdown',
				state        TEXT NOT NULL DEFAULT 'unknown',
				language     TEXT,
				content_hash TEXT NOT NULL DEFAULT '',
				indexed_at   TEXT NOT NULL
			)`,
			`CREATE INDEX idx_documents_path ON documents(path)`,
			`CREATE TABLE chunks (
				id          INTEGER PRIMARY KEY,
				document_id TEXT NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
				section     TEXT NOT NULL DEFAULT '',
				seq         INTEGER NOT NULL,
				text        TEXT NOT NULL,
				hash        TEXT NOT NULL,
				indexed_at  TEXT NOT NULL
			)`,
			`CREATE INDEX idx_chunks_document ON chunks(document_id)`,
			`CREATE TABLE symbols (
				id       TEXT PRIMARY KEY,
				path     TEXT NOT NULL,
				name     TEXT NOT NULL,
				kind     TEXT,
				language TEXT,
				parent   TEXT,
				detail   TEXT
			)`,
			`CREATE INDEX idx_symbols_path ON symbols(path)`,
			`CREATE INDEX idx_symbols_name ON symbols(name)`,
			`CREATE TABLE embeddings (
				chunk_id INTEGER PRIMARY KEY REFERENCES chunks(id) ON DELETE CASCADE,
				provider TEXT NOT NULL,
				model    TEXT NOT NULL,
				version  TEXT NOT NULL,
				dim      INTEGER NOT NULL,
				vector   BLOB NOT NULL
			)`,
			`CREATE TABLE meta (
				key   TEXT PRIMARY KEY,
				value TEXT NOT NULL
			)`,
		},
	},
	{
		version: 2,
		up: []string{
			`CREATE VIRTUAL TABLE chunks_fts USING fts5(
				text,
				content='chunks',
				content_rowid='id'
			)`,
		},
	},
	{
		version: 3,
		up: []string{
			`ALTER TABLE symbols ADD COLUMN line INTEGER`,
		},
	},
	{
		version: 4,
		up: []string{
			`ALTER TABLE documents ADD COLUMN title TEXT`,
			`ALTER TABLE documents ADD COLUMN content TEXT`,
		},
	},
}

// LatestSchemaVersion returns the newest migration version.
func LatestSchemaVersion() int {
	return migrations[len(migrations)-1].version
}

// migrate applies any pending migrations in order.
func migrate(db *sql.DB) error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version    INTEGER PRIMARY KEY,
		applied_at TEXT NOT NULL
	)`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	applied := map[int]bool{}
	rows, err := db.Query(`SELECT version FROM schema_migrations`)
	if err != nil {
		return fmt.Errorf("read schema_migrations: %w", err)
	}
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return fmt.Errorf("scan schema_migrations: %w", err)
		}
		applied[v] = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	for _, m := range migrations {
		if applied[m.version] {
			continue
		}
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		for _, stmt := range m.up {
			if _, err := tx.Exec(stmt); err != nil {
				tx.Rollback()
				return fmt.Errorf("migration %d: %w", m.version, err)
			}
		}
		if _, err := tx.Exec(`INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)`,
			m.version, time.Now().UTC().Format(time.RFC3339)); err != nil {
			tx.Rollback()
			return fmt.Errorf("record migration %d: %w", m.version, err)
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}
