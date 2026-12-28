<!--
  Una fila que se abre para ver un detalle. Cerrada dice qué hay adentro y,
  a la derecha, lo justo para saber si hace falta abrirla (nota). Van una
  debajo de otra dentro de una caja, separadas por su filete.
-->
<script lang="ts">
  import type { Snippet } from "svelte";
  import ChevronRight from "@lucide/svelte/icons/chevron-right";

  let { titulo, nota, children }: { titulo: string; nota?: Snippet; children: Snippet } = $props();
</script>

<details class="group border-t p-1">
  <summary class="hover:bg-muted focus-visible:ring-ring flex min-h-10 cursor-pointer list-none items-center gap-2 rounded-control px-3 py-2 outline-none focus-visible:ring-2 focus-visible:ring-inset">
    <ChevronRight class="text-muted-foreground size-4 shrink-0 transition-transform group-open:rotate-90" />
    <span class="text-muted-foreground min-w-0 flex-1 text-rotulo uppercase tracking-rotulo">{titulo}</span>
    {#if nota}<span class="text-muted-foreground shrink-0 text-chico">{@render nota()}</span>{/if}
  </summary>
  <div class="flex flex-col gap-3 px-3 pt-1 pb-3">{@render children()}</div>
</details>
