<!--
  Cabecera de un host en Hardware: el nombre y, debajo, qué máquina es (CPU
  y RAM, o en qué host corre si es una VM o LXC) y hace cuánto está
  encendida, un dato por línea. El ícono va arriba
  y mide lo que las dos primeras líneas: queda en el mismo lugar en un host
  que manda la RAM y en una VM o una LXC, que no la mandan.
-->
<script lang="ts">
  import { tr } from "$lib/i18n.ts";
  import IconoHost from "./IconoHost.svelte";
  import Estado from "$lib/components/Estado.svelte";

  let { nombre, hostname = "", invitado, datos, estado }: { nombre: string; hostname?: string; invitado?: { que: string; host: string }; datos: string[]; estado?: { estado: string; texto?: string } } = $props();
</script>

<div class="flex items-start gap-4">
  <span class="bg-muted flex size-10 shrink-0 items-center justify-center rounded-caja"><IconoHost virtual={!!invitado} class="size-4" /></span>
  <div class="flex min-w-0 flex-1 flex-col">
    <!-- El estado comparte solo la fila del nombre: al lado de los datos los
         aplastaría en el celular. -->
    <div class="flex items-start justify-between gap-4">
      <span class="font-medio min-w-0 wrap-anywhere">{nombre}{#if hostname && hostname !== nombre}<span class="text-muted-foreground ms-2">{hostname}</span>{/if}</span>
      {#if estado}<Estado {...estado} />{/if}
    </div>
    {#if invitado}
      <span class="text-muted-foreground text-chico wrap-anywhere">{invitado.que} {tr("on", "en")} <a class="text-foreground hover:underline" href={"/hardware?host=" + encodeURIComponent(invitado.host)}>{invitado.host}</a></span>
    {/if}
    {#each datos.filter(Boolean) as d (d)}<span class="text-muted-foreground text-chico wrap-anywhere">{d}</span>{/each}
  </div>
</div>
