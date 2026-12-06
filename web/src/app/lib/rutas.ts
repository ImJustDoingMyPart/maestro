// nuevo lleva una URL de la interfaz de hoy (/services/…, /stacks/…) a la
// misma pantalla en la nueva, que vive bajo /nuevo hasta reemplazarla. ""
// queda "".
export const nuevo = (u: string | null | undefined): string => (u ? "/nuevo" + u : "");
