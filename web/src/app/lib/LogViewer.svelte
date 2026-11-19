<!--
  Visor de logs (web/src/viewer.js): el de la pestaña Actividad. Se conecta
  a stream (Server-Sent Events) al montarse y cierra la conexión al irse.
  replicas son los nombres de los contenedores, si hay más de uno. active
  es false mientras su pestaña está oculta.
-->
<script>
  import { onMount } from "svelte";
  import { Viewer } from "../../viewer.js";
  import LogPane from "./LogPane.svelte";

  let { stream, replicas = [], active = true } = $props();
  let root;
  let viewer = $state.raw(null);

  onMount(() => {
    const v = new Viewer(root);
    viewer = v;
    return () => v.destroy();
  });

  $effect(() => {
    viewer?.setVisible(active);
  });
</script>

<section class="log-viewer" bind:this={root} data-stream={stream} data-replicas={replicas.length > 1 ? replicas.join(" ") : null}>
  <LogPane />
</section>
