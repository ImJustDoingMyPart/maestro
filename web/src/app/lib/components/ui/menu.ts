// La fila y el rótulo de un menú: los comparten el menú de tres puntos
// (dropdown-menu) y la paleta de comandos (command), que se viven como la
// misma familia. Cada uno agrega cómo marca la fila elegida (el foco en el
// menú, data-selected en la paleta).
export const filaMenu =
  "gap-2 rounded-insignia px-2 py-1 text-cuerpo [&_svg:not([class*='size-'])]:size-4 relative flex cursor-default items-center outline-hidden select-none data-disabled:pointer-events-none data-disabled:opacity-50 [&_svg]:pointer-events-none [&_svg]:shrink-0";

export const rotuloMenu = "text-muted-foreground px-2 py-1 text-rotulo font-medio uppercase tracking-rotulo";
