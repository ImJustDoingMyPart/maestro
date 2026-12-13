<!--
  Los checks de un servicio: estado, destino, disponibilidad, una barra
  por tramo de las últimas 24 horas (como Horas) y el último resultado.
-->
<script lang="ts">
  import { tr } from "$lib/i18n.ts";
  import type { CheckPanel } from "$lib/api.gen.ts";
  import { dateTime, time } from "$lib/format.ts";
  import { cn } from "$lib/utils.ts";
  import Estado from "$lib/components/Estado.svelte";

  let { checks }: { checks: CheckPanel[] } = $props();
  const color: Record<string, string> = { up: "bg-bien", partial: "bg-aviso", down: "bg-mal" };
</script>

<div class="grid gap-4 lg:grid-cols-2">
  {#each checks as ch, i (ch.kind + i)}
    <article class="bg-card ring-border flex min-w-0 flex-col gap-3 rounded-caja p-4 ring-1">
      <div class="flex min-w-0 items-center gap-2">
        <Estado estado={ch.state} soloPunto />
        <span class="font-medio">{ch.kind}</span>
        {#if ch.target}<span class="text-muted-foreground min-w-0 flex-1 truncate text-chico" title={ch.target}>{ch.target}</span>{:else}<span class="flex-1"></span>{/if}
        {#if ch.uptime}<span class="text-chico tabular-nums" title={tr("Availability over the last 24 hours", "Disponibilidad en las últimas 24 horas")}>{ch.uptime}</span>{/if}
      </div>
      <div class="flex h-8 items-stretch gap-0.5" role="img" aria-label={tr("History of the last 24 hours", "Historial de las últimas 24 horas")}>
        {#each ch.bars ?? [] as b, j (j)}<span class={cn("flex-1 rounded-insignia", color[b.class] ?? "bg-muted")} title={dateTime(b.from) + " a " + time(b.to).slice(0, 5) + ": " + b.summary}></span>{/each}
      </div>
      <div class="text-muted-foreground text-chico">
        {#if !time(ch.lastAt)}{tr("Has not run yet.", "Todavía no corrió.")}{:else}{ch.last}{ch.latency ? " · " + ch.latency : ""} · {time(ch.lastAt)}{/if}
        {#if ch.cert}<span class={cn(ch.certWarn && "text-aviso")}>· {ch.cert}</span>{/if}
      </div>
    </article>
  {/each}
</div>
