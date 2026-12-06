<!--
  Página de un servicio o de un stack: el marco (ServiceShell) y las
  pestañas Actividad, Métricas y Compose. Cada pestaña se monta la primera
  vez que se abre y queda montada, oculta, mientras se siga en este
  servicio: los logs no se reconectan y el editor conserva lo que se
  escribió. El marco se refresca cada 15 segundos (como la portada).
-->
<script>
  import { onMount, untrack } from "svelte";
  import ServiceShell from "../lib/ServiceShell.svelte";
  import CheckList from "../lib/CheckList.svelte";
  import LogViewer from "../lib/LogViewer.svelte";
  import ComposeTab from "../lib/ComposeTab.svelte";
  import Chart from "../lib/Chart.svelte";
  import Ranges from "../lib/Ranges.svelte";
  import { getPage } from "../lib/api.ts";
  import { stateLabel } from "../lib/states.ts";
  import { dateTime } from "../lib/format.ts";

  let { data } = $props();

  let svc = $state(null);
  let tab = $state("activity");
  let charts = $state(null);
  let stack = $state(null);
  let seen = $state({});

  // Lo que trae cada navegación. Los gráficos y el stack solo vienen en su
  // pestaña, y se conservan al pasar a otra.
  $effect.pre(() => {
    const d = data;
    untrack(() => {
      svc = d?.Svc ?? null;
      tab = d?.Tab || "activity";
      if (d?.Charts) charts = d.Charts;
      if (d?.Stack && (!stack || stack.Err)) stack = d.Stack;
    });
  });
  $effect.pre(() => {
    const t = tab;
    untrack(() => (seen[t] = true));
  });

  // Las URLs de las pestañas: ir de una a otra no es irse del servicio.
  const tabURLs = $derived([svc?.PageURL, svc?.MetricsURL, svc?.StackURL].filter(Boolean));

  onMount(() => {
    const t = setInterval(async () => {
      if (document.hidden || document.querySelector("dialog[open]")) return;
      try {
        const { data: d } = await getPage(location.pathname + "?shell=1");
        if (d?.Svc && d.Svc.ID === svc?.ID) svc = d.Svc;
      } catch {
        // Un refresco que falla deja lo que había.
      }
    }, 15000);
    return () => clearInterval(t);
  });
</script>

{#if svc}
  <ServiceShell {svc} {tab} ontab={(id) => (tab = id)}>
    {#if seen.activity && svc.PageURL}
      <div class="tab-panel" hidden={tab !== "activity"}>
        {#if svc.Checks?.length}<CheckList checks={svc.Checks} />{/if}
        {#if svc.LogsURL}
          {#key svc.LogsURL}
            <LogViewer stream={svc.LogsURL} replicas={(svc.Containers ?? []).map((c) => c.Name)} active={tab === "activity"} />
          {/key}
        {:else}
          <article class="small-round no-elevate surface-container-low center-align tab-message"><p>{svc.NoLogs}</p></article>
          {#if svc.Events?.length}
            <ul class="list border state-events">
              {#each svc.Events as e}
                <li>
                  <span class="dot {e.State}"></span>
                  <div class="max"><div>{stateLabel(e.State)}{e.Reason ? " · " + e.Reason : ""}</div></div>
                  <span class="small-text secondary-text">{dateTime(e.At)}</span>
                </li>
              {/each}
            </ul>
          {:else if svc.Checks?.length}
            <p class="small-text secondary-text center-align">Sin cambios de estado en las últimas 24 horas.</p>
          {/if}
        {/if}
      </div>
    {/if}
    {#if seen.metrics && charts}
      <div class="tab-panel" hidden={tab !== "metrics"}>
        <div class="tab-toolbar"><Ranges /></div>
        <div class="hw-charts">
          {#each charts as c (c.Title)}<Chart spec={c} />{/each}
        </div>
        <p class="small-text secondary-text tab-note">Métricas de cada contenedor según Docker: la CPU en porcentaje de un núcleo y la memoria sin la caché de archivos, como docker stats.</p>
      </div>
    {/if}
    {#if seen.compose && stack}
      <div class="tab-panel" hidden={tab !== "compose"}>
        <ComposeTab {stack} active={tab === "compose"} {tabURLs} />
      </div>
    {/if}
  </ServiceShell>
{:else if data}
  <article class="small-round no-elevate surface-container-low center-align">
    <h6>Ese servicio no existe</h6>
    <p>Puede que se haya dado de baja o que su agent todavía no haya respondido.</p>
    <a class="btn tonal" href="/">Volver a Servicios</a>
  </article>
{/if}
