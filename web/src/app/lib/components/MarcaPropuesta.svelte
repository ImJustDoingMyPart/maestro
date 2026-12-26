<!--
  La marca de que un servicio de la portada tiene una propuesta de un agente
  que pide algo. No lleva a ningún lado: tocar la fila abre la hoja, y ahí
  está la propuesta con su botón. Va al lado del
  estado; sin lugar (y en el teléfono, al lado del nombre), queda el ícono.
-->
<script lang="ts">
  import { tr } from "$lib/i18n.ts";
  import Bot from "@lucide/svelte/icons/bot";
  import type { ProposalRow } from "$lib/api.gen.ts";
  import { Badge } from "$lib/components/ui/badge/index.ts";

  let { fila }: { fila: ProposalRow } = $props();
  const texto = $derived(
    fila.state === "pending" ? tr("Fix to review", "Arreglo para revisar") : fila.open ? tr("Fix in progress", "Arreglo en curso") : tr("Fix did not work", "El arreglo no sirvió"),
  );
</script>

<Badge variant="outline" title={fila.label} class={fila.level === "down" ? "text-mal" : fila.level === "degraded" ? "text-aviso" : ""}><Bot /><span class="max-xl:sr-only">{texto}</span></Badge>
