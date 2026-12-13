<!-- Rango de los gráficos: uno para todos los de la página, recordado en el navegador (charts.ts). -->
<script lang="ts">
  import { tr } from "$lib/i18n.ts";
  import { onMount } from "svelte";
  import * as ToggleGroup from "$lib/components/ui/toggle-group/index.ts";

  const rangos = [
    ["1h", "1h", tr("1 hour", "1 hora")],
    ["6h", "6h", tr("6 hours", "6 horas")],
    ["24h", "24h", tr("24 hours", "24 horas")],
    ["7d", "7d", tr("7 days", "7 días")],
    ["30d", "30d", tr("30 days", "30 días")],
    ["1y", tr("1y", "1a"), tr("1 year", "1 año")],
  ];
  let actual = $state("");
  let charts: typeof import("../../../charts.ts") | null = null;

  onMount(() => {
    let off: () => unknown = () => {};
    let muerto = false;
    import("../../../charts.ts").then((m) => {
      if (muerto) return;
      charts = m;
      actual = m.getRange();
      off = m.onRange((r) => (actual = r));
    });
    return () => {
      muerto = true;
      off();
    };
  });
</script>

<ToggleGroup.Root type="single" size="sm" aria-label={tr("Chart range", "Rango de los gráficos")} value={actual} onValueChange={(v) => v && charts?.setRange(v)}>
  {#each rangos as [v, corto, largo] (v)}<ToggleGroup.Item value={v} title={largo} aria-label={largo}>{corto}</ToggleGroup.Item>{/each}
</ToggleGroup.Root>
