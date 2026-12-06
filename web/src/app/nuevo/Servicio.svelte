<!--
  Página de un servicio o de un stack (/nuevo/services/<id>,
  /nuevo/metrics/<id>, /nuevo/compose/<id>, /nuevo/stacks/<host>/<proyecto>):
  cabecera, contenedores, motivos del estado y pestañas. Cada pestaña se
  monta la primera vez que se abre y queda montada, oculta: los logs no se
  reconectan al volver. Pasar de pestaña cambia la URL sin recargar. El
  marco se refresca cada 15 segundos, como la portada.
-->
<script lang="ts">
  import { onMount } from "svelte";
  import CircleAlert from "@lucide/svelte/icons/circle-alert";
  import ExternalLink from "@lucide/svelte/icons/external-link";
  import FileCode from "@lucide/svelte/icons/file-code";
  import History from "@lucide/svelte/icons/history";
  import ChartLine from "@lucide/svelte/icons/chart-line";
  import Server from "@lucide/svelte/icons/server";
  import Shapes from "@lucide/svelte/icons/shapes";
  import type { ChartSpec, PageData, ServiceDetail } from "$lib/api.gen.ts";
  import { getPage } from "$lib/api.ts";
  import { cargar } from "$lib/cargar.svelte.ts";
  import { dateTime, logoDe } from "$lib/format.ts";
  import { stateLabel } from "$lib/states.ts";
  import { nuevo } from "$lib/rutas.ts";
  import { cn } from "$lib/utils.ts";
  import { Badge } from "$lib/components/ui/badge/index.ts";
  import { Button } from "$lib/components/ui/button/index.ts";
  import * as Empty from "$lib/components/ui/empty/index.ts";
  import Estado from "$lib/components/Estado.svelte";
  import Grafico from "$lib/components/Grafico.svelte";
  import Logs from "$lib/components/Logs.svelte";
  import Rangos from "$lib/components/Rangos.svelte";
  import Sigla from "$lib/components/Sigla.svelte";
  import Marco from "./Marco.svelte";
  import Aviso from "./Aviso.svelte";
  import Checks from "./Checks.svelte";
  import Compose from "./Compose.svelte";
  import Informe from "./Informe.svelte";

  let { demo = false }: { demo?: boolean } = $props();
  type Datos = Pick<PageData, "Svc" | "Tab" | "Charts" | "Stack">;
  const pagina = cargar<Datos>(location.pathname.replace(/^\/nuevo/, "") + location.search);


  type Pestania = "activity" | "metrics" | "compose";
  let svc = $state<ServiceDetail | null>(null);
  let pestania = $state<Pestania>("activity");
  let graficos = $state<ChartSpec[] | null>(null);
  let stack = $state<PageData["Stack"]>(null);
  let vistas = $state<Record<string, boolean>>({});
  let error = $state("");

  $effect(() => {
    const d = pagina.data;
    if (!d) return;
    svc = d.Svc;
    pestania = (d.Tab as Pestania) || (d.Svc?.PageURL ? "activity" : "compose");
    if (d.Charts) graficos = d.Charts;
    if (d.Stack) stack = d.Stack;
  });
  $effect(() => {
    vistas[pestania] = true;
  });

  const pestanias = $derived(
    svc
      ? ([
          { id: "activity", href: svc.PageURL, icono: History, rotulo: "Actividad" },
          { id: "metrics", href: svc.MetricsURL, icono: ChartLine, rotulo: "Métricas" },
          { id: "compose", href: svc.StackURL, icono: FileCode, rotulo: "Compose" },
        ] as const).filter((t) => t.href)
      : [],
  );

  // Pasar a una pestaña: cambia la URL y, la primera vez, pide sus datos
  // (los gráficos o el stack) a la URL de esa pestaña.
  async function ir(e: MouseEvent, id: Pestania, href: string) {
    if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    e.preventDefault();
    pestania = id;
    history.replaceState(null, "", nuevo(href));
    try {
      if (id === "metrics" && !graficos) graficos = (await getPage<Datos>(href)).data.Charts;
      if (id === "compose" && (!stack || stack.Err)) stack = (await getPage<Datos>(href)).data.Stack;
    } catch (err) {
      error = err instanceof Error ? err.message : String(err);
    }
  }

  onMount(() => {
    const t = setInterval(async () => {
      if (document.hidden || document.querySelector("[role=dialog], dialog[open]")) return;
      try {
        const { data: d } = await getPage<Datos>(location.pathname.replace(/^\/nuevo/, "") + "?shell=1");
        if (d?.Svc && d.Svc.ID === svc?.ID) svc = d.Svc;
      } catch {
        // Un refresco que falla deja lo que había.
      }
    }, 15000);
    return () => clearInterval(t);
  });

  const estadoContenedor = (c: { State: string; Health: string }) => (c.State === "running" ? (c.Health === "unhealthy" ? "down" : "up") : "down");
</script>

{#snippet acciones()}
  {#if svc}
    <div class="flex items-center gap-2">
      {#if svc.ReportURL}<Informe url={svc.ReportURL} />{/if}
      {#if svc.URL}<Button size="sm" href={svc.URL} target="_blank" rel="noopener"><ExternalLink />Abrir</Button>{/if}
    </div>
  {/if}
{/snippet}

<Marco titulo={svc?.Name ?? "Servicio"} activo="Servicios" sub={svc?.Description ?? ""} {acciones} {demo}>
  <Aviso texto={error || pagina.error} />
  {#if svc}
    <div class="flex flex-wrap items-center gap-2">
      <Sigla nombre={svc.Name} logo={logoDe(svc.Logo)} />
      <Estado estado={svc.State} />
      <Badge variant="outline"><Shapes />{svc.Source}</Badge>
      {#if svc.Host}<Badge variant="outline"><Server />{svc.Host}</Badge>{/if}
      {#each svc.Containers ?? [] as c (c.Name)}
        <Badge variant="outline" title={c.Image}>
          <Estado estado={estadoContenedor(c)} soloPunto />{c.Name} · {c.State}{c.Health ? " (" + c.Health + ")" : ""}{c.Restarts ? " · " + c.Restarts + " reinicios" : ""}
        </Badge>
      {/each}
      {#each svc.Members ?? [] as m (m.Href + m.Name)}
        <Badge variant="outline" href={nuevo(m.Href)} title={stateLabel(m.State)}><Estado estado={m.State} soloPunto />{m.Name}</Badge>
      {/each}
    </div>

    {#if svc.Reasons?.length && svc.State !== "up"}
      <div class={cn("flex items-start gap-3 rounded-caja p-3 ring-1", svc.State === "down" ? "ring-mal" : "ring-aviso")} role="status">
        <CircleAlert class={cn("size-4 shrink-0", svc.State === "down" ? "text-mal" : "text-aviso")} />
        <div class="flex flex-col">{#each svc.Reasons as r (r)}<span>{r}</span>{/each}</div>
      </div>
    {/if}

    {#if pestanias.length > 1}
      <nav class="flex gap-1 border-b" aria-label="Pestañas del servicio">
        {#each pestanias as t (t.id)}
          <a
            href={nuevo(t.href)}
            onclick={(e) => ir(e, t.id, t.href)}
            aria-current={pestania === t.id ? "page" : undefined}
            class={cn("-mb-px flex items-center gap-2 border-b-2 px-3 py-2 text-rotulo uppercase tracking-rotulo [&_svg]:size-4", pestania === t.id ? "border-foreground" : "text-muted-foreground hover:text-foreground border-transparent")}
          >
            <t.icono />{t.rotulo}
          </a>
        {/each}
      </nav>
    {/if}

    {#if vistas.activity && svc.PageURL}
      <div class="flex flex-col gap-6" hidden={pestania !== "activity"}>
        {#if svc.Checks?.length}<Checks checks={svc.Checks} />{/if}
        {#if svc.LogsURL}
          {#key svc.LogsURL}
            <Logs stream={svc.LogsURL} replicas={(svc.Containers ?? []).map((c) => c.Name)} activo={pestania === "activity"} />
          {/key}
        {:else}
          <p class="text-muted-foreground">{svc.NoLogs}</p>
          {#if svc.Events?.length}
            <div class="bg-card ring-border divide-y rounded-caja ring-1">
              {#each svc.Events as e, i (i)}
                <div class="flex items-center gap-3 px-4 py-2">
                  <Estado estado={e.State} soloPunto />
                  <span class="flex-1">{stateLabel(e.State)}{e.Reason ? " · " + e.Reason : ""}</span>
                  <span class="text-muted-foreground text-chico tabular-nums">{dateTime(e.At)}</span>
                </div>
              {/each}
            </div>
          {:else if svc.Checks?.length}
            <p class="text-muted-foreground text-chico">Sin cambios de estado en las últimas 24 horas.</p>
          {/if}
        {/if}
      </div>
    {/if}

    {#if vistas.metrics && svc.MetricsURL}
      <div class="flex flex-col gap-4" hidden={pestania !== "metrics"}>
        <Rangos />
        {#if graficos}
          <div class="grid grid-cols-1 gap-4 lg:grid-cols-2">
            {#each graficos as c (c.Title)}<Grafico spec={c} />{/each}
          </div>
        {/if}
        <p class="nota text-muted-foreground text-chico">Métricas de cada contenedor según Docker: la CPU en porcentaje de un núcleo y la memoria sin la caché de archivos, como docker stats.</p>
      </div>
    {/if}

    {#if vistas.compose && svc.StackURL}
      <div hidden={pestania !== "compose"}>
        {#if stack}<Compose {stack} activo={pestania === "compose"} />{/if}
      </div>
    {/if}
  {:else if pagina.data}
    <Empty.Root class="border">
      <Empty.Header>
        <Empty.Title>Ese servicio no existe</Empty.Title>
        <Empty.Description>Puede que se haya dado de baja o que su agent todavía no haya respondido.</Empty.Description>
      </Empty.Header>
      <Button href="/nuevo">Volver a Servicios</Button>
    </Empty.Root>
  {/if}
</Marco>
