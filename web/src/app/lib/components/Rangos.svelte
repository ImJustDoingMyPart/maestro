<!-- Rango de los gráficos: uno para todos los de la página, recordado en el navegador (charts.ts). -->
<script lang="ts">
  import { onMount } from "svelte";
  import * as ToggleGroup from "$lib/components/ui/toggle-group/index.ts";

  const rangos = [
    ["1h", "1 h", "1 hora"],
    ["6h", "6 h", "6 horas"],
    ["24h", "24 h", "24 horas"],
    ["7d", "7 d", "7 días"],
    ["30d", "30 d", "30 días"],
    ["1y", "1 a", "1 año"],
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

<ToggleGroup.Root type="single" size="sm" variant="outline" aria-label="Rango de los gráficos" value={actual} onValueChange={(v) => v && charts?.setRange(v)}>
  {#each rangos as [v, corto, largo] (v)}<ToggleGroup.Item value={v} title={largo} aria-label={largo}>{corto}</ToggleGroup.Item>{/each}
</ToggleGroup.Root>
