package store

import (
	"context"
	"database/sql"
	"errors"
)

// Agent da el agente de IA elegido en Ajustes, o "" si no se eligió.
func (s *Store) Agent(ctx context.Context) (string, error) {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM ui_prefs WHERE key = 'agent'`).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// SetAgent guarda el agente elegido.
func (s *Store) SetAgent(ctx context.Context, agent string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO ui_prefs (key, value) VALUES ('agent', ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, agent)
	return err
}
