// Las palabras de cada estado (State.Label en internal/hub/pages.go).
const labels: Record<string, string> = { up: "Arriba", degraded: "Degradado", down: "Caído", stopped: "Detenido" };

export const stateLabel = (s: string): string => labels[s] ?? "Sin datos";
