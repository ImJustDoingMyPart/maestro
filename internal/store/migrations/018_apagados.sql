-- "Puede estar apagado" desde la interfaz: el equivalente de
-- maestro.on_demand. La clave es la del servicio, "service:<id>". Pisa a los
-- labels, no al archivo.

CREATE TABLE on_demand (
    key       TEXT    PRIMARY KEY,
    on_demand INTEGER NOT NULL CHECK (on_demand IN (0, 1)),
    at        INTEGER NOT NULL -- ms Unix
) STRICT, WITHOUT ROWID;
