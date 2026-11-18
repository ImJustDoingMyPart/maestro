<!--
  El marco de la página de un servicio (o de un stack): cabecera, chips,
  motivos del estado y pestañas. Es el mismo en todas las pestañas y no se
  redibuja al cambiar de una a otra; lo de cada pestaña va en children.
  ontab(id, evento) avisa de un clic en una pestaña antes de navegar.
-->
<script>
  import SvcIcon from "./SvcIcon.svelte";
  import StatePill from "./StatePill.svelte";
  import ReportButton from "./ReportButton.svelte";
  import { stateLabel } from "./states.js";

  let { svc, tab, back = "/", ontab = null, children } = $props();

  const tabs = $derived(
    [
      { id: "activity", href: svc.PageURL, icon: "history", label: "Actividad" },
      { id: "metrics", href: svc.MetricsURL, icon: "monitoring", label: "Métricas" },
      { id: "compose", href: svc.StackURL, icon: "stacks", label: "Compose" },
    ].filter((t) => t.href),
  );

  const chipDot = (c) => (c.State === "running" ? (c.Health === "unhealthy" ? "down" : "up") : "down");
  const reasonIcon = (s) => (s === "down" ? "error" : s === "degraded" ? "warning" : "help");

  function click(e, id) {
    if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    ontab?.(id, e);
  }
</script>

<header class="transparent service-header">
  <nav>
    <a class="button circle transparent" href={back} title="Volver" aria-label="Volver a Servicios"><i>arrow_back</i></a>
    <span class="m l"><SvcIcon logo={svc.Logo} icon={svc.Icon} /></span>
    <div class="max">
      <h5 class="small">{svc.Name}</h5>
      <div class="small-text secondary-text">{svc.Description}</div>
    </div>
    <StatePill state={svc.State} label={stateLabel(svc.State)} />
    {#if svc.ReportURL}<ReportButton url={svc.ReportURL} />{/if}
    {#if svc.URL}
      <a class="btn tonal m l" href={svc.URL} target="_blank" rel="noopener"><i>open_in_new</i><span>Abrir</span></a>
    {/if}
  </nav>
</header>

<nav class="wrap small-space service-facts">
  <span class="chip no-border surface-container"><i>category</i><span>{svc.Source}</span></span>
  {#if svc.Host}<span class="chip no-border surface-container"><i>dns</i><span>{svc.Host}</span></span>{/if}
  {#each svc.Containers ?? [] as c (c.Name)}
    <span class="chip no-border surface-container" title={c.Image}>
      <span class="dot {chipDot(c)}"></span>
      <span>{c.Name} · {c.State}{c.Health ? " (" + c.Health + ")" : ""}{c.Restarts ? " · " + c.Restarts + " reinicios" : ""}</span>
    </span>
  {/each}
  {#each svc.Members ?? [] as m (m.Href + m.Name)}
    <a class="chip no-border surface-container" href={m.Href} title={stateLabel(m.State)}>
      <span class="dot {m.State}"></span><span>{m.Name}</span>
    </a>
  {/each}
  {#if svc.URL}<a class="chip no-border surface-container s" href={svc.URL} target="_blank" rel="noopener"><i>open_in_new</i><span>Abrir</span></a>{/if}
</nav>

{#if svc.Reasons?.length && svc.State !== "up"}
  <article class="small-round no-elevate state-reasons {svc.State}">
    <nav>
      <i>{reasonIcon(svc.State)}</i>
      <div class="max">{#each svc.Reasons as r}<div>{r}</div>{/each}</div>
    </nav>
  </article>
{/if}

<div class="tabs left-align service-tabs">
  {#each tabs as t (t.id)}
    <a href={t.href} class:active={tab === t.id} aria-current={tab === t.id ? "page" : null} onclick={(e) => click(e, t.id)}><i>{t.icon}</i><span>{t.label}</span></a>
  {/each}
</div>

{@render children?.()}
