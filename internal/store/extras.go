package store

import (
	"context"
	"errors"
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

// Alert says where to tell someone that a server crashed.
type Alert struct {
	ServerID string
	URL      string
	Lang     string
	// Seen is the time of the last crash that was dealt with. It is negative
	// until the server has been looked at once.
	Seen int64
}

func (s *Store) Alerts(ctx context.Context) ([]Alert, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT server_id, url, lang, seen FROM alerts")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Alert
	for rows.Next() {
		var a Alert
		if err := rows.Scan(&a.ServerID, &a.URL, &a.Lang, &a.Seen); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) Alert(ctx context.Context, serverID string) (Alert, error) {
	var a Alert
	err := s.db.QueryRowContext(ctx, "SELECT server_id, url, lang, seen FROM alerts WHERE server_id = ?", serverID).Scan(&a.ServerID, &a.URL, &a.Lang, &a.Seen)
	return a, mapErr(err)
}

// SetAlert replaces the address, or turns alerts off when it is empty.
func (s *Store) SetAlert(ctx context.Context, a Alert) error {
	if a.URL == "" {
		_, err := s.db.ExecContext(ctx, "DELETE FROM alerts WHERE server_id = ?", a.ServerID)
		return err
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO alerts(server_id, url, lang, seen) VALUES(?, ?, ?, ?)
		ON CONFLICT(server_id) DO UPDATE SET url = excluded.url, lang = excluded.lang, seen = excluded.seen`, a.ServerID, a.URL, a.Lang, a.Seen)
	return err
}

// AlertSeen notes a crash as dealt with. It reports false when another look
// already did, or when alerts have been turned off meanwhile.
func (s *Store) AlertSeen(ctx context.Context, serverID string, before, at int64) (bool, error) {
	err := affected(s.db.ExecContext(ctx, "UPDATE alerts SET seen = ? WHERE server_id = ? AND seen = ?", at, serverID, before))
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}
