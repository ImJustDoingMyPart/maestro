<!--
  Una propuesta en una lista: la página de propuestas y el aviso en la
  página del servicio.
-->
<script lang="ts">
  import { tr } from "$lib/i18n.ts";
  import type { ProposalRow } from "$lib/api.gen.ts";
  import { dateTime } from "$lib/format.ts";
  import { Button } from "$lib/components/ui/button/index.ts";
  import * as Item from "$lib/components/ui/item/index.ts";
  import Estado from "$lib/components/Estado.svelte";

  let { fila }: { fila: ProposalRow } = $props();
</script>

<Item.Root variant="outline">
  <Item.Media><Estado estado={fila.level} soloPunto /></Item.Media>
  <Item.Content>
    <Item.Title>{fila.project} · {fila.kind}</Item.Title>
    <Item.Description>{fila.label} · {fila.service}{tr(" on ", " en ")}{fila.host} · {dateTime(fila.changed)}</Item.Description>
  </Item.Content>
  <Item.Actions>
    <Button variant={fila.state === "pending" ? "default" : "outline"} size="sm" href={fila.href}>{fila.state === "pending" ? tr("Review", "Revisar") : tr("Open", "Abrir")}</Button>
  </Item.Actions>
</Item.Root>
