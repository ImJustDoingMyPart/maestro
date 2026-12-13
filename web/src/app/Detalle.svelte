<!--
  Detalle de un servicio o un stack en la hoja de la portada: estado y
  motivo, las últimas 24 horas, el uso, los servicios del stack (cada uno
  con su menú) y las acciones.
-->
<script lang="ts">
  import { tr } from "$lib/i18n.ts";
  import ExternalLink from "@lucide/svelte/icons/external-link";
  import Play from "@lucide/svelte/icons/play";
  import type { ApiCard, PageData } from "$lib/api.gen.ts";
  import { getPage } from "$lib/api.ts";
  import Logs from "$lib/components/Logs.svelte";
  import { Button } from "$lib/components/ui/button/index.ts";
  import Estado from "$lib/components/Estado.svelte";
  import Horas from "$lib/components/Horas.svelte";
  import Sigla from "$lib/components/Sigla.svelte";
  import { bytes, cpu } from "$lib/format.ts";
  import MenuServicio, { type Accion } from "./MenuServicio.svelte";

  let { card, act }: { card: ApiCard; act: (a: Accion) => void } = $props();

  // Los logs salen de la página del servicio (un stack no tiene: los tiene
  // cada uno de sus servicios).
  let logs = $state<{ url: string; replicas: string[]; sin: string } | null>(null);
  $effect(() => {
    const href = card.href;
    logs = null;
    if (!href) return;
    getPage<Pick<PageData, "svc">>(href + "?shell=1").then(
      ({ data }) => {
        const s = data.svc;
        if (s && card.href === href) logs = { url: s.logsURL, replicas: (s.containers ?? []).map((c) => c.name), sin: s.noLogs };
      },
      () => {},
    );
  });
</script>

<header class="flex items-center gap-3 p-4">
  <Sigla nombre={card.name} logo={card.logo} icono={card.icon} grande />
  <div class="flex min-w-0 flex-1 flex-col">
    <span class="truncate text-titulo font-fuerte">{card.name}</span>
    <span class="text-muted-foreground truncate text-chico">{[card.host, card.description].filter(Boolean).join(" · ")}</span>
  </div>
  <Estado estado={card.state} />
</header>
<div class="flex min-h-0 flex-1 flex-col gap-6 overflow-y-auto px-4 pb-4">
  {#if card.reason && card.state !== "up"}<p>{card.reason}</p>{/if}
  <section class="flex flex-col gap-2"><Horas horas={card.hours} grande /></section>
  {#if card.cpu != null}
    <section class="grid grid-cols-2 gap-3">
      <div class="ring-border flex flex-col gap-1 rounded-caja p-3 ring-1">
        <span class="text-muted-foreground text-rotulo uppercase tracking-rotulo">CPU</span><span class="text-titulo tabular-nums">{cpu(card.cpu)}</span>
      </div>
      <div class="ring-border flex flex-col gap-1 rounded-caja p-3 ring-1">
        <span class="text-muted-foreground text-rotulo uppercase tracking-rotulo">RAM</span><span class="text-titulo tabular-nums">{bytes(card.mem)}</span>
      </div>
    </section>
  {/if}
  {#if logs}
    <section class="flex flex-col gap-2">
      <h3 class="text-muted-foreground text-rotulo uppercase tracking-rotulo">Logs</h3>
      {#if logs.url}
        {#key logs.url}<Logs stream={logs.url} replicas={logs.replicas} fijo />{/key}
      {:else}
        <p class="text-muted-foreground text-chico">{logs.sin}</p>
      {/if}
    </section>
  {/if}
  {#if card.members.length}
    <section class="flex flex-col gap-2">
      <h3 class="text-muted-foreground text-rotulo uppercase tracking-rotulo">{tr("Stack services", "Servicios del stack")}</h3>
      <div class="ring-border divide-y rounded-caja ring-1">
        {#each card.members as m (m.key)}
          <div class="flex items-center gap-3 px-3 py-2">
            <Estado estado={m.state} soloPunto />
            <div class="flex min-w-0 flex-1 flex-col">
              <a href={m.href} class="truncate hover:underline">{m.name}</a>
              {#if m.reason && m.state !== "up"}<span class="text-muted-foreground truncate text-chico">{m.reason}</span>{/if}
            </div>
            <MenuServicio {card} miembro={m} {act} />
          </div>
        {/each}
      </div>
    </section>
  {/if}
</div>
<footer class="flex gap-2 border-t p-4">
  {#if card.href}<Button href={card.href} size="lg" class="flex-1">{tr("Open the page", "Abrir la página")}</Button>{/if}
  {#if card.upHref}
    <Button variant="outline" size="lg" onclick={() => act({ kind: "up", href: card.upHref ?? "", name: card.name })}><Play />{tr("Start", "Levantar")}</Button>
  {:else if card.url}
    <Button variant="outline" size="lg" href={card.url} target="_blank" rel="noopener"><ExternalLink />{tr("Open", "Abrir")}</Button>
  {/if}
  <MenuServicio {card} {act} variante="outline" />
</footer>
