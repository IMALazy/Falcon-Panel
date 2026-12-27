package store

import (
	"context"
	"errors"
	"strings"
	"time"
)

var ErrLastAdmin = errors.New("the last admin must stay")

func (s *Store) Users(ctx context.Context) ([]User, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+userCols+" FROM users u ORDER BY u.username")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) User(ctx context.Context, id int64) (User, error) {
	return scanUser(s.db.QueryRowContext(ctx, "SELECT "+userCols+" FROM users u WHERE u.id = ?", id))
}

// SetAdmin and DeleteUser check for the last admin inside the statement, so
// two admins demoting each other cannot leave nobody in charge.
const otherAdmin = " AND (admin = 0 OR (SELECT COUNT(*) FROM users WHERE admin = 1) > 1)"

func (s *Store) SetAdmin(ctx context.Context, id int64, admin bool) error {
	q := "UPDATE users SET admin = ? WHERE id = ?"
	if !admin {
		q += otherAdmin
	}
	return s.unlessLastAdmin(ctx, id, q, admin, id)
}

func (s *Store) DeleteUser(ctx context.Context, id int64) error {
	return s.unlessLastAdmin(ctx, id, "DELETE FROM users WHERE id = ?"+otherAdmin, id)
}

func (s *Store) unlessLastAdmin(ctx context.Context, id int64, q string, args ...any) error {
	res, err := s.db.ExecContext(ctx, q, args...)
	if err := affected(res, err); err != ErrNotFound {
		return err
	}
	if _, err := s.User(ctx, id); err != nil {
		return err
	}
	return ErrLastAdmin
}

// Access lists what one user may do on each server they can see.
func (s *Store) Access(ctx context.Context, userID int64) (map[string][]string, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT server_id, perms FROM access WHERE user_id = ?", userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var id, perms string
		if err := rows.Scan(&id, &perms); err != nil {
			return nil, err
		}
		out[id] = strings.Split(perms, ",")
	}
	return out, rows.Err()
}

type Grant struct {
	UserID   int64
	Username string
	Perms    []string
}

func (s *Store) Grants(ctx context.Context, serverID string) ([]Grant, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT u.id, u.username, a.perms FROM access a JOIN users u ON u.id = a.user_id WHERE a.server_id = ? ORDER BY u.username", serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Grant{}
	for rows.Next() {
		var g Grant
		var perms string
		if err := rows.Scan(&g.UserID, &g.Username, &perms); err != nil {
			return nil, err
		}
		g.Perms = strings.Split(perms, ",")
		out = append(out, g)
	}
	return out, rows.Err()
}

// SetAccess replaces a user's permissions on a server; none removes access.
func (s *Store) SetAccess(ctx context.Context, serverID string, userID int64, perms []string) error {
	if len(perms) == 0 {
		_, err := s.db.ExecContext(ctx, "DELETE FROM access WHERE server_id = ? AND user_id = ?", serverID, userID)
		return err
	}
	_, err := s.db.ExecContext(ctx, "INSERT INTO access(server_id, user_id, perms) VALUES(?, ?, ?) ON CONFLICT(server_id, user_id) DO UPDATE SET perms = excluded.perms", serverID, userID, strings.Join(perms, ","))
	return err
}

type Activity struct {
	ID         int64
	At         time.Time
	Username   string // empty when Falcon did it by itself
	ServerID   string
	ServerName string
	Action     string
	Detail     string
}

const keepActivity = 20000

func (s *Store) AddActivity(ctx context.Context, a Activity) error {
	res, err := s.db.ExecContext(ctx, "INSERT INTO activity(at, username, server_id, server_name, action, detail) VALUES(?, ?, ?, ?, ?, ?)",
		time.Now().Unix(), a.Username, a.ServerID, a.ServerName, a.Action, a.Detail)
	if err != nil {
		return err
	}
	if id, _ := res.LastInsertId(); id%100 == 0 {
		_, err = s.db.ExecContext(ctx, "DELETE FROM activity WHERE id <= ?", id-keepActivity)
	}
	return err
}

// Activities returns entries older than before (0 for the newest). An empty
// serverID means all servers.
func (s *Store) Activities(ctx context.Context, serverID string, before int64, limit int) ([]Activity, error) {
	q, args := "SELECT id, at, username, server_id, server_name, action, detail FROM activity WHERE 1", []any{}
	if serverID != "" {
		q, args = q+" AND server_id = ?", append(args, serverID)
	}
	if before > 0 {
		q, args = q+" AND id < ?", append(args, before)
	}
	rows, err := s.db.QueryContext(ctx, q+" ORDER BY id DESC LIMIT ?", append(args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Activity{}
	for rows.Next() {
		var a Activity
		var at int64
		if err := rows.Scan(&a.ID, &at, &a.Username, &a.ServerID, &a.ServerName, &a.Action, &a.Detail); err != nil {
			return nil, err
		}
		a.At = time.Unix(at, 0)
		out = append(out, a)
	}
	return out, rows.Err()
}
