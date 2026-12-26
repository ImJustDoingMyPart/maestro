<!--
  Los servicios de un stack, los que andan mal primero: cada uno con su
  estado, su motivo y su menú. En la portada, al desplegar un stack, y en su
  hoja de detalle.
-->
<script lang="ts">
  import type { ApiCard } from "$lib/api.gen.ts";
  import Estado from "$lib/components/Estado.svelte";
  import { peso } from "$lib/states.ts";
  import MenuServicio, { type Accion } from "../../MenuServicio.svelte";

  // act: sin él (el demo) no hay menú.
  let { card, act }: { card: ApiCard; act?: (a: Accion) => void } = $props();
  // El motivo suele empezar con el nombre del contenedor ("media-radarr-1
  // detenido"), y el del servicio ya está arriba.
  const motivo = (m: ApiCard["members"][number]) => (m.reason.split(" ")[0].includes(m.name) ? m.reason.slice(m.reason.indexOf(" ") + 1) : m.reason);
  const filas = $derived([...card.members].sort((a, b) => peso(a.state) - peso(b.state)));
</script>

<ul class="divide-y">
  {#each filas as m (m.key || m.name)}
    <li class="flex min-h-10 items-center gap-3 px-3 py-2">
      <Estado estado={m.state} soloPunto />
      <div class="flex min-w-0 flex-1 flex-col">
        {#if m.href}<a href={m.href} class="truncate hover:underline">{m.name}</a>{:else}<span class="truncate">{m.name}</span>{/if}
        {#if m.reason && m.state !== "up"}<span class="text-muted-foreground text-chico break-words">{motivo(m)}</span>{/if}
      </div>
      {#if act}<MenuServicio {card} miembro={m} {act} />{/if}
    </li>
  {/each}
</ul>
