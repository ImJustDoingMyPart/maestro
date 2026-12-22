package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Resoluciones de las series, en segundos.
const (
	ResMinute = 60
	Res10Min  = 600
	ResHour   = 3600
)

// rollups son las resoluciones que se calculan sumando minutos.
var rollups = []int{Res10Min, ResHour}

// MetricPoint es un intervalo de una serie.
type MetricPoint struct {
	At       time.Time // comienzo del intervalo
	Avg, Max float64
}

// MetricSum son las muestras de una serie juntadas en un minuto.
type MetricSum struct {
	Sum float64
	N   int64
	Max float64
}

// Add suma una muestra.
func (m *MetricSum) Add(v float64) {
	if m.N == 0 || v > m.Max {
		m.Max = v
	}
	m.Sum += v
	m.N++
}

// AddMinute guarda un minuto entero de todas las series de values, y crea
// las que no existen. Si el minuto ya estaba, suma. Los intervalos de 10
// minutos y de una hora se escriben una sola vez, al cerrarse, sumando sus
// minutos: escribirlos con cada muestra reescribía la base entera varias
// veces por hora.
func (s *Store) AddMinute(ctx context.Context, at time.Time, values map[string]MetricSum) error {
	if len(values) == 0 {
		return nil
	}
	at = at.Truncate(time.Minute)
	return s.inTx(ctx, func(tx *sql.Tx) error {
		prev, err := lastMinute(ctx, tx)
		if err != nil {
			return err
		}
		getID, err := tx.PrepareContext(ctx, `SELECT id FROM metric_series WHERE key = ?`)
		if err != nil {
			return err
		}
		defer getID.Close()
		add, err := tx.PrepareContext(ctx, `
			INSERT INTO metric_points (series, res, at, sum, n, max) VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT (series, res, at) DO UPDATE SET
				sum = sum + excluded.sum, n = n + excluded.n, max = max(max, excluded.max)`)
		if err != nil {
			return err
		}
		defer add.Close()
		for key, v := range values {
			var id int64
			err := getID.QueryRowContext(ctx, key).Scan(&id)
			if errors.Is(err, sql.ErrNoRows) {
				err = tx.QueryRowContext(ctx, `INSERT INTO metric_series (key) VALUES (?) RETURNING id`, key).Scan(&id)
			}
			if err != nil {
				return fmt.Errorf("series %s: %w", key, err)
			}
			if _, err := add.ExecContext(ctx, id, ResMinute, ms(at), v.Sum, v.N, v.Max); err != nil {
				return err
			}
		}
		// Se cierran el intervalo del minuto anterior, si este ya es de
		// otro, y el de este, si llegó tarde a uno ya cerrado.
		newest := at
		if prev.After(at) {
			newest = prev
		}
		for _, res := range rollups {
			open := bucket(newest, res)
			for _, b := range []time.Time{bucket(prev, res), bucket(at, res)} {
				if !prev.IsZero() && b.Before(open) {
					if err := rollup(ctx, tx, res, b); err != nil {
						return err
					}
				}
			}
		}
		return nil
	})
}

func bucket(at time.Time, res int) time.Time {
	return at.Truncate(time.Duration(res) * time.Second)
}

// lastMinute es el último minuto guardado; cero si no hay. Los intervalos
// anteriores al suyo ya están cerrados.
func lastMinute(ctx context.Context, q interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}) (time.Time, error) {
	var at sql.NullInt64
	err := q.QueryRowContext(ctx, `SELECT max(at) FROM metric_points WHERE res = ?`, ResMinute).Scan(&at)
	if err != nil || !at.Valid {
		return time.Time{}, err
	}
	return fromMS(at.Int64), nil
}

// rollup escribe el intervalo de resolución res que empieza en from con la
// suma de sus minutos.
func rollup(ctx context.Context, tx *sql.Tx, res int, from time.Time) error {
	_, err := tx.ExecContext(ctx, `
		INSERT OR REPLACE INTO metric_points (series, res, at, sum, n, max)
		SELECT series, ?, ?, sum(sum), sum(n), max(max) FROM metric_points
		WHERE res = ? AND at >= ? AND at < ? GROUP BY series`,
		res, ms(from), ResMinute, ms(from), ms(from.Add(time.Duration(res)*time.Second)))
	return err
}

// Metrics da los puntos de las series pedidas con resolución res desde
// since, en orden. Las series sin puntos no aparecen en el mapa. El
// intervalo que todavía no se cerró se calcula con los minutos que hay.
func (s *Store) Metrics(ctx context.Context, keys []string, res int, since time.Time) (map[string][]MetricPoint, error) {
	out := map[string][]MetricPoint{}
	if len(keys) == 0 {
		return out, nil
	}
	in := `s.key IN (?` + strings.Repeat(", ?", len(keys)-1) + `)`
	query := `SELECT s.key, p.at, p.sum / p.n, p.max
		FROM metric_points p JOIN metric_series s ON s.id = p.series
		WHERE p.res = ? AND p.at >= ? AND ` + in
	args := []any{res, ms(since)}
	addKeys := func() {
		for _, k := range keys {
			args = append(args, k)
		}
	}
	addKeys()
	if res != ResMinute {
		last, err := lastMinute(ctx, s.db)
		if err != nil {
			return nil, err
		}
		if open := bucket(last, res); !last.IsZero() && !open.Before(since) {
			query += ` AND p.at < ?
				UNION ALL
				SELECT s.key, ?, sum(p.sum) / sum(p.n), max(p.max)
				FROM metric_points p JOIN metric_series s ON s.id = p.series
				WHERE p.res = ? AND p.at >= ? AND ` + in + ` GROUP BY s.key`
			args = append(args, ms(open), ms(open), ResMinute, ms(open))
			addKeys()
		}
	}
	rows, err := s.db.QueryContext(ctx, query+` ORDER BY 1, 2`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			key string
			at  int64
			p   MetricPoint
		)
		if err := rows.Scan(&key, &at, &p.Avg, &p.Max); err != nil {
			return nil, err
		}
		p.At = fromMS(at)
		out[key] = append(out[key], p)
	}
	return out, rows.Err()
}

// MetricKeys da las claves de serie que empiezan con prefix, en orden.
func (s *Store) MetricKeys(ctx context.Context, prefix string) ([]string, error) {
	// Se compara por rango y no con LIKE: las claves pueden tener "_" y
	// "%", que en LIKE son comodines.
	rows, err := s.db.QueryContext(ctx,
		`SELECT key FROM metric_series WHERE key >= ? AND key < ? ORDER BY key`, prefix, prefix+"\U0010FFFF")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// MetricRetention es cuánto se guarda cada resolución. Las series de
// contenedores ("c/…") guardan las horas menos tiempo que las del host y
// los invitados: son muchas más, y para dimensionar el host alcanza con
// las suyas.
type MetricRetention struct {
	Minute, TenMin, Hour, ContainerHour time.Duration
}

// DefaultRetention: un día y algo de minutos (para ver las últimas 24 h
// enteras), dos semanas de 10 min, un año y un mes de horas (90 días para
// contenedores).
var DefaultRetention = MetricRetention{
	Minute: 26 * time.Hour, TenMin: 15 * 24 * time.Hour,
	Hour: 400 * 24 * time.Hour, ContainerHour: 90 * 24 * time.Hour,
}

// CompactMetrics borra los puntos vencidos y las series que se quedaron sin
// puntos (un contenedor que se dio de baja). Dice cuántos puntos borró.
func (s *Store) CompactMetrics(ctx context.Context, now time.Time, r MetricRetention) (int64, error) {
	var n int64
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		// El último intervalo puede haber quedado sin cerrar (el hub estuvo
		// apagado): se escribe antes de borrar sus minutos.
		last, err := lastMinute(ctx, tx)
		if err != nil {
			return err
		}
		if !last.IsZero() {
			for _, res := range rollups {
				if err := rollup(ctx, tx, res, bucket(last, res)); err != nil {
					return err
				}
			}
		}
		for _, d := range []struct {
			res int
			age time.Duration
		}{{ResMinute, r.Minute}, {Res10Min, r.TenMin}, {ResHour, r.Hour}} {
			res, err := tx.ExecContext(ctx, `DELETE FROM metric_points WHERE res = ? AND at < ?`, d.res, ms(now.Add(-d.age)))
			if err != nil {
				return err
			}
			k, _ := res.RowsAffected()
			n += k
		}
		res, err := tx.ExecContext(ctx, `
			DELETE FROM metric_points WHERE res = ? AND at < ?
			AND series IN (SELECT id FROM metric_series WHERE key >= 'c/' AND key < 'c0')`,
			ResHour, ms(now.Add(-r.ContainerHour)))
		if err != nil {
			return err
		}
		k, _ := res.RowsAffected()
		n += k
		_, err = tx.ExecContext(ctx, `
			DELETE FROM metric_series WHERE NOT EXISTS (SELECT 1 FROM metric_points WHERE series = metric_series.id)`)
		return err
	})
	return n, err
}
