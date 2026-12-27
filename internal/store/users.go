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
}

const userCols = "u.id, u.username, u.password_hash, u.admin, u.created_at"

type scanner interface{ Scan(...any) error }

func scanUser(r scanner) (User, error) {
	var u User
	var at int64
	err := r.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Admin, &at)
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
	return User{id, username, hash, admin, time.Unix(now, 0)}, err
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

func (s *Store) CreateSession(ctx context.Context, token string, userID int64, expires time.Time) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at <= ?", time.Now().Unix()); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, "INSERT INTO sessions(token_hash, user_id, expires_at) VALUES(?, ?, ?)", tokenHash(token), userID, expires.Unix())
	return err
}

func (s *Store) SessionUser(ctx context.Context, token string) (User, time.Time, error) {
	row := s.db.QueryRowContext(ctx, "SELECT "+userCols+", s.expires_at FROM sessions s JOIN users u ON u.id = s.user_id WHERE s.token_hash = ? AND s.expires_at > ?", tokenHash(token), time.Now().Unix())
	var exp int64
	u, err := scanUser(scanFunc(func(d ...any) error { return row.Scan(append(d, &exp)...) }))
	return u, time.Unix(exp, 0), err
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
