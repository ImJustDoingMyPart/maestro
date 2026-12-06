# Código y recursos de terceros

Maestro es MIT (ver `LICENSE`). El binario lleva embebido esto, cada uno con su licencia:

| Qué | Dónde | Licencia |
| --- | --- | --- |
| Beer CSS 5.0.3 | `web/static/beercss-5.0.3` | MIT |
| Material Symbols (la fuente de íconos que trae Beer CSS) | `web/static/beercss-5.0.3/*.woff2` | Apache-2.0 |
| Google Sans Flex 5.3.2 | `web/static/fonts/google-sans-flex-5.3.2` | SIL Open Font License 1.1 (`OFL.txt`) |
| Svelte, CodeMirror 6, uPlot, SortableJS (en el bundle de `web/static/gen/app`) | versiones en `web/package-lock.json` | MIT |
| Tailwind CSS, bits-ui, tailwind-variants, cn y tw-animate-css (en el bundle de `web/static/gen/app`) | versiones en `web/package-lock.json` | MIT |
| Componentes de shadcn-svelte, adaptados a la escala de Maestro | `web/src/app/lib/components/ui` | MIT |
| Íconos de Lucide (`@lucide/svelte`, en el bundle) | versión en `web/package-lock.json` | ISC |
| Inter (`@fontsource-variable/inter`, en `web/static/gen/app`) | versión en `web/package-lock.json` | SIL Open Font License 1.1 |
| JetBrains Mono (subconjunto de la JetBrains Mono NL Nerd Font) | `web/src/fuentes` | SIL Open Font License 1.1 (`OFL.txt`) |

Las dependencias de Go están en `go.mod`, cada una con la licencia de su módulo (Apache-2.0, BSD o MIT).

Los logos de los servicios no vienen con Maestro: el hub los baja la primera vez que hacen falta y los guarda al lado de la base. Salen de [dashboard-icons](https://github.com/homarr-labs/dashboard-icons) (Apache-2.0), [selfh.st/icons](https://github.com/selfhst/icons) (CC BY 4.0), [Material Design Icons](https://github.com/Templarian/MaterialDesign) (Pictogrammers Free License) y [Simple Icons](https://github.com/simple-icons/simple-icons) (CC0). Las marcas son de sus dueños.
