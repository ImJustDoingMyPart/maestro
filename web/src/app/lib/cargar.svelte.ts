// cargar pide los datos de una página de la interfaz de hoy (la misma URL
// con Accept: application/json) y los deja en un estado que la pantalla
// lee. recargar los vuelve a pedir después de una acción.
import { getPage } from "./api.ts";

export interface Carga<T> {
  data: T | null;
  error: string;
  recargar: () => Promise<void>;
}

export function cargar<T>(url: string): Carga<T> {
  const c: Carga<T> = $state({
    data: null,
    error: "",
    recargar: async () => {
      try {
        c.data = (await getPage<T>(url)).data;
        c.error = "";
      } catch (e) {
        c.error = e instanceof Error ? e.message : String(e);
      }
    },
  });
  c.recargar();
  return c;
}
