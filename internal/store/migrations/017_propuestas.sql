-- Cambios que propone un agente de IA por el MCP y que una persona aprueba.
-- El compose no se guarda: ops son los reemplazos línea por línea, que solo
-- tocan líneas sin secretos, y con los hash alcanza para aplicarlos y para
-- deshacerlos sobre el archivo del que salieron. diff y output van
-- censurados. Las horas son ms Unix.

CREATE TABLE proposals (
    id          INTEGER PRIMARY KEY AUTOINCREMENT, -- un número nunca nombra a dos
    host        TEXT    NOT NULL,
    project     TEXT    NOT NULL,
    service     TEXT    NOT NULL, -- el servicio que el agente quiere arreglar
    kind        TEXT    NOT NULL CHECK (kind IN ('change', 'up', 'restart')),
    state       TEXT    NOT NULL CHECK (state IN (
        'pending', 'applying', 'verifying', 'reverting',
        'resolved', 'unrecovered', 'reverted', 'rejected', 'expired', 'failed')),
    reason      TEXT    NOT NULL, -- escritos por el agente
    evidence    TEXT    NOT NULL,
    unverified  TEXT    NOT NULL, -- JSON: líneas de evidence que Maestro no encontró en los informes
    base_hash   TEXT    NOT NULL, -- el compose para el que se propuso
    env_hash    TEXT    NOT NULL, -- el .env con el que se validó; '' si no hay
    result_hash TEXT    NOT NULL, -- cómo queda; '' si no cambia el archivo
    ops         TEXT    NOT NULL, -- JSON de []proposal.Op
    services    TEXT    NOT NULL, -- JSON: los servicios del compose que cambian
    diff        TEXT    NOT NULL,
    risks       TEXT    NOT NULL, -- JSON de []proposal.Risk
    warnings    TEXT    NOT NULL, -- JSON: avisos de docker compose config
    created     INTEGER NOT NULL,
    changed     INTEGER NOT NULL, -- último cambio de estado
    applied     INTEGER,          -- cuándo terminó la acción: desde ahí se comprueba
    watch       TEXT    NOT NULL DEFAULT '[]', -- JSON: qué servicios tienen que quedar bien
    written     INTEGER NOT NULL DEFAULT 0,    -- 1: el archivo quedó cambiado y se puede volver atrás
    commit_hash TEXT    NOT NULL DEFAULT '',
    detail      TEXT    NOT NULL DEFAULT '',   -- por qué terminó así; en una rechazada, lo que escribió la persona
    output      TEXT    NOT NULL DEFAULT ''    -- el final de la salida del último comando
) STRICT;

-- Una sola abierta por stack.
CREATE UNIQUE INDEX proposals_open ON proposals (host, project)
    WHERE state IN ('pending', 'applying', 'verifying', 'reverting');
CREATE INDEX proposals_changed ON proposals (changed);
