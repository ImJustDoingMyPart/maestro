<!--
  Los módulos de RAM de un host (memoryRow de internal/hub/hardware.go), en
  la misma caja de tabla que los contenedores.
-->
<script lang="ts">
  import { tr } from "$lib/i18n.ts";
  import type { MemoryRow } from "$lib/api.gen.ts";
  import CajaTabla from "$lib/components/CajaTabla.svelte";
  import * as Table from "$lib/components/ui/table/index.ts";

  let { modulos, ranuras }: { modulos: MemoryRow[]; ranuras: string } = $props();
</script>

<CajaTabla>
  <Table.Root>
    <Table.Header class="bg-muted">
      <Table.Row class="hover:bg-transparent">
        <Table.Head class="ps-4">{tr("Module", "Módulo")}</Table.Head>
        <Table.Head>{tr("Size", "Tamaño")}</Table.Head>
        <Table.Head>{tr("Type", "Tipo")}</Table.Head>
        <Table.Head>{tr("Speed", "Velocidad")}</Table.Head>
      </Table.Row>
    </Table.Header>
    <Table.Body>
      {#each modulos as m, i (i)}
        <Table.Row>
          <Table.Cell class="w-full max-w-0 ps-4">
            <span class="block font-medio wrap-anywhere whitespace-normal">{m.name}</span>
            {#if m.slot}<span class="text-muted-foreground block text-chico wrap-anywhere whitespace-normal">{m.slot}</span>{/if}
          </Table.Cell>
          <Table.Cell class="tabular-nums">{m.size}</Table.Cell>
          <Table.Cell>{m.type}</Table.Cell>
          <Table.Cell class="tabular-nums">
            {m.speed}
            {#if m.rated}<span class="text-muted-foreground block text-chico">{m.rated}</span>{/if}
          </Table.Cell>
        </Table.Row>
      {/each}
      <Table.Row class="hover:bg-transparent"><Table.Cell colspan={4} class="text-muted-foreground ps-4 text-chico">{ranuras}</Table.Cell></Table.Row>
    </Table.Body>
  </Table.Root>
</CajaTabla>
