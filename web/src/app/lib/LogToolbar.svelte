<!--
  Barra de herramientas de un visor de logs: buscar, nivel y estado de la
  conexión. La lee web/src/viewer.ts por sus clases; live es solo para el
  muestrario, donde no hay un visor que escriba el estado.
-->
<script>
  import Segmented from "./Segmented.svelte";

  let { label = "Logs", live = false } = $props();
  let level = $state("all");
  const levels = [
    ["all", "Todo"],
    ["warn", "Avisos"],
    ["error", "Errores"],
  ];
</script>

<div class="tab-toolbar">
  <div class="field small prefix round border no-margin log-search">
    <i>search</i>
    <input type="search" placeholder="Buscar" aria-label={"Buscar en " + label} autocomplete="off" />
  </div>
  <div class="log-levels"><Segmented fit options={levels} value={level} label="Nivel" onchange={(v) => (level = v)} /></div>
  <span class="chip no-border surface-container log-status" role="status"><span class="dot {live ? 'up' : 'unknown'}"></span><span>{live ? "En vivo" : "Conectando…"}</span></span>
</div>
