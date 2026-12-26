<!--
  Los módulos de RAM de un host (memoryRow de internal/hub/hardware.go), en
  las mismas filas que Descubiertos. Los textos no se cortan: en el celular
  siguen en otra línea.
-->
<script lang="ts">
  import type { MemoryRow } from "$lib/api.gen.ts";

  let { modulos, ranuras }: { modulos: MemoryRow[]; ranuras: string } = $props();
</script>

<div class="bg-card ring-border divide-y overflow-hidden rounded-caja ring-1">
  {#each modulos as m, i (i)}
    <div class="flex items-center gap-3 px-3 py-3">
      <div class="flex min-w-0 flex-1 flex-col">
        <span class="font-medio wrap-anywhere">{m.name}</span>
        {#if m.detail}<span class="text-muted-foreground text-chico wrap-anywhere">{m.detail}</span>{/if}
      </div>
      {#if m.slow}<span class="text-muted-foreground text-chico text-end tabular-nums">{m.slow}</span>{/if}
    </div>
  {/each}
  <p class="text-muted-foreground px-3 py-3 text-chico">{ranuras}</p>
</div>
