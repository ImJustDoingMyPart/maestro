<!--
  Un gráfico de series de tiempo (web/src/charts.ts, con uPlot, que se
  carga aparte la primera vez). spec es un chartSpec de
  internal/hub/hardware.go. Con alternar, el ojo del modo edición.
-->
<script lang="ts">
  import { tr } from "$lib/i18n.ts";
  import GripVertical from "@lucide/svelte/icons/grip-vertical";
  import type { ChartSpec } from "$lib/api.gen.ts";
  import { cn } from "$lib/utils.ts";
  import Ojo from "./Ojo.svelte";

  let { spec, alternar, editando = false }: { spec: ChartSpec; alternar?: () => void; editando?: boolean } = $props();

  // El gráfico se vuelve a pedir cuando cambian las series; un refresco
  // con las mismas no lo toca.
  function grafico(node: HTMLElement, _series: string) {
    let inst: { update(): void; destroy(): void } | null = null;
    let muerto = false;
    import("../../../charts.ts").then((m) => {
      if (!muerto) inst = m.mountChart(node);
    });
    return {
      update: () => inst?.update(),
      destroy: () => {
        muerto = true;
        inst?.destroy();
      },
    };
  }
</script>

<article
  class={cn("bg-card ring-border flex min-w-0 flex-col gap-3 rounded-caja p-4 ring-1", spec.hidden && editando && "opacity-50", spec.hidden && !editando && "hidden")}
  data-chart
  data-unit={spec.unit}
  data-stack={spec.stack ? "" : undefined}
  data-series={spec.series}
  data-hw-item={spec.id || undefined}
  use:grafico={spec.series}
>
  <div class="flex items-baseline justify-between gap-4">
    {#if editando && spec.id}<span data-manija class="text-muted-foreground -ms-2 cursor-grab touch-none self-center [&_svg]:size-4" title={tr("Drag to sort", "Arrastrar para ordenar")}><GripVertical /></span>{/if}
    <h3 class="font-medio">{spec.title}</h3>
    <span class="text-muted-foreground ms-auto text-chico tabular-nums" data-chart-now></span>
    {#if spec.id && alternar && editando}<Ojo oculto={spec.hidden} onclick={alternar} />{/if}
  </div>
  <div class="w-full min-w-0" data-chart-plot></div>
  <div class="flex flex-wrap gap-x-6 gap-y-1 empty:hidden" data-chart-legend></div>
  <div class="text-muted-foreground text-chico empty:hidden" data-chart-msg>{tr("Loading…", "Cargando…")}</div>
</article>
