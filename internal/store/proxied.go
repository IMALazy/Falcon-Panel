package store

import "context"

// Proxied is a server that players reach through a proxy, under a name that
// the proxy knows it by.
type Proxied struct {
	ProxyID, ServerID, Name string
}

func (s *Store) proxied(ctx context.Context, where string, args ...any) ([]Proxied, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT proxy_id, server_id, name FROM proxied "+where+" ORDER BY position", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Proxied{}
	for rows.Next() {
		var v Proxied
		if err := rows.Scan(&v.ProxyID, &v.ServerID, &v.Name); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// AllProxied lists every server behind any proxy.
func (s *Store) AllProxied(ctx context.Context) ([]Proxied, error) { return s.proxied(ctx, "") }

// Behind lists the servers behind one proxy, in the order it tries them.
func (s *Store) Behind(ctx context.Context, proxyID string) ([]Proxied, error) {
	return s.proxied(ctx, "WHERE proxy_id = ?", proxyID)
}

// ProxyOf is the proxy that a server is behind, or "".
func (s *Store) ProxyOf(ctx context.Context, serverID string) (string, error) {
	list, err := s.proxied(ctx, "WHERE server_id = ?", serverID)
	if err != nil || len(list) == 0 {
		return "", err
	}
	return list[0].ProxyID, nil
}

// SetBehind replaces the servers behind a proxy.
func (s *Store) SetBehind(ctx context.Context, proxyID string, list []Proxied) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "DELETE FROM proxied WHERE proxy_id = ?", proxyID); err != nil {
		return err
	}
	for n, v := range list {
		if _, err := tx.ExecContext(ctx, "INSERT INTO proxied(proxy_id, server_id, name, position) VALUES(?, ?, ?, ?)", proxyID, v.ServerID, v.Name, n); err != nil {
			return mapErr(err)
		}
	}
	return tx.Commit()
}
