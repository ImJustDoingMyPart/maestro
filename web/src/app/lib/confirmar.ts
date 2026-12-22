// La contraseña de nuevo antes de editar o ejecutar un stack.
//
// Pasados 15 minutos desde la última vez que se escribió, el hub contesta
// 428 a lo que guarda un archivo o corre una acción. conClave repite el
// pedido después de que Confirmar.svelte (montado en App.svelte) la pide.

import { tr } from "./i18n.ts";

let abrir: (() => Promise<boolean>) | null = null;

// alPedirClave registra quién muestra el diálogo; devuelve con qué soltarlo.
export function alPedirClave(f: () => Promise<boolean>): () => void {
  abrir = f;
  return () => {
    if (abrir === f) abrir = null;
  };
}

// sinConfirmar es el error si se canceló el diálogo.
export const sinConfirmar = (): string => tr("Nothing was done: the password was not confirmed.", "No se hizo nada: no se confirmó la contraseña.");

// conClave hace el pedido y, si el hub pide la contraseña, lo repite cuando
// se confirma. Si se cancela, devuelve null.
export async function conClave(pedir: () => Promise<Response>): Promise<Response | null> {
  const res = await pedir();
  if (res.status !== 428 || !abrir) return res;
  return (await abrir()) ? pedir() : null;
}
