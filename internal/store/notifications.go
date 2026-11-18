package store

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"time"
)

// Alarm es un episodio de una alarma. Closed es cero mientras siga activa.
type Alarm struct {
	ID      int64
	Key     string
	Host    string
	Kind    string
	Level   string // "warn" o "crit"
	Title   string
	Detail  string
	Opened  time.Time
	Changed time.Time
	Closed  time.Time
}

// AddAlarm guarda una alarma y devuelve su ID.
func (s *Store) AddAlarm(ctx context.Context, a Alarm) (int64, error) {
	var closed sql.NullInt64
	if !a.Closed.IsZero() {
		closed = sql.NullInt64{Int64: ms(a.Closed), Valid: true}
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO alarms (key, host, kind, level, title, detail, opened, changed, closed)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.Key, a.Host, a.Kind, a.Level, a.Title, a.Detail, ms(a.Opened), ms(a.Changed), closed)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// RaiseAlarm cambia el nivel y el detalle de una alarma abierta.
func (s *Store) RaiseAlarm(ctx context.Context, id int64, level, detail string, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE alarms SET level = ?, detail = ?, changed = ? WHERE id = ?`,
		level, detail, ms(at), id)
	return err
}

// CloseAlarm da por resuelta una alarma.
func (s *Store) CloseAlarm(ctx context.Context, id int64, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE alarms SET closed = ?, changed = ? WHERE id = ?`, ms(at), ms(at), id)
	return err
}

func scanAlarms(rows *sql.Rows) ([]Alarm, error) {
	defer rows.Close()
	var out []Alarm
	for rows.Next() {
		var (
			a               Alarm
			opened, changed int64
			closed          sql.NullInt64
		)
		if err := rows.Scan(&a.ID, &a.Key, &a.Host, &a.Kind, &a.Level, &a.Title, &a.Detail, &opened, &changed, &closed); err != nil {
			return nil, err
		}
		a.Opened, a.Changed = fromMS(opened), fromMS(changed)
		if closed.Valid {
			a.Closed = fromMS(closed.Int64)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

const alarmColumns = `id, key, host, kind, level, title, detail, opened, changed, closed`

// OpenAlarms da las alarmas activas.
func (s *Store) OpenAlarms(ctx context.Context) ([]Alarm, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+alarmColumns+` FROM alarms WHERE closed IS NULL ORDER BY id`)
	if err != nil {
		return nil, err
	}
	return scanAlarms(rows)
}

// ClosedAlarms da las alarmas ya cerradas desde since, de la más nueva a la
// más vieja, como mucho limit.
func (s *Store) ClosedAlarms(ctx context.Context, since time.Time, limit int) ([]Alarm, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+alarmColumns+` FROM alarms WHERE closed >= ?
		ORDER BY closed DESC, id DESC LIMIT ?`, ms(since), limit)
	if err != nil {
		return nil, err
	}
	return scanAlarms(rows)
}

// DeleteClosedAlarms borra las cerradas antes de before.
func (s *Store) DeleteClosedAlarms(ctx context.Context, before time.Time) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM alarms WHERE closed < ?`, ms(before))
	return err
}

// AlarmCounters da los últimos contadores SMART vistos.
func (s *Store) AlarmCounters(ctx context.Context) (map[string]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT key, value FROM alarm_counters`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var (
			key string
			v   int64
		)
		if err := rows.Scan(&key, &v); err != nil {
			return nil, err
		}
		out[key] = v
	}
	return out, rows.Err()
}

// SetAlarmCounter guarda un contador SMART.
func (s *Store) SetAlarmCounter(ctx context.Context, key string, v int64) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO alarm_counters (key, value) VALUES (?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, v)
	return err
}

// StateChanges da las entradas y salidas de Caído desde since, de la más
// nueva a la más vieja, como mucho limit: lo mismo que avisa Telegram, antes
// de mirar si el servicio tiene los avisos prendidos.
func (s *Store) StateChanges(ctx context.Context, since time.Time, limit int) ([]StateEvent, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, service, at, from_state, to_state, reason FROM state_events
		WHERE at >= ? AND (to_state = 'down') != (from_state = 'down')
		ORDER BY at DESC, id DESC LIMIT ?`, ms(since), limit)
	if err != nil {
		return nil, err
	}
	return scanEvents(rows)
}

const seenKey = "notifications_seen"

// NotificationsSeen da hasta cuándo se leyeron las notificaciones; cero si
// nunca se abrieron.
func (s *Store) NotificationsSeen(ctx context.Context) (time.Time, error) {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM ui_prefs WHERE key = ?`, seenKey).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return time.Time{}, err
	}
	return fromMS(n), nil
}

// SetNotificationsSeen marca como leído hasta at. Nunca retrocede: dos
// pestañas abiertas no se pisan.
func (s *Store) SetNotificationsSeen(ctx context.Context, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO ui_prefs (key, value) VALUES (?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value
		WHERE CAST(ui_prefs.value AS INTEGER) < CAST(excluded.value AS INTEGER)`,
		seenKey, strconv.FormatInt(ms(at), 10))
	return err
}
