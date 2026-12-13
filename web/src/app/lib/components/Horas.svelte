<!--
  Las últimas 24 horas de un servicio, una barra por hora: 1 arriba, 0.5
  con problemas, 0 caído y -1 sin datos.
-->
<script lang="ts">
  import { tr } from "$lib/i18n.ts";
  import { cn } from "$lib/utils.ts";

  let { horas, grande = false }: { horas: number[]; grande?: boolean } = $props();
  const color = (v: number) => (v === 1 ? "bg-bien" : v === 0.5 ? "bg-aviso" : v === 0 ? "bg-mal" : "bg-muted");
</script>

<div class={cn("flex items-stretch gap-0.5", grande ? "h-8" : "h-4 w-full max-w-menu")} role="img" aria-label={tr("State by hour, last 24 h", "Estado por hora, últimas 24 h")}>
  {#each horas as v, i (i)}
    <span class={cn("flex-1 rounded-insignia", color(v))}></span>
  {/each}
</div>
{#if grande}
  <div class="text-muted-foreground flex justify-between text-chico"><span>{tr("24h ago", "hace 24h")}</span><span>{tr("now", "ahora")}</span></div>
{/if}
