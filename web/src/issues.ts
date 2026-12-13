// Problemas de un archivo del editor de Compose: lo que dijo
// `docker compose config` (el error que frena el guardado o los avisos que
// no lo frenan) más lo que se ve sin preguntarle a nadie (tabulaciones en la
// sangría). Cada problema lleva, si se puede ubicar, la línea y el tramo del
// texto, y una explicación en castellano; el mensaje original queda en raw.
//
// Es lógica pura, sin CodeMirror: la prueban los tests de Node.

import { tr } from "./app/lib/i18n.ts";

export type Severity = "error" | "warning";

// Line es un renglón del archivo con su posición en el texto.
export interface Line {
  text: string;
  from: number;
  to: number;
}

// Spot es un tramo del texto, en la línea line (desde 1).
export interface Spot {
  line: number;
  from: number;
  to: number;
}

// Issue es un problema. line, from y to faltan si no se pudo ubicar.
export interface Issue extends Partial<Spot> {
  severity: Severity;
  message: string;
  raw?: string;
  local?: boolean; // lo encontró la revisión local, no compose
}

export interface IssueInput {
  text: string;
  file: string;
  base: string;
  error?: string;
  warnings?: string[];
}

// issuesFor arma la lista de problemas del texto `text` del archivo `file`
// ("compose" o "env", llamado `base` en el disco) a partir de la respuesta
// del check: `error` es la salida de compose si rechazó el archivo, y
// `warnings` los avisos si lo aceptó.
export function issuesFor({ text, file, base, error = "", warnings = [] }: IssueInput): Issue[] {
  const lines = splitLines(text);
  const out = local(lines, file);
  const raws: [Severity, string][] = [];
  if (error) raws.push(["error", error.trim()]);
  for (const w of warnings) raws.push(["warning", w.trim()]);

  for (const [severity, full] of raws) {
    const hint = explain(full, lines);
    const spots = locate(full, lines, file, base);
    // Lo que se muestra del mensaje original: las rutas, solo con el
    // nombre del archivo (la ruta entera ya está arriba del editor).
    const raw = full.replace(/(?:\/[^/\s:]+)+\/([^/\s:]+)/g, "$1");
    if (!spots.length) {
      out.push({ severity, message: hint || firstLine(raw), raw });
      continue;
    }
    for (const s of spots) {
      // La tabulación ya la marca la revisión local, con mejor explicación.
      if (out.some((o) => o.local && o.line === s.line)) continue;
      out.push({ severity, message: hint || firstLine(raw), raw, ...s });
    }
  }
  return out.sort((a, b) => (a.line ?? 0) - (b.line ?? 0));
}

// tabsToSpaces cambia las tabulaciones del principio de cada renglón por
// dos espacios: es lo que se aplica a lo que se pega en el compose.
export function tabsToSpaces(text: string): string {
  return text.replace(/^[ \t]+/gm, (m) => m.replace(/\t/g, "  "));
}

// splitLines devuelve los renglones con su posición en el texto.
function splitLines(text: string): Line[] {
  const out: Line[] = [];
  let from = 0;
  for (const t of text.split("\n")) {
    out.push({ text: t, from, to: from + t.length });
    from += t.length + 1;
  }
  return out;
}

function firstLine(s: string): string {
  return s.split("\n")[0];
}

// spot es el tramo de la línea n (desde 1) sin la sangría.
function spot(lines: Line[], n: number): Spot | null {
  const l = lines[n - 1];
  if (!l) return null;
  const indent = l.text.length - l.text.trimStart().length;
  return { line: n, from: l.from + indent, to: l.to };
}

function local(lines: Line[], file: string): Issue[] {
  if (file !== "compose") return [];
  const out: Issue[] = [];
  lines.forEach((l, i) => {
    const m = /^ *\t[ \t]*/.exec(l.text);
    if (m) {
      out.push({
        severity: "error", local: true, line: i + 1, from: l.from, to: l.from + m[0].length,
        message: tr("There is a tab in the indentation: YAML indentation uses spaces only.", "Hay una tabulación en la sangría: en YAML la sangría va solo con espacios."),
      });
    }
  });
  return out;
}

// explain traduce los mensajes de compose que más aparecen. Si no conoce el
// mensaje, null: se muestra el original.
export function explain(raw: string, lines: Line[] = []): string | null {
  let m: RegExpExecArray | null;
  if ((m = /mapping key "([^"]+)" already defined at line (\d+)/.exec(raw))) {
    return tr(`«${m[1]}» is repeated (also on line ${m[2]}).`, `«${m[1]}» está repetida (también en la línea ${m[2]}).`);
  }
  if ((m = /additional propert(?:y|ies) '([^']+)' not allowed/.exec(raw)) || (m = /\.([^.\s]+) false schema/.exec(raw))) {
    return tr(`«${m[1]}» is not a compose option here. Is it spelled right and indented correctly?`, `«${m[1]}» no es una opción de compose en ese lugar. ¿Está bien escrita y con la sangría correcta?`);
  }
  if ((m = /The "([^"]+)" variable is not set/.exec(raw))) {
    return tr(`«${m[1]}» is neither in .env nor in the environment, so it ends up empty. If the $ is part of the value (a password, say), write it as $$.`, `«${m[1]}» no está en el .env ni en el entorno, así que queda vacía. Si el $ es parte del valor (una contraseña, por ejemplo), escribilo $$.`);
  }
  if (/attribute `version` is obsolete/.test(raw)) {
    return tr("«version» is no longer used and compose ignores it: you can delete it.", "«version» ya no se usa y compose la ignora: se puede borrar.");
  }
  if (/invalid interpolation format/.test(raw)) {
    return tr("There is a $ that compose does not understand (an unclosed ${?). If the $ is part of the value, write it as $$.", "Hay un $ que compose no entiende (¿un ${ sin cerrar?). Si el $ es parte del valor, escribilo $$.");
  }
  if ((m = /service "([^"]+)" has neither an image nor a build/.exec(raw))) {
    return tr(`Service «${m[1]}» has neither image nor build: compose does not know what to run.`, `El servicio «${m[1]}» no tiene image ni build: compose no sabe qué levantar.`);
  }
  if ((m = /refers to undefined (network|volume|secret|config) (\S+?):?(?:\s|$)/.exec(raw))) {
    const kind = ({ network: tr("Network", "La red"), volume: tr("Volume", "El volumen"), secret: tr("Secret", "El secreto"), config: tr("Config", "La config") } as Record<string, string>)[m[1]];
    return tr(`${kind} «${m[2]}» is not declared in the ${m[1]}s section at the bottom.`, `${kind} «${m[2]}» no está declarado en la sección ${m[1]}s del final.`);
  }
  if (/found character that cannot start any token/.test(raw)) {
    const n = lineNumber(raw);
    if (n && /\t/.test(lines[n - 1]?.text || "")) return tr("There is a tab: YAML indentation uses spaces only.", "Hay una tabulación: en YAML la sangría va solo con espacios.");
    return tr("There is a character that cannot go there (a tab, or an @ or ` at the start of a value? Put it in quotes).", "Hay un carácter que no puede ir ahí (¿una tabulación, o un @ o ` al principio de un valor? Ponelo entre comillas).");
  }
  if (/did not find expected key/.test(raw)) {
    return tr("The indentation does not match the lines above.", "La sangría no coincide con la de las líneas de arriba.");
  }
  if (/did not find expected '-' indicator/.test(raw)) {
    return tr("The list indentation does not match: every item starts with «- » at the same column.", "La sangría de la lista no coincide: cada elemento empieza con «- » a la misma altura.");
  }
  if (/mapping values are not allowed/.test(raw)) {
    return tr("There is a «: » inside a value: put the value in quotes.", "Hay un «: » dentro de un valor: poné el valor entre comillas.");
  }
  if (/could not find expected ':'/.test(raw)) {
    return tr("The «:» after the key is missing.", "Falta el «:» después de la clave.");
  }
  if (/key cannot contain a space/.test(raw)) {
    return tr("The variable name cannot contain spaces.", "El nombre de la variable no puede tener espacios.");
  }
  if (/unexpected character .* in variable name/.test(raw)) {
    return tr("The variable name has a character that is not allowed: only letters, numbers and _.", "El nombre de la variable tiene un carácter que no va: solo letras, números y _.");
  }
  return null;
}

// lineNumber saca la línea de un mensaje del parser de YAML o del .env: "at
// L4.C20" o "at L2.C3-L4.C4" (el error está al final del tramo), o "line 4:"
// (el último, porque viene anidado: "line 1: line 4: mapping key...").
function lineNumber(raw: string): number {
  let m: RegExpExecArray | null = /\bat L(\d+)\.C\d+(?:-L(\d+)\.C\d+)?/.exec(raw);
  if (m) return Number(m[2] || m[1]);
  let n = 0;
  for (m of raw.matchAll(/\bline (\d+):/g)) n = Number(m[1]);
  return n;
}

// locate ubica el problema en el texto. Devuelve [] si no se puede: el
// mensaje habla de otro archivo, o no dice dónde.
function locate(raw: string, lines: Line[], file: string, base: string): Spot[] {
  // Si nombra un archivo y no es este, el problema está en el otro (un
  // .env roto que el compose usa, por ejemplo).
  const named = /(?:failed to (?:parse|read)|validating) ([^\s:]+):/.exec(raw) || /^([^\s:]+): the attribute/.exec(raw);
  if (named && named[1].split("/").pop() !== base) return [];

  const n = lineNumber(raw);
  if (n) return [spot(lines, n)].filter(Boolean) as Spot[];
  if (file !== "compose") return [];

  let m: RegExpExecArray | null;
  if ((m = /The "([^"]+)" variable is not set/.exec(raw))) return varRefs(lines, m[1]);
  if (/attribute `version`/.test(raw)) return pathSpot(lines, ["version"]);
  if ((m = /\b((?:services|networks|volumes|configs|secrets)(?:\.[^\s.:]+)+)/.exec(raw))) {
    const segs = m[1].replace(/\.$/, "").split(".");
    const extra = /additional propert(?:y|ies) '([^']+)'/.exec(raw);
    if (extra) segs.push(extra[1]);
    return pathSpot(lines, segs);
  }
  if ((m = /service "([^"]+)"/.exec(raw))) return pathSpot(lines, ["services", m[1]]);
  return [];
}

// varRefs marca cada $VAR y ${VAR} del texto que no esté escapado con $$.
// ${VAR:-x} y compañía no: con valor por defecto compose no avisa.
function varRefs(lines: Line[], name: string): Spot[] {
  const esc = name.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  const re = new RegExp(`\\$+(?:\\{${esc}\\}|${esc}(?![A-Za-z0-9_]))`, "g");
  const out: Spot[] = [];
  lines.forEach((l, i) => {
    for (const m of l.text.matchAll(re)) {
      const dollars = /^\$+/.exec(m[0])![0].length;
      if (dollars % 2 === 0) continue; // $$VAR es un $ literal
      out.push({ line: i + 1, from: l.from + m.index + dollars - 1, to: l.from + m.index + m[0].length });
    }
  });
  return out;
}

// pathSpot busca la clave más profunda de segs (services.web.ports...) que
// exista en el YAML, mirando la sangría. Los índices de lista ([1], 0) se
// saltean: queda marcada la clave de la lista.
export function pathSpot(lines: Line[], segs: string[]): Spot[] {
  segs = segs.filter((s) => !/^\[?\d+\]?$/.test(s));
  const stack: { indent: number; key: string }[] = []; // claves abiertas
  let best = 0, bestDepth = 0;
  lines.forEach((l, i) => {
    const m = /^(\s*(?:-\s+)?)(["']?)([^\s"'#:][^#:]*?)\2\s*:(?:\s|$)/.exec(l.text);
    if (!m) return;
    const indent = m[1].length;
    while (stack.length && stack[stack.length - 1].indent >= indent) stack.pop();
    stack.push({ indent, key: m[3] });
    if (stack.length > segs.length || stack.length <= bestDepth) return;
    if (stack.every((s, j) => s.key === segs[j])) {
      best = i + 1;
      bestDepth = stack.length;
    }
  });
  return best ? [spot(lines, best)!] : [];
}
