<!--
  Página de un servicio o de un stack (/services/<id>,
  /metrics/<id>, /compose/<id>, /stacks/<host>/<proyecto>):
  cabecera, contenedores, motivos del estado y pestañas. Cada pestaña se
  monta la primera vez que se abre y queda montada, oculta: los logs no se
  reconectan al volver. Pasar de pestaña cambia la URL sin recargar. El
  marco se refresca cada 15 segundos, como la portada.
-->
<script lang="ts">
  import { tr } from "$lib/i18n.ts";
  import { cambiarURL } from "$lib/ruta.svelte.ts";
  import { onMount } from "svelte";
  import Bot from "@lucide/svelte/icons/bot";
  import CircleAlert from "@lucide/svelte/icons/circle-alert";
  import ExternalLink from "@lucide/svelte/icons/external-link";
  import FileCode from "@lucide/svelte/icons/file-code";
  import History from "@lucide/svelte/icons/history";
  import ChartLine from "@lucide/svelte/icons/chart-line";
  import IconoHost from "./IconoHost.svelte";
  import Shapes from "@lucide/svelte/icons/shapes";
  import type { ChartSpec, PageData, ServiceDetail } from "$lib/api.gen.ts";
  import { getPage } from "$lib/api.ts";
  import { cargar } from "$lib/cargar.svelte.ts";
  import { dateTime } from "$lib/format.ts";
  import { stateLabel } from "$lib/states.ts";
  import { cn } from "$lib/utils.ts";
  import { Badge } from "$lib/components/ui/badge/index.ts";
  import { Button } from "$lib/components/ui/button/index.ts";
  import * as Empty from "$lib/components/ui/empty/index.ts";
  import Estado from "$lib/components/Estado.svelte";
  import Grafico from "$lib/components/Grafico.svelte";
  import FilaPropuesta from "$lib/components/FilaPropuesta.svelte";
  import RespuestaAgente from "$lib/components/RespuestaAgente.svelte";
  import PedirArreglo from "$lib/components/PedirArreglo.svelte";
  import Logs from "$lib/components/Logs.svelte";
  import Rangos from "$lib/components/Rangos.svelte";
  import Sigla from "$lib/components/Sigla.svelte";
  import Marco from "./Marco.svelte";
  import Aviso from "./Aviso.svelte";
  import Checks from "./Checks.svelte";
  import Compose from "./Compose.svelte";
  import Informe from "./Informe.svelte";

  let { demo = false }: { demo?: boolean } = $props();
  type Datos = Pick<PageData, "svc" | "tab" | "charts" | "stack">;
  const pagina = cargar<Datos>(location.pathname + location.search);


  type Pestania = "activity" | "metrics" | "compose";
  let svc = $state<ServiceDetail | null>(null);
  let pestania = $state<Pestania>("activity");
  let graficos = $state<ChartSpec[] | null>(null);
  let stack = $state<PageData["stack"]>(null);
  let vistas = $state<Record<string, boolean>>({});
  let error = $state("");

  $effect(() => {
    const d = pagina.data;
    if (!d) return;
    svc = d.svc;
    pestania = (d.tab as Pestania) || (d.svc?.pageURL ? "activity" : "compose");
    if (d.charts) graficos = d.charts;
    if (d.stack) stack = d.stack;
  });
  $effect(() => {
    vistas[pestania] = true;
  });

  const pestanias = $derived(
    svc
      ? ([
          { id: "activity", href: svc.pageURL, icono: History, rotulo: tr("Activity", "Actividad") },
          { id: "metrics", href: svc.metricsURL, icono: ChartLine, rotulo: tr("Metrics", "Métricas") },
          { id: "compose", href: svc.stackURL, icono: FileCode, rotulo: "Compose" },
        ] as const).filter((t) => t.href)
      : [],
  );

  // Pasar a una pestaña: cambia la URL y, la primera vez, pide sus datos
  // (los gráficos o el stack) a la URL de esa pestaña.
  async function ir(e: MouseEvent, id: Pestania, href: string) {
    if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    e.preventDefault();
    pestania = id;
    cambiarURL(href);
    try {
      if (id === "metrics" && !graficos) graficos = (await getPage<Datos>(href)).data.charts;
      if (id === "compose" && (!stack || stack.err)) stack = (await getPage<Datos>(href)).data.stack;
    } catch (err) {
      error = err instanceof Error ? err.message : String(err);
    }
  }

  async function refrescar() {
    try {
      const { data: d } = await getPage<Datos>(location.pathname + "?shell=1");
      if (d?.svc && d.svc.id === svc?.id) svc = d.svc;
    } catch {
      // Un refresco que falla deja lo que había.
    }
  }
  onMount(() => {
    const t = setInterval(() => {
      if (document.hidden || document.querySelector("[role=dialog], dialog[open]")) return;
      refrescar();
    }, 15000);
    return () => clearInterval(t);
  });

  const estadoContenedor = (c: { state: string; health: string }) => (c.state === "running" ? (c.health === "unhealthy" ? "down" : "up") : "down");
</script>

{#snippet acciones()}
  {#if svc}
    <div class="flex items-center gap-2">
      {#if svc.ask.text || svc.ask.helper.state === "queued" || svc.ask.helper.state === "working"}<PedirArreglo ask={svc.ask} enviado={refrescar} />{:else if svc.reportURL}<Informe url={svc.reportURL} />{/if}
      {#if svc.url}<Button size="sm" href={svc.url} target="_blank" rel="noopener"><ExternalLink />{tr("Open", "Abrir")}</Button>{/if}
    </div>
  {/if}
{/snippet}

<Marco titulo={svc?.name ?? tr("Service", "Servicio")} activo={tr("Services", "Servicios")} sub={svc?.description ?? ""} {acciones} {demo}>
  <Aviso texto={error || pagina.error} />
  {#if svc}
    <div class="flex flex-wrap items-center gap-2">
      <Sigla nombre={svc.name} logo={svc.logo} icono={svc.icon} />
      <Estado estado={svc.state} />
      <Badge variant="outline"><Shapes />{svc.source}</Badge>
      {#if svc.host}<Badge variant="outline"><IconoHost virtual={svc.hostGuest} />{svc.host}</Badge>{/if}
      {#each svc.containers ?? [] as c (c.name)}
        <Badge variant="outline" title={c.image}>
          <Estado estado={estadoContenedor(c)} soloPunto />{c.name} · {c.state}{c.health ? " (" + c.health + ")" : ""}{c.restarts ? " · " + c.restarts + " reinicios" : ""}
        </Badge>
      {/each}
      {#if svc.proposalsHref}<Badge variant="outline" href={svc.proposalsHref}><Bot />{tr("Earlier proposals", "Propuestas anteriores")}</Badge>{/if}
      {#each svc.members ?? [] as m (m.href + m.name)}
        <Badge variant="outline" href={m.href} title={stateLabel(m.state)}><Estado estado={m.state} soloPunto />{m.name}</Badge>
      {/each}
    </div>

    {#if svc.reasons?.length && svc.state !== "up"}
      <div class={cn("flex items-start gap-3 rounded-caja p-3 ring-1", svc.state === "down" ? "ring-mal" : "ring-aviso")} role="status">
        <CircleAlert class={cn("size-4 shrink-0", svc.state === "down" ? "text-mal" : "text-aviso")} />
        <div class="flex flex-col">{#each svc.reasons as r (r)}<span>{r}</span>{/each}</div>
      </div>
    {/if}

    {#if svc.proposal}<FilaPropuesta fila={svc.proposal} />{/if}
    <RespuestaAgente helper={svc.ask.helper} />

    {#if pestanias.length > 1}
      <nav class="flex gap-1 border-b" aria-label={tr("Service tabs", "Pestañas del servicio")}>
        {#each pestanias as t (t.id)}
          <a
            href={t.href}
            onclick={(e) => ir(e, t.id, t.href)}
            aria-current={pestania === t.id ? "page" : undefined}
            class={cn("-mb-px flex items-center gap-2 border-b-2 px-3 py-2 text-rotulo uppercase tracking-rotulo [&_svg]:size-4", pestania === t.id ? "border-foreground" : "text-muted-foreground hover:text-foreground border-transparent")}
          >
            <t.icono />{t.rotulo}
          </a>
        {/each}
      </nav>
    {/if}

    {#if vistas.activity && svc.pageURL}
      <div class="flex flex-col gap-6" hidden={pestania !== "activity"}>
        {#if svc.checks?.length}<Checks checks={svc.checks} />{/if}
        {#if svc.logsURL}
          {#key svc.logsURL}
            <Logs stream={svc.logsURL} replicas={(svc.containers ?? []).map((c) => c.name)} activo={pestania === "activity"} />
          {/key}
        {:else}
          <p class="text-muted-foreground">{svc.noLogs}</p>
          {#if svc.events?.length}
            <div class="bg-card ring-border divide-y rounded-caja ring-1">
              {#each svc.events as e, i (i)}
                <div class="flex items-center gap-3 px-4 py-2">
                  <Estado estado={e.state} soloPunto />
                  <span class="flex-1">{stateLabel(e.state)}{e.reason ? " · " + e.reason : ""}</span>
                  <span class="text-muted-foreground text-chico tabular-nums">{dateTime(e.at)}</span>
                </div>
              {/each}
            </div>
          {:else if svc.checks?.length}
            <p class="text-muted-foreground text-chico">{tr("No state changes in the last 24 hours.", "Sin cambios de estado en las últimas 24 horas.")}</p>
          {/if}
        {/if}
      </div>
    {/if}

    {#if vistas.metrics && svc.metricsURL}
      <div class="flex flex-col gap-4" hidden={pestania !== "metrics"}>
        <Rangos />
        {#if graficos}
          <div class="grid grid-cols-1 gap-4 lg:grid-cols-2">
            {#each graficos as c (c.title)}<Grafico spec={c} />{/each}
          </div>
        {/if}
        <p class="nota text-muted-foreground text-chico">{tr("Per-container metrics from Docker: CPU as a percentage of one core and memory without the file cache, like docker stats.", "Métricas de cada contenedor según Docker: la CPU en porcentaje de un núcleo y la memoria sin la caché de archivos, como docker stats.")}</p>
      </div>
    {/if}

    {#if vistas.compose && svc.stackURL}
      <div hidden={pestania !== "compose"}>
        {#if stack}<Compose {stack} activo={pestania === "compose"} />{/if}
      </div>
    {/if}
  {:else if pagina.data}
    <Empty.Root class="border">
      <Empty.Header>
        <Empty.Title>{tr("That service does not exist", "Ese servicio no existe")}</Empty.Title>
        <Empty.Description>{tr("It may have been removed, or its agent may not have answered yet.", "Puede que se haya dado de baja o que su agent todavía no haya respondido.")}</Empty.Description>
      </Empty.Header>
      <Button href="/">{tr("Back to Services", "Volver a Servicios")}</Button>
    </Empty.Root>
  {/if}
</Marco>
