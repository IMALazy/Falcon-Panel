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

	CPULimit     int    // percent of one core; 0 for no limit
	DiskMB       int    // 0 for no limit
	SleepMinutes int    // without players until it goes to sleep; 0 for never
	Lang         string // in which players are told that it sleeps
	BackupSkip   string // one path or pattern on each line
	MemLimitMB   int    // for everything the server does; 0 for no limit
	Loader       string // version of the mod loader; "" for the recommended one
}

const serverCols = "id, node_id, name, kind, version, memory_mb, port, auto_start, auto_restart, created_at, cpu_limit, disk_mb, sleep_minutes, lang, backup_skip, mem_limit_mb, loader"

func scanServer(r scanner) (Server, error) {
	var v Server
	var at int64
	err := r.Scan(&v.ID, &v.NodeID, &v.Name, &v.Kind, &v.Version, &v.MemoryMB, &v.Port, &v.AutoStart, &v.AutoRestart, &at, &v.CPULimit, &v.DiskMB, &v.SleepMinutes, &v.Lang, &v.BackupSkip, &v.MemLimitMB, &v.Loader)
	v.CreatedAt = time.Unix(at, 0)
	return v, mapErr(err)
}

func (s *Store) EnsureNode(ctx context.Context, id, name string) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO nodes(id, name, created_at) VALUES(?, ?, ?) ON CONFLICT(id) DO NOTHING", id, name, time.Now().Unix())
	return err
}

func (s *Store) CreateServer(ctx context.Context, v Server) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO servers("+serverCols+") VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		v.ID, v.NodeID, v.Name, v.Kind, v.Version, v.MemoryMB, v.Port, v.AutoStart, v.AutoRestart, time.Now().Unix(), v.CPULimit, v.DiskMB, v.SleepMinutes, v.Lang, v.BackupSkip, v.MemLimitMB, v.Loader)
	return mapErr(err)
}

func (s *Store) UpdateServer(ctx context.Context, v Server) error {
	return affected(s.db.ExecContext(ctx, "UPDATE servers SET name = ?, kind = ?, version = ?, memory_mb = ?, port = ?, auto_start = ?, auto_restart = ?, cpu_limit = ?, disk_mb = ?, sleep_minutes = ?, lang = ?, backup_skip = ?, mem_limit_mb = ?, loader = ? WHERE id = ?",
		v.Name, v.Kind, v.Version, v.MemoryMB, v.Port, v.AutoStart, v.AutoRestart, v.CPULimit, v.DiskMB, v.SleepMinutes, v.Lang, v.BackupSkip, v.MemLimitMB, v.Loader, v.ID))
}

// MoveServer says that the server is on another machine now.
func (s *Store) MoveServer(ctx context.Context, id, nodeID string, port int) error {
	return affected(s.db.ExecContext(ctx, "UPDATE servers SET node_id = ?, port = ? WHERE id = ?", nodeID, port, id))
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
