package store

import (
	"context"
	"time"
)

// SetOnDemand guarda si un servicio puede estar apagado sin que sea una
// caída.
func (s *Store) SetOnDemand(ctx context.Context, key string, v bool, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO on_demand (key, on_demand, at) VALUES (?, ?, ?)
		ON CONFLICT (key) DO UPDATE SET on_demand = excluded.on_demand, at = excluded.at`,
		key, v, ms(at))
	return err
}

// OnDemand da lo puesto con SetOnDemand, por clave.
func (s *Store) OnDemand(ctx context.Context) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT key, on_demand FROM on_demand`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var (
			key string
			v   bool
		)
		if err := rows.Scan(&key, &v); err != nil {
			return nil, err
		}
		out[key] = v
	}
	return out, rows.Err()
}
