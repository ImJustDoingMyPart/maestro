// Entrada de la interfaz nueva (etapa 12): Tailwind con la escala de
// app.css, componentes de shadcn-svelte y el estilo «Líneas». Convive con
// la de hoy (../main.ts) hasta que reemplace todas sus pantallas: cada una
// tiene su CSS y su plantilla (web/templates/nuevo.html), y el hub sirve
// esta en las rutas /nuevo/….
import { mount } from "svelte";
import "uplot/dist/uPlot.min.css";
import "../../app.css";
import App from "./App.svelte";

// Claro u oscuro según el sistema; el muestrario lo cambia a mano.
const oscuro = matchMedia("(prefers-color-scheme: dark)");
const tema = () => document.documentElement.classList.toggle("dark", oscuro.matches);
tema();
oscuro.addEventListener("change", tema);

const target = document.getElementById("app");
if (target) mount(App, { target });
