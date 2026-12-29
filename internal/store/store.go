// Package store keeps the panel's own data in a single SQLite file.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"modernc.org/sqlite"
)

var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("already exists")
)

type Store struct {
	db   *sql.DB
	path string
}

// migrations run in order; the index of the last one applied is kept in
// PRAGMA user_version. Never edit an entry once it has shipped.
var migrations = []string{
	`CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);
	 CREATE TABLE users (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		username TEXT NOT NULL UNIQUE COLLATE NOCASE,
		password_hash TEXT NOT NULL,
		admin INTEGER NOT NULL DEFAULT 0,
		created_at INTEGER NOT NULL);
	 CREATE TABLE sessions (
		token_hash TEXT PRIMARY KEY,
		user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		expires_at INTEGER NOT NULL);
	 CREATE TABLE nodes (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		created_at INTEGER NOT NULL);
	 CREATE TABLE servers (
		id TEXT PRIMARY KEY,
		node_id TEXT NOT NULL REFERENCES nodes(id),
		name TEXT NOT NULL,
		kind TEXT NOT NULL,
		version TEXT NOT NULL,
		memory_mb INTEGER NOT NULL,
		port INTEGER NOT NULL,
		auto_start INTEGER NOT NULL DEFAULT 1,
		auto_restart INTEGER NOT NULL DEFAULT 1,
		created_at INTEGER NOT NULL);`,
	`CREATE TABLE access (
		server_id TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
		user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		perms TEXT NOT NULL,
		PRIMARY KEY (server_id, user_id)) WITHOUT ROWID;
	 CREATE INDEX access_user ON access(user_id);
	 CREATE TABLE activity (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		at INTEGER NOT NULL,
		username TEXT NOT NULL,
		server_id TEXT NOT NULL,
		server_name TEXT NOT NULL,
		action TEXT NOT NULL,
		detail TEXT NOT NULL);
	 CREATE INDEX activity_server ON activity(server_id, id);
	 CREATE TABLE schedules (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		server_id TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
		name TEXT NOT NULL,
		cron TEXT NOT NULL,
		action TEXT NOT NULL,
		command TEXT NOT NULL,
		keep INTEGER NOT NULL,
		enabled INTEGER NOT NULL,
		last_run INTEGER NOT NULL DEFAULT 0,
		last_error TEXT NOT NULL DEFAULT '');`,
	`ALTER TABLE nodes ADD COLUMN secret_hash TEXT NOT NULL DEFAULT '';
	 ALTER TABLE nodes ADD COLUMN address TEXT NOT NULL DEFAULT '';
	 ALTER TABLE nodes ADD COLUMN os TEXT NOT NULL DEFAULT '';
	 ALTER TABLE nodes ADD COLUMN arch TEXT NOT NULL DEFAULT '';
	 ALTER TABLE nodes ADD COLUMN version TEXT NOT NULL DEFAULT '';
	 ALTER TABLE nodes ADD COLUMN last_seen INTEGER NOT NULL DEFAULT 0;
	 CREATE TABLE joins (
		token_hash TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		expires_at INTEGER NOT NULL);
	 CREATE TABLE db_hosts (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		address TEXT NOT NULL,
		public_address TEXT NOT NULL,
		username TEXT NOT NULL,
		password TEXT NOT NULL);
	 CREATE TABLE databases (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		server_id TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
		host_id INTEGER NOT NULL REFERENCES db_hosts(id),
		name TEXT NOT NULL,
		username TEXT NOT NULL,
		password TEXT NOT NULL,
		UNIQUE (host_id, name));`,
	`CREATE TABLE holds (
		server_id TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
		provider TEXT NOT NULL,
		project TEXT NOT NULL,
		PRIMARY KEY (server_id, provider, project));
	 CREATE TABLE alerts (
		server_id TEXT PRIMARY KEY REFERENCES servers(id) ON DELETE CASCADE,
		url TEXT NOT NULL,
		lang TEXT NOT NULL,
		seen INTEGER NOT NULL);`,
	`ALTER TABLE sessions ADD COLUMN created_at INTEGER NOT NULL DEFAULT 0;
	 ALTER TABLE sessions ADD COLUMN seen_at INTEGER NOT NULL DEFAULT 0;
	 ALTER TABLE sessions ADD COLUMN address TEXT NOT NULL DEFAULT '';
	 ALTER TABLE sessions ADD COLUMN agent TEXT NOT NULL DEFAULT '';
	 ALTER TABLE users ADD COLUMN totp TEXT NOT NULL DEFAULT '';
	 ALTER TABLE users ADD COLUMN totp_step INTEGER NOT NULL DEFAULT 0;
	 CREATE TABLE recovery (
		user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		code_hash TEXT NOT NULL,
		PRIMARY KEY (user_id, code_hash)) WITHOUT ROWID;
	 CREATE TABLE passkeys (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		credential TEXT NOT NULL UNIQUE,
		host TEXT NOT NULL,
		name TEXT NOT NULL,
		public_key BLOB NOT NULL,
		count INTEGER NOT NULL,
		created_at INTEGER NOT NULL,
		used_at INTEGER NOT NULL DEFAULT 0);
	 CREATE TABLE api_keys (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		name TEXT NOT NULL,
		key_hash TEXT NOT NULL UNIQUE,
		read_only INTEGER NOT NULL,
		created_at INTEGER NOT NULL,
		used_at INTEGER NOT NULL DEFAULT 0,
		expires_at INTEGER NOT NULL);
	 ALTER TABLE alerts ADD COLUMN events TEXT NOT NULL DEFAULT 'crash';
	 ALTER TABLE alerts ADD COLUMN state TEXT NOT NULL DEFAULT '';
	 ALTER TABLE servers ADD COLUMN cpu_limit INTEGER NOT NULL DEFAULT 0;
	 ALTER TABLE servers ADD COLUMN disk_mb INTEGER NOT NULL DEFAULT 0;
	 ALTER TABLE servers ADD COLUMN sleep_minutes INTEGER NOT NULL DEFAULT 0;
	 ALTER TABLE servers ADD COLUMN lang TEXT NOT NULL DEFAULT '';
	 ALTER TABLE servers ADD COLUMN backup_skip TEXT NOT NULL DEFAULT '';
	 CREATE TABLE proxied (
		proxy_id TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
		server_id TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
		name TEXT NOT NULL,
		position INTEGER NOT NULL,
		PRIMARY KEY (proxy_id, server_id)) WITHOUT ROWID;
	 CREATE UNIQUE INDEX proxied_server ON proxied(server_id);`,

	`ALTER TABLE servers ADD COLUMN mem_limit_mb INTEGER NOT NULL DEFAULT 0;
	 ALTER TABLE servers ADD COLUMN loader TEXT NOT NULL DEFAULT '';`,
}

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	// Create the file ourselves so it never exists with wider permissions.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	f.Close()

	q := url.Values{"_pragma": {
		"busy_timeout(5000)", "journal_mode(WAL)", "synchronous(NORMAL)",
		"foreign_keys(1)", "cache_size(-2000)",
	}, "_txlock": {"immediate"}}
	db, err := sql.Open("sqlite", "file:"+(&url.URL{Path: filepath.ToSlash(path)}).EscapedPath()+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(1)
	s := &Store{db, path}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("open database %s: %w", path, err)
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	var v int
	if err := s.db.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		return err
	}
	if v > len(migrations) {
		return fmt.Errorf("database was written by a newer Falcon (schema %d, this version knows %d)", v, len(migrations))
	}
	if v > 0 && v < len(migrations) {
		// A copy from before, in case the new version turns out badly.
		copyTo := fmt.Sprintf("%s.before-%d", s.path, len(migrations))
		if _, err := os.Stat(copyTo); errors.Is(err, fs.ErrNotExist) {
			if _, err := s.db.Exec("VACUUM INTO ?", copyTo); err != nil {
				return fmt.Errorf("copy the database before updating it: %w", err)
			}
			os.Chmod(copyTo, 0o600)
		}
	}
	for ; v < len(migrations); v++ {
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		if _, err = tx.Exec(migrations[v]); err == nil {
			_, err = tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", v+1))
		}
		if err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", v+1, err)
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) Setting(ctx context.Context, key string) (string, error) {
	var v string
	err := s.db.QueryRowContext(ctx, "SELECT value FROM settings WHERE key = ?", key).Scan(&v)
	return v, mapErr(err)
}

func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO settings(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value", key, value)
	return err
}

func mapErr(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	var se *sqlite.Error
	if errors.As(err, &se) && strings.Contains(se.Error(), "UNIQUE constraint") {
		return ErrConflict
	}
	return err
}

func affected(res sql.Result, err error) error {
	if err != nil {
		return mapErr(err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	return nil
}
