<!--
  Estado de un servicio: punto de color con su palabra (el color nunca va
  solo). soloPunto es para la esquina de una sigla, con la palabra como
  etiqueta accesible.
-->
<script lang="ts">
  import { Badge } from "$lib/components/ui/badge/index.ts";
  import { stateLabel } from "$lib/states.ts";
  import { cn } from "$lib/utils.ts";

  let { estado, soloPunto = false }: { estado: string; soloPunto?: boolean } = $props();

  const puntos: Record<string, string> = { up: "bg-bien", degraded: "bg-aviso", down: "bg-mal", stopped: "bg-quieto" };
  const punto = $derived(puntos[estado] ?? "bg-muted-foreground");
</script>

{#if soloPunto}
  <span class={cn("block size-2 rounded-full", punto)} role="img" aria-label={stateLabel(estado)}></span>
{:else}
  <Badge variant="outline">
    <span class={cn("size-2 rounded-full", punto)}></span>{stateLabel(estado)}
  </Badge>
{/if}
