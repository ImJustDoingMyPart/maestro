<!--
  Visor de logs en vivo (web/src/viewer.ts): se conecta a stream (Server-Sent
  Events) al montarse y cierra la conexión al irse. replicas son los contenedores, si hay más de uno; activo es false
  mientras su pestaña está oculta.
-->
<script lang="ts">
  import { onMount } from "svelte";
  import { Viewer } from "../../../viewer.ts";
  import VisorCuerpo from "./VisorCuerpo.svelte";

  let { stream, replicas = [], activo = true, rotulo = "los logs" }: { stream: string; replicas?: string[]; activo?: boolean; rotulo?: string } = $props();
  let raiz: HTMLElement;
  let visor = $state.raw<Viewer | null>(null);

  onMount(() => {
    const v = new Viewer(raiz);
    visor = v;
    return () => v.destroy();
  });
  $effect(() => {
    visor?.setVisible(activo);
  });
</script>

<section class="relative flex flex-col gap-3" data-logs bind:this={raiz} data-stream={stream} data-replicas={replicas.length > 1 ? replicas.join(" ") : undefined}>
  <VisorCuerpo {rotulo} />
</section>
