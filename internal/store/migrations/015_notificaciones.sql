-- Alarmas de hardware y de los agents, para la campanita y Telegram. Una
-- fila es un episodio: se abre al pasar el umbral, level sube de warn a
-- crit si empeora y closed se llena cuando se resuelve. Lo que no tiene
-- duración (sectores malos nuevos) se guarda ya cerrado.

CREATE TABLE alarms (
    id      INTEGER PRIMARY KEY,
    key     TEXT    NOT NULL, -- qué vigila: "temp/pve", "fs/vm//mnt/datos", …
    host    TEXT    NOT NULL,
    kind    TEXT    NOT NULL, -- temp, disk-temp, mem, fs, agent, smart, sectors
    level   TEXT    NOT NULL CHECK (level IN ('warn', 'crit')),
    title   TEXT    NOT NULL,
    detail  TEXT    NOT NULL,
    opened  INTEGER NOT NULL, -- ms Unix
    changed INTEGER NOT NULL, -- última vez que se abrió, subió o cerró
    closed  INTEGER           -- NULL mientras siga activa
) STRICT;

-- Una sola abierta por clave.
CREATE UNIQUE INDEX alarms_open ON alarms (key) WHERE closed IS NULL;
CREATE INDEX alarms_closed ON alarms (closed) WHERE closed IS NOT NULL;

-- Últimos contadores SMART vistos, para notar cuándo suben aunque el hub se
-- reinicie. key es "<host>/<disco>/<atributo>".
CREATE TABLE alarm_counters (
    key   TEXT    PRIMARY KEY,
    value INTEGER NOT NULL
) STRICT, WITHOUT ROWID;
