// celu dice si la ventana es de teléfono (menos de 48 rem, el breakpoint md
// de app.css): las pantallas cambian de disposición, no solo de tamaño
// (lista en vez de tabla, hoja desde abajo en vez de desde la derecha).
const consulta = matchMedia("(max-width: 47.99rem)");

export const celu = $state({ si: consulta.matches });

consulta.addEventListener("change", () => (celu.si = consulta.matches));
