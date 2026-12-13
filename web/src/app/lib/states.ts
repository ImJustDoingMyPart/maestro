import { tr } from "./i18n.ts";

// Las palabras de cada estado (State.Label en internal/hub/pages.go).
const labels: Record<string, string> = { up: tr("Up", "Arriba"), degraded: tr("Degraded", "Degradado"), down: tr("Down", "Caído"), stopped: tr("Stopped", "Detenido") };

export const stateLabel = (s: string): string => labels[s] ?? tr("No data", "Sin datos");
