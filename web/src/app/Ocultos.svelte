<!--
  Ocultos (/hidden): lo que no se muestra en la portada pero se
  sigue vigilando. Mostrar lo devuelve; lo que oculta maestro.yaml no se
  cambia desde acá.
-->
<script lang="ts">
  import EyeOff from "@lucide/svelte/icons/eye-off";
  import Eye from "@lucide/svelte/icons/eye";
  import type { PageData } from "$lib/api.gen.ts";
  import { post } from "$lib/api.ts";
  import { cargar } from "$lib/cargar.svelte.ts";
  import { dateTime } from "$lib/format.ts";
  import { Button } from "$lib/components/ui/button/index.ts";
  import * as Empty from "$lib/components/ui/empty/index.ts";
  import * as Item from "$lib/components/ui/item/index.ts";
  import Marco from "./Marco.svelte";
  import Aviso from "./Aviso.svelte";

  let { demo = false }: { demo?: boolean } = $props();
  const pagina = cargar<Pick<PageData, "hidden">>("/hidden");
  let error = $state("");

  async function mostrar(key: string) {
    error = await post("/hidden/show", { key });
    await pagina.recargar();
  }
</script>

<Marco titulo="Ocultos" activo="Ocultos" {demo}>
  <p class="nota text-muted-foreground">No se muestran en la portada, pero se siguen vigilando y su página sigue existiendo.</p>
  <Aviso texto={error || pagina.error} />
  {#if pagina.data?.hidden?.length}
    <Item.Group class="max-w-pagina gap-2">
      {#each pagina.data.hidden as r (r.key)}
        <Item.Root variant="outline">
          <Item.Media variant="icon"><EyeOff /></Item.Media>
          <Item.Content>
            <Item.Title>{r.name}</Item.Title>
            <Item.Description>{r.detail} · {r.locked ? "lo oculta maestro.yaml" : "oculto el " + dateTime(r.at)}</Item.Description>
          </Item.Content>
          <Item.Actions>
            <Button variant="outline" size="sm" disabled={r.locked || demo} title={r.locked ? "Se muestra sacando hidden: true de maestro.yaml" : undefined} onclick={() => mostrar(r.key)}><Eye />Mostrar</Button>
          </Item.Actions>
        </Item.Root>
      {/each}
    </Item.Group>
  {:else if pagina.data}
    <Empty.Root class="border">
      <Empty.Header>
        <Empty.Media variant="icon"><Eye /></Empty.Media>
        <Empty.Title>Nada oculto</Empty.Title>
        <Empty.Description>Lo que ocultes desde el menú de un servicio aparece acá, y desde acá se vuelve a mostrar.</Empty.Description>
      </Empty.Header>
    </Empty.Root>
  {/if}
</Marco>
