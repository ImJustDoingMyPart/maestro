<!--
  Barra de herramientas de la pestaña Compose: qué archivo se edita y las
  acciones del stack. web/src/compose.js escucha los botones (data-action) y
  el selector (data-value).
-->
<script>
  import Segmented from "./Segmented.svelte";

  let { files, file, onfile } = $props();
</script>

<div class="tab-toolbar">
  <div class="file-tabs"><Segmented fit options={files} value={file} label="Archivo" onchange={onfile} /></div>
  <div class="tab-toolbar-end">
    <button type="button" class="btn filled" data-action="up" title="docker compose up -d"><i>play_arrow</i><span>Up</span></button>
    <button type="button" class="btn tonal" data-action="restart" title="docker compose restart"><i>restart_alt</i><span>Restart</span></button>
    <button type="button" class="btn tonal" data-action="pull" title="docker compose pull"><i>download</i><span>Pull</span></button>
    <button type="button" class="btn danger" data-action="down" title="docker compose down"><i>stop</i><span>Down</span></button>
  </div>
</div>
