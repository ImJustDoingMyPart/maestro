// Los textos de la interfaz en los dos idiomas: cada uno se escribe donde se
// usa, tr("Services", "Servicios"), igual que en el hub (internal/i18n). El
// idioma lo dice el hub en <html lang>, y cambiarlo recarga la página: por eso
// se lee una sola vez.

export type Lang = "en" | "es";

export let lang: Lang = typeof document !== "undefined" && document.documentElement?.lang === "es" ? "es" : "en";

// setLang es para los tests de Node, que no tienen documento.
export function setLang(l: Lang): void {
  lang = l;
}

export const tr = (en: string, es: string): string => (lang === "es" ? es : en);

// locale es el de las horas y los números: en inglés, 24 horas y día/mes.
export const locale = (): string => (lang === "es" ? "es-AR" : "en-GB");
