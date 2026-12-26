<!--
  Propuestas (/proposals): los arreglos que mandó un agente de IA por el MCP,
  las que esperan primero. Con ?host= y ?project=, las de ese stack.
-->
<script lang="ts">
  import { tr } from "$lib/i18n.ts";
  import Bot from "@lucide/svelte/icons/bot";
  import type { PageData } from "$lib/api.gen.ts";
  import { cargar } from "$lib/cargar.svelte.ts";
  import * as Empty from "$lib/components/ui/empty/index.ts";
  import * as Item from "$lib/components/ui/item/index.ts";
  import FilaPropuesta from "$lib/components/FilaPropuesta.svelte";
  import Marco from "./Marco.svelte";
  import Aviso from "./Aviso.svelte";

  let { demo = false }: { demo?: boolean } = $props();
  const pagina = cargar<Pick<PageData, "proposals" | "mcp">>(location.pathname + location.search);
  const stack = new URLSearchParams(location.search).get("project") ?? "";
  const filas = $derived(pagina.data?.proposals ?? []);
  const grupos = $derived([
    { titulo: tr("Open", "Abiertas"), filas: filas.filter((f) => f.open) },
    { titulo: tr("Earlier", "Anteriores"), filas: filas.filter((f) => !f.open) },
  ]);
</script>

<Marco titulo={tr("Proposals", "Propuestas")} activo={tr("Settings", "Ajustes")} sub={stack} {demo}>
  <p class="nota text-muted-foreground">{tr("Fixes proposed by an AI agent through the MCP server. None is applied until you approve it.", "Arreglos que propuso un agente de IA por el servidor MCP. Ninguno se aplica hasta que lo aprobás.")}</p>
  <Aviso texto={pagina.error} />
  {#if filas.length}
    {#each grupos as g (g.titulo)}
      {#if g.filas.length}
        <section class="flex flex-col gap-2">
          <h2 class="text-muted-foreground text-rotulo uppercase tracking-rotulo">{g.titulo}</h2>
          <Item.Group class="gap-2">{#each g.filas as f (f.id)}<FilaPropuesta fila={f} />{/each}</Item.Group>
        </section>
      {/if}
    {/each}
  {:else if pagina.data}
    <Empty.Root class="border">
      <Empty.Header>
        <Empty.Media variant="icon"><Bot /></Empty.Media>
        <Empty.Title>{tr("No proposals", "Sin propuestas")}</Empty.Title>
        <Empty.Description>{pagina.data.mcp ? tr("When an agent proposes a fix, it shows up here and in the alerts.", "Cuando un agente proponga un arreglo, aparece acá y en los avisos.") : tr("The MCP server is off: it needs mcp_token in maestro.yaml.", "El servidor MCP está apagado: hace falta mcp_token en maestro.yaml.")}</Empty.Description>
      </Empty.Header>
    </Empty.Root>
  {/if}
</Marco>
