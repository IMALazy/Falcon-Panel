package store

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
)

// Held lists the projects whose version stays as it is on a server, as
// "provider/project".
func (s *Store) Held(ctx context.Context, serverID string) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT provider || '/' || project FROM holds WHERE server_id = ?", serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		out[k] = true
	}
	return out, rows.Err()
}

func (s *Store) Hold(ctx context.Context, serverID, provider, project string, held bool) error {
	q := "DELETE FROM holds WHERE server_id = ? AND provider = ? AND project = ?"
	if held {
		q = "INSERT OR IGNORE INTO holds(server_id, provider, project) VALUES(?, ?, ?)"
	}
	_, err := s.db.ExecContext(ctx, q, serverID, provider, project)
	return err
}

// Alert says where to tell someone about a server, and about what.
type Alert struct {
	ServerID string
	URL      string
	Lang     string
	// Seen is the time of the last crash that was dealt with. It is negative
	// until the server has been looked at once.
	Seen int64
	// Events is a list with commas: "crash", "state" and "schedule".
	Events string
	// State is how the server was at the last look: "up", "down", "lost", or
	// "" before the first one.
	State string
}

func (a Alert) Wants(event string) bool { return slices.Contains(strings.Split(a.Events, ","), event) }

const alertCols = "server_id, url, lang, seen, events, state"

func scanAlert(r scanner) (a Alert, err error) {
	err = r.Scan(&a.ServerID, &a.URL, &a.Lang, &a.Seen, &a.Events, &a.State)
	return a, mapErr(err)
}

func (s *Store) Alerts(ctx context.Context) ([]Alert, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+alertCols+" FROM alerts")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Alert
	for rows.Next() {
		a, err := scanAlert(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) Alert(ctx context.Context, serverID string) (Alert, error) {
	return scanAlert(s.db.QueryRowContext(ctx, "SELECT "+alertCols+" FROM alerts WHERE server_id = ?", serverID))
}

// SetAlert replaces the address, or turns alerts off when it is empty.
func (s *Store) SetAlert(ctx context.Context, a Alert) error {
	if a.URL == "" {
		_, err := s.db.ExecContext(ctx, "DELETE FROM alerts WHERE server_id = ?", a.ServerID)
		return err
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO alerts(server_id, url, lang, seen, events) VALUES(?, ?, ?, ?, ?)
		ON CONFLICT(server_id) DO UPDATE SET url = excluded.url, lang = excluded.lang, seen = excluded.seen, events = excluded.events, state = ''`, a.ServerID, a.URL, a.Lang, a.Seen, a.Events)
	return err
}

// AlertSeen notes a crash as dealt with. It reports false when another look
// already did, or when alerts have been turned off meanwhile.
func (s *Store) AlertSeen(ctx context.Context, serverID string, before, at int64) (bool, error) {
	return once(s.db.ExecContext(ctx, "UPDATE alerts SET seen = ? WHERE server_id = ? AND seen = ?", at, serverID, before))
}

// AlertState notes that a server went up or down, in the same way.
func (s *Store) AlertState(ctx context.Context, serverID, before, now string) (bool, error) {
	return once(s.db.ExecContext(ctx, "UPDATE alerts SET state = ? WHERE server_id = ? AND state = ?", now, serverID, before))
}

func once(res sql.Result, err error) (bool, error) {
	err = affected(res, err)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}
