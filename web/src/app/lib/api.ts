// Pedidos al hub.
//
// Las páginas de la aplicación están en la misma URL como HTML (el shell) y
// como JSON (sus datos): getPage pide el JSON con Accept. Las acciones usan
// los mismos formularios de siempre (POST con campos): el hub responde con
// una redirección, que acá no se sigue y cuenta como que salió bien; un
// error trae el texto en el cuerpo (400, 409) o, en los formularios de la
// aplicación, JSON.

import { tr } from "./i18n.ts";
import { conClave, sinConfirmar } from "./confirmar.ts";
import type { ApiPortada } from "./api.gen.ts";

// Page es lo que devuelve getPage.
export interface Page<T> {
  status: number;
  data: T;
  moved: string; // la URL final si el hub redirigió; "" si no
}

// Fields son los campos de un formulario: un valor, varios o ninguno.
export type Fields = Record<string, string | number | boolean | (string | number)[] | null | undefined>;

// Submitted es el resultado de submit. data es el JSON de la respuesta si
// lo hubo; error, el texto para mostrar si no salió bien.
export interface Submitted<T = unknown> {
  ok: boolean;
  status: number;
  data?: T | null;
  error?: string;
}

const sessionExpired = (): string => tr("session expired", "sesión vencida");

// loginGone manda al login si la sesión venció (el hub redirige a /login).
function loginGone(res: Response): boolean {
  if (res.redirected && new URL(res.url).pathname === "/login") {
    location.href = "/login";
    return true;
  }
  return false;
}

// getPage pide los datos de una página, que el que llama tipa con T (la
// parte de PageData que usa). Si la respuesta no es JSON, tira un error.
export async function getPage<T>(url: string, signal?: AbortSignal): Promise<Page<T>> {
  const res = await fetch(url, { headers: { Accept: "application/json" }, credentials: "same-origin", signal });
  if (loginGone(res)) throw new Error(sessionExpired());
  const type = res.headers.get("Content-Type") || "";
  if (!type.includes("application/json")) {
    if (!res.ok) throw new Error(tr("The hub answered ", "El hub respondió ") + res.status + ".");
    throw new Error(tr("The hub did not answer with data: did the session expire?", "El hub no respondió con datos: ¿la sesión venció?"));
  }
  const final = new URL(res.url);
  return { status: res.status, data: (await res.json()) as T, moved: res.redirected ? final.pathname + final.search : "" };
}

// getJSON pide un JSON cualquiera (la portada, la búsqueda de íconos).
export async function getJSON<T>(url: string, signal?: AbortSignal): Promise<T> {
  const res = await fetch(url, { credentials: "same-origin", signal });
  if (loginGone(res)) throw new Error(sessionExpired());
  if (!res.ok) throw new Error(tr("The hub answered ", "El hub respondió ") + res.status + ".");
  return res.json();
}

// getPortada se queda por compatibilidad con la portada.
export function getPortada(): Promise<ApiPortada> {
  return getJSON<ApiPortada>("/api/portada").catch((e: Error) => {
    throw new Error(e.message === sessionExpired() ? e.message : tr("Could not read the home page.", "No se pudo leer la portada."));
  });
}

function formBody(fields: Fields): URLSearchParams {
  const body = new URLSearchParams();
  for (const [k, v] of Object.entries(fields)) {
    if (Array.isArray(v)) v.forEach((x) => body.append(k, x as string));
    else if (v !== undefined && v !== null) body.append(k, v as string);
  }
  return body;
}

// post manda un formulario. Devuelve "" si salió bien o el texto del error.
export async function post(url: string, fields: Fields | FormData): Promise<string> {
  const r = await submit(url, fields);
  return r.ok ? "" : r.error!;
}

// submit manda un formulario y devuelve {ok, status, data, error}: data es
// el JSON de la respuesta si lo hubo (un formulario con errores de
// validación vuelve con sus datos y los errores).
export async function submit<T = unknown>(url: string, fields: Fields | FormData): Promise<Submitted<T>> {
  let res: Response | null;
  try {
    res = await conClave(() => fetch(url, {
      method: "POST",
      body: fields instanceof FormData ? new URLSearchParams(fields as unknown as Record<string, string>) : formBody(fields),
      headers: { Accept: "application/json" },
      credentials: "same-origin",
      redirect: "manual",
    }));
  } catch {
    return { ok: false, status: 0, error: tr("No connection to the hub.", "Sin conexión con el hub.") };
  }
  if (!res) return { ok: false, status: 428, error: sinConfirmar() };
  if (res.type === "opaqueredirect" || res.ok) {
    let data: T | null = null;
    if ((res.headers.get("Content-Type") || "").includes("application/json")) data = await res.json().catch(() => null);
    return { ok: true, status: res.status, data };
  }
  const type = res.headers.get("Content-Type") || "";
  if (type.includes("application/json")) {
    const data = await res.json().catch(() => null);
    return { ok: false, status: res.status, data, error: data?.error || tr("Could not save.", "No se pudo guardar.") };
  }
  return { ok: false, status: res.status, error: (await res.text()).trim() || tr("Could not save.", "No se pudo guardar.") };
}
