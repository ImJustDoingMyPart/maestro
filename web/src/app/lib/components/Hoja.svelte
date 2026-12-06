<!--
  La hoja de detalle: desde la derecha en la computadora y desde abajo en
  el teléfono, con el mismo contenido.
-->
<script lang="ts">
  import type { Snippet } from "svelte";
  import * as Sheet from "$lib/components/ui/sheet/index.ts";
  import { celu } from "$lib/celu.svelte.ts";
  import { cn } from "$lib/utils.ts";

  let { abierta, cerrar, titulo, children }: { abierta: boolean; cerrar: () => void; titulo: string; children: Snippet } = $props();
</script>

<Sheet.Root open={abierta} onOpenChange={(o) => !o && cerrar()}>
  <Sheet.Content side={celu.si ? "bottom" : "right"} showCloseButton={false} class={cn("gap-0", celu.si ? "max-h-dvh rounded-t-flotante" : "w-full sm:max-w-dialogo")}>
    <Sheet.Title class="sr-only">{titulo}</Sheet.Title>
    {#if celu.si}<div class="bg-muted-foreground mx-auto mt-3 h-1 w-10 shrink-0 rounded-full opacity-30"></div>{/if}
    {@render children()}
  </Sheet.Content>
</Sheet.Root>
