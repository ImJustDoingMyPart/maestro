<!--
  Estado de un servicio: punto de color con su palabra (el color nunca va
  solo). soloPunto es para la esquina de una sigla, con la palabra como
  etiqueta accesible; texto cambia la palabra (Hardware dice "Sin
  respuesta" o el estado de una VM).
-->
<script lang="ts">
  import { Badge } from "$lib/components/ui/badge/index.ts";
  import { stateLabel } from "$lib/states.ts";
  import { cn } from "$lib/utils.ts";

  let { estado, soloPunto = false, texto }: { estado: string; soloPunto?: boolean; texto?: string } = $props();

  const puntos: Record<string, string> = { up: "bg-bien", degraded: "bg-aviso", down: "bg-mal", stopped: "bg-quieto" };
  const punto = $derived(puntos[estado] ?? "bg-muted-foreground");
</script>

{#if soloPunto}
  <span class={cn("block size-2 rounded-full", punto)} role="img" aria-label={texto ?? stateLabel(estado)}></span>
{:else}
  <Badge variant="outline">
    <span class={cn("size-2 rounded-full", punto)}></span>{texto ?? stateLabel(estado)}
  </Badge>
{/if}
