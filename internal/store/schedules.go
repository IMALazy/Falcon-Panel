package store

import (
	"context"
	"time"
)

type Schedule struct {
	ID        int64
	ServerID  string
	Name      string
	Cron      string
	Action    string // command, start, stop, restart or backup
	Command   string
	Keep      int // automatic backups to keep
	Enabled   bool
	LastRun   time.Time
	LastError string // code; empty when it went well
}

const scheduleCols = "id, server_id, name, cron, action, command, keep, enabled, last_run, last_error"

func scanSchedule(r scanner) (Schedule, error) {
	var v Schedule
	var at int64
	err := r.Scan(&v.ID, &v.ServerID, &v.Name, &v.Cron, &v.Action, &v.Command, &v.Keep, &v.Enabled, &at, &v.LastError)
	if at > 0 {
		v.LastRun = time.Unix(at, 0)
	}
	return v, mapErr(err)
}

// Schedules lists one server's schedules, or all of them for an empty id.
func (s *Store) Schedules(ctx context.Context, serverID string) ([]Schedule, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+scheduleCols+" FROM schedules WHERE (?1 = '' OR server_id = ?1) ORDER BY id", serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Schedule{}
	for rows.Next() {
		v, err := scanSchedule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) Schedule(ctx context.Context, serverID string, id int64) (Schedule, error) {
	return scanSchedule(s.db.QueryRowContext(ctx, "SELECT "+scheduleCols+" FROM schedules WHERE id = ? AND server_id = ?", id, serverID))
}

func (s *Store) CreateSchedule(ctx context.Context, v Schedule) (int64, error) {
	res, err := s.db.ExecContext(ctx, "INSERT INTO schedules(server_id, name, cron, action, command, keep, enabled) VALUES(?, ?, ?, ?, ?, ?, ?)", v.ServerID, v.Name, v.Cron, v.Action, v.Command, v.Keep, v.Enabled)
	if err != nil {
		return 0, mapErr(err)
	}
	return res.LastInsertId()
}

func (s *Store) UpdateSchedule(ctx context.Context, v Schedule) error {
	return affected(s.db.ExecContext(ctx, "UPDATE schedules SET name = ?, cron = ?, action = ?, command = ?, keep = ?, enabled = ? WHERE id = ? AND server_id = ?",
		v.Name, v.Cron, v.Action, v.Command, v.Keep, v.Enabled, v.ID, v.ServerID))
}

func (s *Store) DeleteSchedule(ctx context.Context, serverID string, id int64) error {
	return affected(s.db.ExecContext(ctx, "DELETE FROM schedules WHERE id = ? AND server_id = ?", id, serverID))
}

func (s *Store) ScheduleRan(ctx context.Context, id int64, at time.Time, code string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE schedules SET last_run = ?, last_error = ? WHERE id = ?", at.Unix(), code, id)
	return err
}
