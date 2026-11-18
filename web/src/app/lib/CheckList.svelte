<!-- Los checks de un servicio, con su historial de las últimas 24 horas. -->
<script>
  import { stateLabel } from "./states.js";
  import { dateTime, time } from "./format.js";

  let { checks } = $props();
  const barTitle = (b) => dateTime(b.From) + " a " + time(b.To).slice(0, 5) + ": " + b.Summary;
</script>

<section class="checks">
  {#each checks as ch, i (ch.Kind + i)}
    <article class="small-round no-elevate surface-container-low check">
      <nav class="wrap small-space">
        <span class="dot {ch.State}" title={stateLabel(ch.State)}></span>
        <span class="bold">{ch.Kind}</span>
        {#if ch.Target}<span class="small-text secondary-text check-target">{ch.Target}</span>{/if}
        <div class="max"></div>
        {#if ch.Uptime}<span class="small-text" title="Disponibilidad en las últimas 24 horas">{ch.Uptime}</span>{/if}
      </nav>
      <div class="check-bars" role="img" aria-label="Historial de las últimas 24 horas">
        {#each ch.Bars ?? [] as b}<span class="bar {b.Class}" title={barTitle(b)}></span>{/each}
      </div>
      <div class="small-text secondary-text">
        {#if !time(ch.LastAt)}Todavía no corrió.{:else}{ch.Last}{ch.Latency ? " · " + ch.Latency : ""} · {time(ch.LastAt)}{/if}
        {#if ch.Cert}<span class:cert-warn={ch.CertWarn}>· {ch.Cert}</span>{/if}
      </div>
    </article>
  {/each}
</section>
