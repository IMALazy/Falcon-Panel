package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"time"
)

type User struct {
	ID           int64
	Username     string
	PasswordHash string
	Admin        bool
	CreatedAt    time.Time
	TOTP         string // the secret of two-step login; empty while it is off
	TOTPStep     int64  // the time step of the last code that was used
}

const userCols = "u.id, u.username, u.password_hash, u.admin, u.created_at, u.totp, u.totp_step"

type scanner interface{ Scan(...any) error }

func scanUser(r scanner) (User, error) {
	var u User
	var at int64
	err := r.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Admin, &at, &u.TOTP, &u.TOTPStep)
	u.CreatedAt = time.Unix(at, 0)
	return u, mapErr(err)
}

func (s *Store) CountUsers(ctx context.Context) (n int, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM users").Scan(&n)
	return
}

func (s *Store) CreateUser(ctx context.Context, username, hash string, admin bool) (User, error) {
	now := time.Now().Unix()
	res, err := s.db.ExecContext(ctx, "INSERT INTO users(username, password_hash, admin, created_at) VALUES(?, ?, ?, ?)", username, hash, admin, now)
	if err != nil {
		return User{}, mapErr(err)
	}
	id, err := res.LastInsertId()
	return User{ID: id, Username: username, PasswordHash: hash, Admin: admin, CreatedAt: time.Unix(now, 0)}, err
}

// CreateFirstAdmin succeeds only while there are no users, in one statement,
// so two simultaneous setups cannot both win.
func (s *Store) CreateFirstAdmin(ctx context.Context, username, hash string) (User, error) {
	res, err := s.db.ExecContext(ctx, "INSERT INTO users(username, password_hash, admin, created_at) SELECT ?, ?, 1, ? WHERE NOT EXISTS (SELECT 1 FROM users)", username, hash, time.Now().Unix())
	if err := affected(res, err); err == ErrNotFound {
		return User{}, ErrConflict
	} else if err != nil {
		return User{}, err
	}
	return s.UserByName(ctx, username)
}

func (s *Store) UserByName(ctx context.Context, username string) (User, error) {
	return scanUser(s.db.QueryRowContext(ctx, "SELECT "+userCols+" FROM users u WHERE u.username = ?", username))
}

// SetPassword also signs the user out everywhere.
func (s *Store) SetPassword(ctx context.Context, id int64, hash string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, "UPDATE users SET password_hash = ? WHERE id = ?", hash, id)
	if err := affected(res, err); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id = ?", id); err != nil {
		return err
	}
	return tx.Commit()
}

// Only a digest of the token is stored: a leaked database gives no sessions.
func tokenHash(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// Session is one browser that is signed in.
type Session struct {
	ID        string // tells sessions apart, but does not open one
	CreatedAt time.Time
	SeenAt    time.Time
	Address   string
	Agent     string // what the browser calls itself
	ExpiresAt time.Time
}

// SessionID is safe to show: it is part of a digest of the token.
func SessionID(token string) string { return tokenHash(token)[:16] }

const sessionCols = "substr(s.token_hash, 1, 16), s.created_at, s.seen_at, s.address, s.agent, s.expires_at"

func (v *Session) scan(r scanner, more ...any) error {
	var made, seen, exp int64
	err := r.Scan(append(more, &v.ID, &made, &seen, &v.Address, &v.Agent, &exp)...)
	v.CreatedAt, v.SeenAt, v.ExpiresAt = time.Unix(made, 0), time.Unix(seen, 0), time.Unix(exp, 0)
	return mapErr(err)
}

func (s *Store) CreateSession(ctx context.Context, token string, userID int64, v Session) error {
	now := time.Now().Unix()
	if _, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at <= ?", now); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, "INSERT INTO sessions(token_hash, user_id, expires_at, created_at, seen_at, address, agent) VALUES(?, ?, ?, ?, ?, ?, ?)",
		tokenHash(token), userID, v.ExpiresAt.Unix(), now, now, v.Address, v.Agent)
	return err
}

func (s *Store) SessionUser(ctx context.Context, token string) (User, Session, error) {
	row := s.db.QueryRowContext(ctx, "SELECT "+userCols+", "+sessionCols+" FROM sessions s JOIN users u ON u.id = s.user_id WHERE s.token_hash = ? AND s.expires_at > ?", tokenHash(token), time.Now().Unix())
	var v Session
	u, err := scanUser(scanFunc(func(d ...any) error { return v.scan(row, d...) }))
	return u, v, err
}

// Sessions lists where a user is signed in, the latest first.
func (s *Store) Sessions(ctx context.Context, userID int64) ([]Session, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+sessionCols+" FROM sessions s WHERE s.user_id = ? AND s.expires_at > ? ORDER BY s.seen_at DESC, s.created_at DESC", userID, time.Now().Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Session{}
	for rows.Next() {
		var v Session
		if err := v.scan(rows); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// SessionSeen notes when and from where a session was last used.
func (s *Store) SessionSeen(ctx context.Context, token, address, agent string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE sessions SET seen_at = ?, address = ?, agent = ? WHERE token_hash = ?", time.Now().Unix(), address, agent, tokenHash(token))
	return err
}

// EndSession signs one of a user's browsers out, named by its ID.
func (s *Store) EndSession(ctx context.Context, userID int64, id string) error {
	return affected(s.db.ExecContext(ctx, "DELETE FROM sessions WHERE user_id = ? AND substr(token_hash, 1, 16) = ?", userID, id))
}

// EndOtherSessions leaves only the session with this token.
func (s *Store) EndOtherSessions(ctx context.Context, userID int64, token string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE user_id = ? AND token_hash <> ?", userID, tokenHash(token))
	return err
}

func (s *Store) ExtendSession(ctx context.Context, token string, expires time.Time) error {
	_, err := s.db.ExecContext(ctx, "UPDATE sessions SET expires_at = ? WHERE token_hash = ?", expires.Unix(), tokenHash(token))
	return err
}

func (s *Store) DeleteSession(ctx context.Context, token string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE token_hash = ?", tokenHash(token))
	return err
}

type scanFunc func(...any) error

func (f scanFunc) Scan(d ...any) error { return f(d...) }
