# Third-party code and assets

Maestro is MIT (see `LICENSE`). The binary embeds the following, each under its own license:

| What | Where | License |
| --- | --- | --- |
| Svelte, CodeMirror 6, uPlot, SortableJS (in the `web/static/gen/app` bundle) | versions in `web/package-lock.json` | MIT |
| Tailwind CSS, bits-ui, tailwind-variants, cn and tw-animate-css (in the `web/static/gen/app` bundle) | versions in `web/package-lock.json` | MIT |
| shadcn-svelte components, adapted to Maestro's scale | `web/src/app/lib/components/ui` | MIT |
| Lucide icons (`@lucide/svelte`, in the bundle) | version in `web/package-lock.json` | ISC |
| Inter (`@fontsource-variable/inter`, in `web/static/gen/app`) | version in `web/package-lock.json` | SIL Open Font License 1.1 |
| JetBrains Mono (subset of the JetBrains Mono NL Nerd Font) | `web/src/fuentes` | SIL Open Font License 1.1 (`OFL.txt`) |

Go dependencies are listed in `go.mod`, each under its module's license (Apache-2.0, BSD or MIT).

Service logos do not ship with Maestro: the hub downloads them the first time they are needed and stores them next to the database. They come from [dashboard-icons](https://github.com/homarr-labs/dashboard-icons) (Apache-2.0), [selfh.st/icons](https://github.com/selfhst/icons) (CC BY 4.0), [Material Design Icons](https://github.com/Templarian/MaterialDesign) (Pictogrammers Free License) and [Simple Icons](https://github.com/simple-icons/simple-icons) (CC0). Trademarks belong to their owners.
