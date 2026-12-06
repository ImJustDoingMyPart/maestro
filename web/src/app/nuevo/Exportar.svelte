<!--
  Exportar (/nuevo/exportar): lo configurado desde la interfaz como
  secciones de maestro.yaml, para versionarlo.
-->
<script lang="ts">
  import Download from "@lucide/svelte/icons/download";
  import type { PageData } from "$lib/api.gen.ts";
  import { cargar } from "$lib/cargar.svelte.ts";
  import { Button } from "$lib/components/ui/button/index.ts";
  import Marco from "./Marco.svelte";
  import Aviso from "./Aviso.svelte";

  let { demo = false }: { demo?: boolean } = $props();
  const pagina = cargar<Pick<PageData, "Export">>("/export");
</script>

{#snippet acciones()}<Button size="sm" href="/export.yaml" download><Download />Bajar</Button>{/snippet}

<Marco titulo="Exportar maestro.yaml" activo="Exportar maestro.yaml" {acciones} {demo}>
  <p class="nota text-muted-foreground">Lo configurado desde la interfaz (grupos, nombres, ocultos, stacks y servicios externos) como secciones de maestro.yaml, para versionarlo y rearmar el hub sin perderlo.</p>
  <Aviso texto={pagina.error} />
  {#if pagina.data}
    <pre class="bg-muted overflow-x-auto rounded-caja p-4 text-chico">{pagina.data.Export}</pre>
  {/if}
</Marco>
