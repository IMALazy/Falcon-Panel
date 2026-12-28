package store

import (
	"context"
	"time"
)

// ---- two-step login ----

// SetTOTP turns two-step login on with a secret and one-time recovery codes,
// or off when the secret is empty.
func (s *Store) SetTOTP(ctx context.Context, userID int64, secret string, step int64, codes []string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, "UPDATE users SET totp = ?, totp_step = ? WHERE id = ?", secret, step, userID)
	if err := affected(res, err); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM recovery WHERE user_id = ?", userID); err != nil {
		return err
	}
	for _, c := range codes {
		if _, err := tx.ExecContext(ctx, "INSERT INTO recovery(user_id, code_hash) VALUES(?, ?)", userID, tokenHash(c)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// UseTOTP notes the step of a code that was accepted. It reports ErrNotFound
// when that code, or a later one, has been used before.
func (s *Store) UseTOTP(ctx context.Context, userID, step int64) error {
	return affected(s.db.ExecContext(ctx, "UPDATE users SET totp_step = ? WHERE id = ? AND totp_step < ?", step, userID, step))
}

// UseRecovery uses up a recovery code, or reports ErrNotFound.
func (s *Store) UseRecovery(ctx context.Context, userID int64, code string) error {
	return affected(s.db.ExecContext(ctx, "DELETE FROM recovery WHERE user_id = ? AND code_hash = ?", userID, tokenHash(code)))
}

func (s *Store) RecoveryLeft(ctx context.Context, userID int64) (n int, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM recovery WHERE user_id = ?", userID).Scan(&n)
	return
}

// ---- passkeys ----

type Passkey struct {
	ID         int64
	UserID     int64
	Credential string // the browser's name for it, in base64url
	Host       string // works only there
	Name       string
	PublicKey  []byte
	Count      uint32
	CreatedAt  time.Time
	UsedAt     time.Time // zero if never
}

const passkeyCols = "id, user_id, credential, host, name, public_key, count, created_at, used_at"

func scanPasskey(r scanner) (Passkey, error) {
	var k Passkey
	var made, used int64
	err := r.Scan(&k.ID, &k.UserID, &k.Credential, &k.Host, &k.Name, &k.PublicKey, &k.Count, &made, &used)
	k.CreatedAt, k.UsedAt = time.Unix(made, 0), since(used)
	return k, mapErr(err)
}

// since reads a time that may never have been.
func since(at int64) time.Time {
	if at == 0 {
		return time.Time{}
	}
	return time.Unix(at, 0)
}

func (s *Store) Passkeys(ctx context.Context, userID int64) ([]Passkey, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+passkeyCols+" FROM passkeys WHERE user_id = ? ORDER BY id", userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Passkey{}
	for rows.Next() {
		k, err := scanPasskey(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

func (s *Store) PasskeyByCredential(ctx context.Context, credential string) (Passkey, error) {
	return scanPasskey(s.db.QueryRowContext(ctx, "SELECT "+passkeyCols+" FROM passkeys WHERE credential = ?", credential))
}

func (s *Store) AddPasskey(ctx context.Context, k Passkey) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO passkeys(user_id, credential, host, name, public_key, count, created_at) VALUES(?, ?, ?, ?, ?, ?, ?)",
		k.UserID, k.Credential, k.Host, k.Name, k.PublicKey, k.Count, time.Now().Unix())
	return mapErr(err)
}

func (s *Store) PasskeyUsed(ctx context.Context, id int64, count uint32) error {
	_, err := s.db.ExecContext(ctx, "UPDATE passkeys SET used_at = ?, count = ? WHERE id = ?", time.Now().Unix(), count, id)
	return err
}

func (s *Store) DeletePasskey(ctx context.Context, userID, id int64) error {
	return affected(s.db.ExecContext(ctx, "DELETE FROM passkeys WHERE user_id = ? AND id = ?", userID, id))
}

func (s *Store) DeletePasskeys(ctx context.Context, userID int64) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM passkeys WHERE user_id = ?", userID)
	return err
}

// ---- API keys ----

type APIKey struct {
	ID        int64
	UserID    int64
	Name      string
	ReadOnly  bool
	CreatedAt time.Time
	UsedAt    time.Time // zero if never
	ExpiresAt time.Time // zero for never
}

const apiKeyCols = "k.id, k.user_id, k.name, k.read_only, k.created_at, k.used_at, k.expires_at"

func (k *APIKey) scan(r scanner, more ...any) error {
	var made, used, exp int64
	err := r.Scan(append(more, &k.ID, &k.UserID, &k.Name, &k.ReadOnly, &made, &used, &exp)...)
	k.CreatedAt, k.UsedAt, k.ExpiresAt = time.Unix(made, 0), since(used), since(exp)
	return mapErr(err)
}

func (s *Store) APIKeys(ctx context.Context, userID int64) ([]APIKey, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+apiKeyCols+" FROM api_keys k WHERE k.user_id = ? ORDER BY k.id", userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []APIKey{}
	for rows.Next() {
		var k APIKey
		if err := k.scan(rows); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

func (s *Store) CreateAPIKey(ctx context.Context, secret string, k APIKey) (int64, error) {
	var exp int64
	if !k.ExpiresAt.IsZero() {
		exp = k.ExpiresAt.Unix()
	}
	res, err := s.db.ExecContext(ctx, "INSERT INTO api_keys(user_id, name, key_hash, read_only, created_at, expires_at) VALUES(?, ?, ?, ?, ?, ?)",
		k.UserID, k.Name, tokenHash(secret), k.ReadOnly, time.Now().Unix(), exp)
	if err != nil {
		return 0, mapErr(err)
	}
	return res.LastInsertId()
}

// APIKeyUser finds whose key this is, while it is still good.
func (s *Store) APIKeyUser(ctx context.Context, secret string) (User, APIKey, error) {
	row := s.db.QueryRowContext(ctx, "SELECT "+userCols+", "+apiKeyCols+" FROM api_keys k JOIN users u ON u.id = k.user_id WHERE k.key_hash = ? AND (k.expires_at = 0 OR k.expires_at > ?)", tokenHash(secret), time.Now().Unix())
	var k APIKey
	u, err := scanUser(scanFunc(func(d ...any) error { return k.scan(row, d...) }))
	return u, k, err
}

func (s *Store) APIKeyUsed(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, "UPDATE api_keys SET used_at = ? WHERE id = ?", time.Now().Unix(), id)
	return err
}

func (s *Store) DeleteAPIKey(ctx context.Context, userID, id int64) error {
	return affected(s.db.ExecContext(ctx, "DELETE FROM api_keys WHERE user_id = ? AND id = ?", userID, id))
}
