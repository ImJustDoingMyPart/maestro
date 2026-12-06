// Horas en la zona del navegador (el hub corre en UTC).

const timeFmt = new Intl.DateTimeFormat("es-AR", { hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false });
const dateTimeFmt = new Intl.DateTimeFormat("es-AR", { day: "2-digit", month: "2-digit", hour: "2-digit", minute: "2-digit", hour12: false });

function valid(t: string | number | Date | null | undefined): Date | null {
  if (!t || String(t).startsWith("0001-")) return null;
  const d = new Date(t);
  return isNaN(d as unknown as number) ? null : d;
}

// time da "15:04:05"; "" si no hay hora.
export function time(t: string | null | undefined): string {
  const d = valid(t);
  return d ? timeFmt.format(d) : "";
}

// dateTime da "02/01 15:04"; "" si no hay hora.
export function dateTime(t: string | null | undefined): string {
  const d = valid(t);
  return d ? dateTimeFmt.format(d) : "";
}

// cpu da "12,4 %" (porcentaje de un núcleo, como docker stats); "—" sin
// medición.
const decimal = new Intl.NumberFormat("es-AR", { maximumFractionDigits: 1 });
export const cpu = (v: number | null | undefined): string => (v == null ? "—" : decimal.format(v) + " %");

// bytes da "512 MiB" o "2,1 GiB"; "—" sin medición.
export function bytes(v: number | null | undefined): string {
  if (v == null) return "—";
  const mib = v / 2 ** 20;
  return mib < 1024 ? Math.round(mib) + " MiB" : decimal.format(mib / 1024) + " GiB";
}

export const plural = (n: number, one: string, many: string): string => n + " " + (n === 1 ? one : many);

// logoDe pasa el logo de las páginas de hoy (icons.Ref, con mayúsculas) al
// de /api/portada, que es el que dibuja Sigla.
export function logoDe(r: { Src: string; SrcDark: string; Mono: boolean } | null | undefined): { src: string; srcDark: string; mono: boolean } | null {
  return r ? { src: r.Src, srcDark: r.SrcDark, mono: r.Mono } : null;
}
