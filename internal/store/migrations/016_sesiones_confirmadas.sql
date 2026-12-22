-- Sesiones que vencen por falta de uso (last_seen) y que piden la
-- contraseña de nuevo antes de editar o ejecutar un stack (confirmed_at,
-- la última vez que se escribió). Segundos Unix.

ALTER TABLE sessions ADD COLUMN last_seen INTEGER NOT NULL DEFAULT 0;
ALTER TABLE sessions ADD COLUMN confirmed_at INTEGER NOT NULL DEFAULT 0;

-- Las que ya están abiertas cuentan como usadas ahora: actualizar no cierra
-- la sesión de nadie.
UPDATE sessions SET last_seen = unixepoch();
