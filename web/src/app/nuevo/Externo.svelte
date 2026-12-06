<!--
  Alta o edición de un servicio externo (/nuevo/externos/nuevo y
  /nuevo/externos/<id>): algo que Maestro no descubre y vigila con un check
  HTTP o TCP. Al guardar vuelve a la portada; si el hub rechaza algo, los
  errores vuelven en el JSON de la página.
-->
<script lang="ts">
  import Trash from "@lucide/svelte/icons/trash-2";
  import type { ExternalForm, PageData } from "$lib/api.gen.ts";
  import { submit, type Fields } from "$lib/api.ts";
  import { cargar } from "$lib/cargar.svelte.ts";
  import { Button } from "$lib/components/ui/button/index.ts";
  import { Checkbox } from "$lib/components/ui/checkbox/index.ts";
  import * as Dialog from "$lib/components/ui/dialog/index.ts";
  import * as Empty from "$lib/components/ui/empty/index.ts";
  import { Input } from "$lib/components/ui/input/index.ts";
  import { Label } from "$lib/components/ui/label/index.ts";
  import * as ToggleGroup from "$lib/components/ui/toggle-group/index.ts";
  import Marco from "./Marco.svelte";
  import Aviso from "./Aviso.svelte";

  let { demo = false }: { demo?: boolean } = $props();
  const id = location.pathname.replace(/^\/nuevo\/externos\/?/, "");
  const nuevo = id === "nuevo" || id === "";
  const url = nuevo ? "/externals/new" : "/externals/" + id;
  const pagina = cargar<Pick<PageData, "Ext">>(url);

  let f = $state<ExternalForm | null>(null);
  let errores = $state<string[]>([]);
  let guardando = $state(false);
  let borrar = $state(false);
  $effect(() => {
    const e = pagina.data?.Ext;
    f = e ? { ...e } : null;
    errores = e?.Errors ?? [];
  });

  async function guardar(e: SubmitEvent) {
    e.preventDefault();
    if (!f) return;
    guardando = true;
    const fields: Fields = {
      name: f.Name, group: f.Group, url: f.URL, description: f.Description, kind: f.Kind,
      target: f.Target, expect: f.Expect, interval: f.Interval, timeout: f.Timeout,
    };
    if (f.Redirects) fields.redirects = "1";
    const r = await submit<Pick<PageData, "Ext">>(f.ID ? "/externals/" + encodeURIComponent(f.ID) : "/externals", fields);
    guardando = false;
    if (r.ok) location.href = "/nuevo";
    else errores = r.data?.Ext?.Errors ?? [r.error ?? "No se pudo guardar."];
  }

  async function quitar() {
    if (!f) return;
    guardando = true;
    const r = await submit("/externals/" + encodeURIComponent(f.ID) + "/delete", {});
    guardando = false;
    if (r.ok) location.href = "/nuevo";
    else {
      borrar = false;
      errores = [r.error ?? "No se pudo borrar."];
    }
  }
</script>

<Marco titulo={nuevo ? "Nuevo servicio externo" : "Editar servicio externo"} {demo}>
  <p class="nota text-muted-foreground">Algo que Maestro no puede descubrir (el router, un sitio web) y se vigila con un check. El check push va solo en maestro.yaml: su token es un secreto.</p>
  <Aviso texto={pagina.error} />
  {#if errores.length}
    <div class="ring-mal rounded-caja p-3 ring-1" role="alert">
      <ul class="list-inside list-disc">{#each errores as e (e)}<li>{e}</li>{/each}</ul>
    </div>
  {/if}

  {#if f}
    <form class="grid max-w-pagina gap-6" onsubmit={guardar}>
      <div class="grid gap-4 md:grid-cols-2">
        <div class="grid gap-2"><Label for="ext-nombre">Nombre</Label><Input id="ext-nombre" bind:value={f.Name} maxlength={80} required autocomplete="off" /></div>
        <div class="grid gap-2">
          <Label for="ext-grupo">Grupo (vacío: Otros)</Label>
          <Input id="ext-grupo" bind:value={f.Group} maxlength={40} list="ext-grupos" autocomplete="off" />
          <datalist id="ext-grupos">{#each f.Groups ?? [] as g (g)}<option value={g}></option>{/each}</datalist>
        </div>
        <div class="grid gap-2"><Label for="ext-link">Link (opcional)</Label><Input id="ext-link" type="url" bind:value={f.URL} autocomplete="off" /></div>
        <div class="grid gap-2"><Label for="ext-desc">Descripción (opcional)</Label><Input id="ext-desc" bind:value={f.Description} maxlength={200} autocomplete="off" /></div>
      </div>

      <section class="grid gap-4">
        <div class="flex items-center gap-4">
          <h2 class="text-muted-foreground text-rotulo uppercase tracking-rotulo">Check</h2>
          <ToggleGroup.Root type="single" size="sm" value={f.Kind} onValueChange={(v) => f && v && (f.Kind = v)}>
            <ToggleGroup.Item value="http">HTTP</ToggleGroup.Item>
            <ToggleGroup.Item value="tcp">TCP</ToggleGroup.Item>
          </ToggleGroup.Root>
        </div>
        <div class="grid gap-4 md:grid-cols-2">
          <div class="grid gap-2 md:col-span-2">
            <Label for="ext-destino">{f.Kind === "tcp" ? "host:puerto (192.168.0.1:53)" : "URL (http://192.168.0.1/)"}</Label>
            <Input id="ext-destino" bind:value={f.Target} required autocomplete="off" />
          </div>
          {#if f.Kind !== "tcp"}
            <div class="grid gap-2"><Label for="ext-codigo">Código esperado (vacío: cualquier 2xx)</Label><Input id="ext-codigo" bind:value={f.Expect} inputmode="numeric" maxlength={3} autocomplete="off" /></div>
            <div class="flex items-center gap-2 md:pt-6"><Checkbox id="ext-redir" bind:checked={f.Redirects} /><Label for="ext-redir">Seguir redirecciones</Label></div>
          {/if}
          <div class="grid gap-2"><Label for="ext-cada">Cada cuánto (vacío: 60s)</Label><Input id="ext-cada" bind:value={f.Interval} autocomplete="off" /></div>
          <div class="grid gap-2"><Label for="ext-timeout">Timeout (vacío: 10s)</Label><Input id="ext-timeout" bind:value={f.Timeout} autocomplete="off" /></div>
        </div>
      </section>

      <div class="flex flex-wrap items-center gap-2">
        {#if f.ID}<Button variant="destructive" disabled={guardando || demo} onclick={() => (borrar = true)}><Trash />Borrar</Button>{/if}
        <Button variant="outline" href="/nuevo" class="ms-auto">Cancelar</Button>
        <Button type="submit" disabled={guardando || demo}>{f.ID ? "Guardar" : "Crear"}</Button>
      </div>
    </form>
  {:else if pagina.data}
    <Empty.Root class="border">
      <Empty.Header>
        <Empty.Title>Ese servicio externo no existe</Empty.Title>
        <Empty.Description>Puede que lo hayan borrado. Los que hay están en la portada.</Empty.Description>
      </Empty.Header>
      <Button href="/nuevo">Volver a Servicios</Button>
    </Empty.Root>
  {/if}
</Marco>

<Dialog.Root bind:open={borrar}>
  <Dialog.Content>
    <Dialog.Header>
      <Dialog.Title>Borrar {f?.Name}</Dialog.Title>
      <Dialog.Description>Se deja de vigilar y desaparece de la portada. Su historial de checks se va borrando con la compactación.</Dialog.Description>
    </Dialog.Header>
    <Dialog.Footer>
      <Button variant="outline" onclick={() => (borrar = false)}>Cancelar</Button>
      <Button variant="destructive" disabled={guardando} onclick={quitar}>Borrar</Button>
    </Dialog.Footer>
  </Dialog.Content>
</Dialog.Root>
