<!--
  El marco de la página de un servicio (o de un stack): cabecera, chips,
  motivos del estado y pestañas. Es el mismo en todas las pestañas y no se
  redibuja al cambiar de una a otra; lo de cada pestaña va en children.
  ontab(id, evento) avisa de un clic en una pestaña antes de navegar.
-->
<script>
  import SvcIcon from "./SvcIcon.svelte";
  import PageHead from "./PageHead.svelte";
  import StatePill from "./StatePill.svelte";
  import ReportButton from "./ReportButton.svelte";
  import { stateLabel } from "./states.ts";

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

<PageHead title={svc.Name} {back} lead={icon} sub={subline} actions={svc.URL || svc.ReportURL ? headActions : null} />
{#snippet icon()}<SvcIcon logo={svc.Logo} icon={svc.Icon} />{/snippet}
{#snippet subline()}
  <StatePill state={svc.State} label={stateLabel(svc.State)} />
  {#if svc.Description}<span title={svc.Description}>{svc.Description}</span>{/if}
{/snippet}
{#snippet headActions()}
  {#if svc.URL}<a class="btn tonal collapse" href={svc.URL} target="_blank" rel="noopener" title="Abrir" aria-label="Abrir"><i>open_in_new</i><span>Abrir</span></a>{/if}
  {#if svc.ReportURL}<ReportButton url={svc.ReportURL} />{/if}
{/snippet}

<nav class="page-bar">
  <span class="stat"><i>category</i><span>{svc.Source}</span></span>
  {#if svc.Host}<span class="stat"><i>dns</i><span>{svc.Host}</span></span>{/if}
  {#each svc.Containers ?? [] as c (c.Name)}
    <span class="stat" title={c.Image}>
      <span class="dot {chipDot(c)}"></span>
      <span>{c.Name} · {c.State}{c.Health ? " (" + c.Health + ")" : ""}{c.Restarts ? " · " + c.Restarts + " reinicios" : ""}</span>
    </span>
  {/each}
  {#each svc.Members ?? [] as m (m.Href + m.Name)}
    <a class="stat link" href={m.Href} title={stateLabel(m.State)}>
      <span class="dot {m.State}"></span><span>{m.Name}</span>
    </a>
  {/each}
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
