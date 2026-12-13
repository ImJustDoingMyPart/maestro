<!--
  Visor de logs en vivo (web/src/viewer.ts): se conecta a stream (Server-Sent
  Events) al montarse y cierra la conexión al irse. replicas son los contenedores, si hay más de uno; activo es false
  mientras su pestaña está oculta; fijo le da un alto fijo en vez de
  estirarlo hasta el borde de la ventana (dentro de una hoja).
-->
<script lang="ts">
  import { tr } from "$lib/i18n.ts";
  import { onMount } from "svelte";
  import { Viewer } from "../../../viewer.ts";
  import VisorCuerpo from "./VisorCuerpo.svelte";

  let { stream, replicas = [], activo = true, rotulo = tr("the logs", "los logs"), fijo = false }: { stream: string; replicas?: string[]; activo?: boolean; rotulo?: string; fijo?: boolean } = $props();
  let raiz: HTMLElement;
  let visor = $state.raw<Viewer | null>(null);

  onMount(() => {
    const v = new Viewer(raiz, { fit: !fijo });
    visor = v;
    return () => v.destroy();
  });
  $effect(() => {
    visor?.setVisible(activo);
  });
</script>

<section class="relative flex flex-col gap-3" data-logs data-fijo={fijo || undefined} bind:this={raiz} data-stream={stream} data-replicas={replicas.length > 1 ? replicas.join(" ") : undefined}>
  <VisorCuerpo {rotulo} />
</section>
