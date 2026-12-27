package store

import (
	"context"
	"time"
)

type Server struct {
	ID          string
	NodeID      string
	Name        string
	Kind        string
	Version     string
	MemoryMB    int
	Port        int
	AutoStart   bool
	AutoRestart bool
	CreatedAt   time.Time
}

const serverCols = "id, node_id, name, kind, version, memory_mb, port, auto_start, auto_restart, created_at"

func scanServer(r scanner) (Server, error) {
	var v Server
	var at int64
	err := r.Scan(&v.ID, &v.NodeID, &v.Name, &v.Kind, &v.Version, &v.MemoryMB, &v.Port, &v.AutoStart, &v.AutoRestart, &at)
	v.CreatedAt = time.Unix(at, 0)
	return v, mapErr(err)
}

func (s *Store) EnsureNode(ctx context.Context, id, name string) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO nodes(id, name, created_at) VALUES(?, ?, ?) ON CONFLICT(id) DO NOTHING", id, name, time.Now().Unix())
	return err
}

func (s *Store) CreateServer(ctx context.Context, v Server) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO servers("+serverCols+") VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		v.ID, v.NodeID, v.Name, v.Kind, v.Version, v.MemoryMB, v.Port, v.AutoStart, v.AutoRestart, time.Now().Unix())
	return mapErr(err)
}

func (s *Store) UpdateServer(ctx context.Context, v Server) error {
	return affected(s.db.ExecContext(ctx, "UPDATE servers SET name = ?, kind = ?, version = ?, memory_mb = ?, port = ?, auto_start = ?, auto_restart = ? WHERE id = ?",
		v.Name, v.Kind, v.Version, v.MemoryMB, v.Port, v.AutoStart, v.AutoRestart, v.ID))
}

func (s *Store) DeleteServer(ctx context.Context, id string) error {
	return affected(s.db.ExecContext(ctx, "DELETE FROM servers WHERE id = ?", id))
}

func (s *Store) Server(ctx context.Context, id string) (Server, error) {
	return scanServer(s.db.QueryRowContext(ctx, "SELECT "+serverCols+" FROM servers WHERE id = ?", id))
}

func (s *Store) Servers(ctx context.Context) ([]Server, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+serverCols+" FROM servers ORDER BY created_at, rowid")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Server{}
	for rows.Next() {
		v, err := scanServer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
