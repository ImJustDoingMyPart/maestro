package store

import (
	"context"
	"database/sql"
	"errors"
)

// Language da el idioma elegido desde la interfaz, o "" si no se eligió.
func (s *Store) Language(ctx context.Context) (string, error) {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM ui_prefs WHERE key = 'language'`).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// SetLanguage guarda el idioma elegido desde la interfaz.
func (s *Store) SetLanguage(ctx context.Context, lang string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO ui_prefs (key, value) VALUES ('language', ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, lang)
	return err
}
