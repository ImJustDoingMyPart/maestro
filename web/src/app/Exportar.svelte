<!--
  Exportar (/export): lo configurado desde la interfaz como
  secciones de maestro.yaml, para versionarlo.
-->
<script lang="ts">
  import { tr } from "$lib/i18n.ts";
  import Download from "@lucide/svelte/icons/download";
  import type { PageData } from "$lib/api.gen.ts";
  import { cargar } from "$lib/cargar.svelte.ts";
  import { Button } from "$lib/components/ui/button/index.ts";
  import Marco from "./Marco.svelte";
  import Aviso from "./Aviso.svelte";

  let { demo = false }: { demo?: boolean } = $props();
  const pagina = cargar<Pick<PageData, "export">>("/export");
</script>

{#snippet acciones()}<Button size="sm" href="/export.yaml" download><Download />{tr("Download", "Bajar")}</Button>{/snippet}

<Marco titulo={tr("Export maestro.yaml", "Exportar maestro.yaml")} activo={tr("Export maestro.yaml", "Exportar maestro.yaml")} {acciones} {demo}>
  <p class="nota text-muted-foreground">{tr("What you configured in the interface (groups, names, hidden items, stacks and external services) as maestro.yaml sections, so you can version it and rebuild the hub without losing it.", "Lo configurado desde la interfaz (grupos, nombres, ocultos, stacks y servicios externos) como secciones de maestro.yaml, para versionarlo y rearmar el hub sin perderlo.")}</p>
  <Aviso texto={pagina.error} />
  {#if pagina.data}
    <pre class="bg-muted overflow-x-auto rounded-caja p-4 text-chico">{pagina.data.export}</pre>
  {/if}
</Marco>
