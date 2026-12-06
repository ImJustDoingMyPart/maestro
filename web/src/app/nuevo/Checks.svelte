<!--
  Los checks de un servicio: estado, destino, disponibilidad, una barra
  por tramo de las últimas 24 horas (como Horas) y el último resultado.
-->
<script lang="ts">
  import type { CheckPanel } from "$lib/api.gen.ts";
  import { dateTime, time } from "$lib/format.ts";
  import { cn } from "$lib/utils.ts";
  import Estado from "$lib/components/Estado.svelte";

  let { checks }: { checks: CheckPanel[] } = $props();
  const color: Record<string, string> = { up: "bg-bien", partial: "bg-aviso", down: "bg-mal" };
</script>

<div class="grid gap-4 lg:grid-cols-2">
  {#each checks as ch, i (ch.Kind + i)}
    <article class="bg-card ring-border flex min-w-0 flex-col gap-3 rounded-caja p-4 ring-1">
      <div class="flex min-w-0 items-center gap-2">
        <Estado estado={ch.State} soloPunto />
        <span class="font-medio">{ch.Kind}</span>
        {#if ch.Target}<span class="text-muted-foreground min-w-0 flex-1 truncate text-chico" title={ch.Target}>{ch.Target}</span>{:else}<span class="flex-1"></span>{/if}
        {#if ch.Uptime}<span class="text-chico tabular-nums" title="Disponibilidad en las últimas 24 horas">{ch.Uptime}</span>{/if}
      </div>
      <div class="flex h-8 items-stretch gap-0.5" role="img" aria-label="Historial de las últimas 24 horas">
        {#each ch.Bars ?? [] as b, j (j)}<span class={cn("flex-1 rounded-insignia", color[b.Class] ?? "bg-muted")} title={dateTime(b.From) + " a " + time(b.To).slice(0, 5) + ": " + b.Summary}></span>{/each}
      </div>
      <div class="text-muted-foreground text-chico">
        {#if !time(ch.LastAt)}Todavía no corrió.{:else}{ch.Last}{ch.Latency ? " · " + ch.Latency : ""} · {time(ch.LastAt)}{/if}
        {#if ch.Cert}<span class={cn(ch.CertWarn && "text-aviso")}>· {ch.Cert}</span>{/if}
      </div>
    </article>
  {/each}
</div>
