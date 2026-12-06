<!--
  El cuerpo de un visor de logs (web/src/viewer.ts, que lo maneja por sus
  clases): barra, superficie con scroll virtual, botón de ir al final y
  diálogo de una línea. Lo usan la pestaña Actividad y la salida de las
  acciones de Compose.
-->
<script>
  import LogToolbar from "./LogToolbar.svelte";

  let { label = "los logs" } = $props();
</script>

<LogToolbar {label} />
<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div class="log-scroll tab-surface" tabindex="0" aria-label={label}>
  <div class="log-spacer"></div>
  <div class="log-window"></div>
</div>
<button type="button" class="btn tonal log-bottom" hidden aria-label="Ir al final"><i>arrow_downward</i><span>Ir al final</span></button>
<dialog class="bottom log-detail">
  <nav>
    <h6 class="max small">Línea</h6>
    <button type="button" class="icon-btn" data-copy title="Copiar" aria-label="Copiar"><i>content_copy</i></button>
    <button type="button" class="icon-btn" data-close title="Cerrar" aria-label="Cerrar"><i>close</i></button>
  </nav>
  <div class="small-text secondary-text log-detail-meta"></div>
  <pre class="log-detail-text"></pre>
</dialog>
