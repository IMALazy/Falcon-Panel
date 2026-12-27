package store

import (
	"context"
	"errors"
	"strings"
)

var ErrInUse = errors.New("still in use")

// DBHost is a MySQL or MariaDB server the admin connected.
type DBHost struct {
	ID       int64
	Name     string
	Address  string // host:port as the panel reaches it
	Public   string // host:port as game servers reach it
	Username string
	Password string
}

const dbHostCols = "id, name, address, public_address, username, password"

func scanDBHost(r scanner) (h DBHost, err error) {
	err = r.Scan(&h.ID, &h.Name, &h.Address, &h.Public, &h.Username, &h.Password)
	return h, mapErr(err)
}

func (s *Store) DBHosts(ctx context.Context) ([]DBHost, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+dbHostCols+" FROM db_hosts ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DBHost{}
	for rows.Next() {
		h, err := scanDBHost(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (s *Store) DBHost(ctx context.Context, id int64) (DBHost, error) {
	return scanDBHost(s.db.QueryRowContext(ctx, "SELECT "+dbHostCols+" FROM db_hosts WHERE id = ?", id))
}

// SaveDBHost adds a host, or changes the one with h's id.
func (s *Store) SaveDBHost(ctx context.Context, h DBHost) error {
	if h.ID == 0 {
		_, err := s.db.ExecContext(ctx, "INSERT INTO db_hosts(name, address, public_address, username, password) VALUES(?, ?, ?, ?, ?)", h.Name, h.Address, h.Public, h.Username, h.Password)
		return err
	}
	return affected(s.db.ExecContext(ctx, "UPDATE db_hosts SET name = ?, address = ?, public_address = ?, username = ?, password = ? WHERE id = ?", h.Name, h.Address, h.Public, h.Username, h.Password, h.ID))
}

// DeleteDBHost refuses while databases on it are listed here.
func (s *Store) DeleteDBHost(ctx context.Context, id int64) error {
	err := affected(s.db.ExecContext(ctx, "DELETE FROM db_hosts WHERE id = ?", id))
	if err != nil && strings.Contains(err.Error(), "FOREIGN KEY constraint") {
		return ErrInUse
	}
	return err
}

type Database struct {
	ID       int64
	ServerID string
	HostID   int64
	Name     string
	Username string
	Password string
}

const databaseCols = "id, server_id, host_id, name, username, password"

func scanDatabase(r scanner) (d Database, err error) {
	err = r.Scan(&d.ID, &d.ServerID, &d.HostID, &d.Name, &d.Username, &d.Password)
	return d, mapErr(err)
}

func (s *Store) Databases(ctx context.Context, serverID string) ([]Database, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+databaseCols+" FROM databases WHERE server_id = ? ORDER BY id", serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Database{}
	for rows.Next() {
		d, err := scanDatabase(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) Database(ctx context.Context, serverID string, id int64) (Database, error) {
	return scanDatabase(s.db.QueryRowContext(ctx, "SELECT "+databaseCols+" FROM databases WHERE id = ? AND server_id = ?", id, serverID))
}

func (s *Store) CreateDatabase(ctx context.Context, d Database) (int64, error) {
	res, err := s.db.ExecContext(ctx, "INSERT INTO databases(server_id, host_id, name, username, password) VALUES(?, ?, ?, ?, ?)", d.ServerID, d.HostID, d.Name, d.Username, d.Password)
	if err != nil {
		return 0, mapErr(err)
	}
	return res.LastInsertId()
}

func (s *Store) SetDatabasePassword(ctx context.Context, id int64, password string) error {
	return affected(s.db.ExecContext(ctx, "UPDATE databases SET password = ? WHERE id = ?", password, id))
}

func (s *Store) DeleteDatabase(ctx context.Context, id int64) error {
	return affected(s.db.ExecContext(ctx, "DELETE FROM databases WHERE id = ?", id))
}
