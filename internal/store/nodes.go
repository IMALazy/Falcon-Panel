package store

import (
	"context"
	"crypto/subtle"
	"time"
)

type Node struct {
	ID       string
	Name     string
	Address  string // what players connect to; empty for the panel's own machine
	OS       string
	Arch     string
	Version  string // of Falcon
	LastSeen time.Time
}

const nodeCols = "id, name, address, os, arch, version, last_seen"

func scanNode(r scanner) (Node, error) {
	var n Node
	var at int64
	err := r.Scan(&n.ID, &n.Name, &n.Address, &n.OS, &n.Arch, &n.Version, &at)
	if at > 0 {
		n.LastSeen = time.Unix(at, 0)
	}
	return n, mapErr(err)
}

func (s *Store) Nodes(ctx context.Context) ([]Node, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+nodeCols+" FROM nodes ORDER BY created_at, rowid")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Node{}
	for rows.Next() {
		n, err := scanNode(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *Store) Node(ctx context.Context, id string) (Node, error) {
	return scanNode(s.db.QueryRowContext(ctx, "SELECT "+nodeCols+" FROM nodes WHERE id = ?", id))
}

// CreateJoin allows one machine to join under a name, until expires.
func (s *Store) CreateJoin(ctx context.Context, token, name string, expires time.Time) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM joins WHERE expires_at <= ?", time.Now().Unix()); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, "INSERT INTO joins(token_hash, name, expires_at) VALUES(?, ?, ?)", tokenHash(token), name, expires.Unix())
	return err
}

// Join uses up a token and creates the node, both or neither.
func (s *Store) Join(ctx context.Context, token, secret string, n Node) (Node, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return n, err
	}
	defer tx.Rollback()
	if err := tx.QueryRowContext(ctx, "DELETE FROM joins WHERE token_hash = ? AND expires_at > ? RETURNING name", tokenHash(token), time.Now().Unix()).Scan(&n.Name); err != nil {
		return n, mapErr(err)
	}
	now := time.Now().Unix()
	if _, err := tx.ExecContext(ctx, "INSERT INTO nodes(id, name, created_at, secret_hash, address, os, arch, version, last_seen) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)",
		n.ID, n.Name, now, tokenHash(secret), n.Address, n.OS, n.Arch, n.Version, now); err != nil {
		return n, mapErr(err)
	}
	return n, tx.Commit()
}

// CheckNode reports whether the secret belongs to the node.
func (s *Store) CheckNode(ctx context.Context, id, secret string) (bool, error) {
	var h string
	err := s.db.QueryRowContext(ctx, "SELECT secret_hash FROM nodes WHERE id = ?", id).Scan(&h)
	if mapErr(err) == ErrNotFound || err == nil && h == "" {
		return false, nil
	}
	return subtle.ConstantTimeCompare([]byte(h), []byte(tokenHash(secret))) == 1, err
}

func (s *Store) NodeSeen(ctx context.Context, n Node) error {
	_, err := s.db.ExecContext(ctx, "UPDATE nodes SET os = ?, arch = ?, version = ?, last_seen = ? WHERE id = ?", n.OS, n.Arch, n.Version, time.Now().Unix(), n.ID)
	return err
}

func (s *Store) UpdateNode(ctx context.Context, id, name, address string) error {
	return affected(s.db.ExecContext(ctx, "UPDATE nodes SET name = ?, address = ? WHERE id = ?", name, address, id))
}

// DeleteNode forgets a node and the servers on it. Their files stay there.
func (s *Store) DeleteNode(ctx context.Context, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "DELETE FROM servers WHERE node_id = ?", id); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, "DELETE FROM nodes WHERE id = ?", id)
	if err := affected(res, err); err != nil {
		return err
	}
	return tx.Commit()
}
