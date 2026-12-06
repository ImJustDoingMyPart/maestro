// Entrada de la interfaz: Tailwind con la escala de app.css, componentes de
// shadcn-svelte y el estilo «Líneas». La plantilla es web/templates/app.html.
import { mount } from "svelte";
import "uplot/dist/uPlot.min.css";
import "../app.css";
import "./lib/logos.ts";
import App from "./App.svelte";

// Claro u oscuro según el sistema; el muestrario lo cambia a mano.
const oscuro = matchMedia("(prefers-color-scheme: dark)");
const tema = () => document.documentElement.classList.toggle("dark", oscuro.matches);
tema();
oscuro.addEventListener("change", tema);

const target = document.getElementById("app");
if (target) mount(App, { target });
