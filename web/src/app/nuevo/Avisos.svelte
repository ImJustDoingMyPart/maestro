<!--
  Las notificaciones en una hoja: las activas (alarmas que siguen) y las
  anteriores. Abrirla marca todo como leído; las filas siguen marcadas
  hasta cerrarla, para que se vea qué era nuevo. El marco la abre desde
  "Avisos" y es quien pide los datos (cada 15 segundos).
-->
<script lang="ts">
  import Bell from "@lucide/svelte/icons/bell";
  import CircleAlert from "@lucide/svelte/icons/circle-alert";
  import CircleCheck from "@lucide/svelte/icons/circle-check";
  import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
  import type { ApiNotification, ApiNotifications } from "$lib/api.gen.ts";
  import { dateTime } from "$lib/format.ts";
  import { nuevo } from "$lib/rutas.ts";
  import { cn } from "$lib/utils.ts";
  import { Button } from "$lib/components/ui/button/index.ts";
  import * as Empty from "$lib/components/ui/empty/index.ts";
  import Hoja from "$lib/components/Hoja.svelte";

  let { abierta, cerrar, datos, fallo = false }: { abierta: boolean; cerrar: () => void; datos: ApiNotifications | null; fallo?: boolean } = $props();
  const vacio = $derived(datos && !datos.active?.length && !datos.items?.length);
</script>

{#snippet lista(titulo: string, items: ApiNotification[])}
  <section class="flex flex-col gap-1">
    <h3 class="text-muted-foreground px-2 text-rotulo uppercase tracking-rotulo">{titulo}</h3>
    {#each items as n (n.id)}
      {@const cuerpo = cn("flex items-start gap-3 rounded-control p-2 [&>svg]:mt-0.5 [&>svg]:size-4 [&>svg]:shrink-0", n.unread && "bg-muted", n.href && "hover:bg-muted")}
      {#snippet fila()}
        {#if n.level === "down"}<CircleAlert class="text-mal" />{:else if n.level === "degraded"}<TriangleAlert class="text-aviso" />{:else if n.level === "up"}<CircleCheck class="text-bien" />{:else}<Bell class="text-muted-foreground" />{/if}
        <span class="flex min-w-0 flex-1 flex-col">
          <span class={cn(n.unread && "font-fuerte")}>{n.title}</span>
          {#if n.detail}<span class="text-muted-foreground text-chico">{n.detail}</span>{/if}
          <time class="text-muted-foreground text-chico tabular-nums" datetime={n.at}>{dateTime(n.at)}</time>
        </span>
        {#if n.unread}<span class="bg-foreground mt-2 size-2 shrink-0 rounded-full" role="img" aria-label="Sin leer"></span>{/if}
      {/snippet}
      {#if n.href}<a href={nuevo(n.href)} class={cuerpo} onclick={cerrar}>{@render fila()}</a>{:else}<div class={cuerpo}>{@render fila()}</div>{/if}
    {/each}
  </section>
{/snippet}

<Hoja {abierta} {cerrar} titulo="Avisos">
  <div class="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto p-4">
    <h2 class="text-titulo font-fuerte">Avisos</h2>
    {#if fallo}<p class="text-mal text-chico">No se pudieron actualizar.</p>{/if}
    {#if vacio}
      <Empty.Root>
        <Empty.Header>
          <Empty.Media variant="icon"><Bell /></Empty.Media>
          <Empty.Title>Sin avisos</Empty.Title>
          <Empty.Description>Las caídas, las alarmas de hardware y los cambios de estado aparecen acá.</Empty.Description>
        </Empty.Header>
      </Empty.Root>
    {/if}
    {#if datos?.active?.length}{@render lista("Activas", datos.active)}{/if}
    {#if datos?.items?.length}{@render lista("Anteriores", datos.items)}{/if}
    <Button variant="outline" class="mt-auto" onclick={cerrar}>Cerrar</Button>
  </div>
</Hoja>
