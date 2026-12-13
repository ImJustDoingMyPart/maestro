// Navegar sin recarga. El hub sirve el mismo shell en cada URL y App.svelte
// elige la pantalla por la ruta; acá se interceptan los enlaces internos y
// se cambia la URL con history, así pasar de una pantalla a otra monta la
// nueva sin volver a cargar la aplicación ni redibujar el lateral desde
// cero. Lo que no es una pantalla de la aplicación (el login, /export.yaml,
// los logs en crudo) sigue cargando la página entera.

// ruta.n cambia en cada navegación: App.svelte vuelve a montar la pantalla
// cuando cambia (aunque la URL sea la misma, como un clic en la sección
// activa, que la refresca).
import { tr } from "./i18n.ts";

export const ruta = $state({ n: 0 });

let rutas: RegExp[] = [];

// guardias son las preguntas antes de irse: cada una dice si hay algo que
// se perdería (el editor de compose con cambios sin guardar).
const guardias = new Set<() => boolean>();

// guardia registra una y devuelve la función que la quita (para el
// desmontaje de quien la puso).
export function guardia(f: () => boolean): () => void {
  guardias.add(f);
  return () => guardias.delete(f);
}

function puedeIrse(): boolean {
  if (![...guardias].some((g) => g())) return true;
  return confirm(tr("There are unsaved changes. Leave anyway?", "Hay cambios sin guardar. ¿Salir igual?"));
}

// interna dice si la URL es una pantalla de la aplicación.
function interna(url: URL): boolean {
  return url.origin === location.origin && rutas.some((re) => re.test(url.pathname));
}

// actual es la URL de la pantalla montada, para volver a ella si una
// guardia frena el botón Atrás.
let actual = location.href;

// cambiarURL cambia la URL sin cambiar de pantalla (las pestañas de un
// servicio), para que el botón Atrás frenado vuelva a ella.
export function cambiarURL(href: string) {
  history.replaceState(null, "", href);
  actual = location.href;
}

function guardarScroll() {
  history.replaceState({ ...(history.state ?? {}), y: scrollY }, "");
}

// ir lleva a href: sin recarga si es una pantalla de la aplicación, con
// recarga si no.
export function ir(href: string, { reemplazar = false } = {}) {
  const url = new URL(href, location.href);
  if (!interna(url)) {
    location.href = url.href;
    return;
  }
  if (!puedeIrse()) return;
  guardarScroll();
  if (reemplazar) history.replaceState({ y: 0 }, "", url);
  else history.pushState({ y: 0 }, "", url);
  actual = location.href;
  ruta.n++;
  scrollTo(0, 0);
}

// volverAlScroll lleva al scroll guardado cuando la pantalla ya tiene el
// alto para eso: sus datos llegan después de montarla. Si en un segundo y
// medio no lo alcanza, se queda donde llegue.
function volverAlScroll(y: number) {
  const hasta = performance.now() + 1500;
  const paso = () => {
    if (document.documentElement.scrollHeight - innerHeight >= y || performance.now() > hasta) scrollTo(0, y);
    else requestAnimationFrame(paso);
  };
  requestAnimationFrame(paso);
}

// iniciar escucha los clics y el botón Atrás. rutasApp son las rutas que
// App.svelte sabe montar.
export function iniciar(rutasApp: RegExp[]) {
  rutas = rutasApp;
  history.scrollRestoration = "manual";

  // En la fase de burbuja: un enlace que ya maneja su página (las
  // pestañas de un servicio) llama a preventDefault y acá se lo respeta.
  document.addEventListener("click", (e) => {
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    const a = (e.target as Element | null)?.closest?.("a[href]") as HTMLAnchorElement | null;
    if (!a || (a.target && a.target !== "_self") || a.hasAttribute("download")) return;
    const url = new URL(a.href);
    if (!interna(url)) return;
    // Un ancla de la misma página la mueve el navegador.
    if (url.hash && url.pathname === location.pathname && url.search === location.search) return;
    e.preventDefault();
    ir(url.href);
  });

  addEventListener("popstate", (e) => {
    if (!puedeIrse()) {
      history.pushState({ y: scrollY }, "", actual);
      return;
    }
    actual = location.href;
    ruta.n++;
    volverAlScroll((e.state as { y?: number } | null)?.y ?? 0);
  });

  // Recargar o cerrar guarda dónde estaba, para que Atrás vuelva ahí.
  addEventListener("pagehide", guardarScroll);
}
