<!--
  Alta o edición de un servicio externo (/externals/new y
  /externals/<id>): algo que Maestro no descubre y vigila con un check
  HTTP o TCP. Al guardar vuelve a la portada; si el hub rechaza algo, los
  errores vuelven en el JSON de la página.
-->
<script lang="ts">
  import { tr } from "$lib/i18n.ts";
  import { ir } from "$lib/ruta.svelte.ts";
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
  const id = location.pathname.replace(/^\/externals\/?/, "");
  const nuevo = id === "new" || id === "";
  const url = nuevo ? "/externals/new" : "/externals/" + id;
  const pagina = cargar<Pick<PageData, "ext">>(url);

  let f = $state<ExternalForm | null>(null);
  let errores = $state<string[]>([]);
  let guardando = $state(false);
  let borrar = $state(false);
  $effect(() => {
    const e = pagina.data?.ext;
    f = e ? { ...e } : null;
    errores = e?.errors ?? [];
  });

  async function guardar(e: SubmitEvent) {
    e.preventDefault();
    if (!f) return;
    guardando = true;
    const fields: Fields = {
      name: f.name, group: f.group, url: f.url, description: f.description, kind: f.kind,
      target: f.target, expect: f.expect, interval: f.interval, timeout: f.timeout,
    };
    if (f.redirects) fields.redirects = "1";
    const r = await submit<Pick<PageData, "ext">>(f.id ? "/externals/" + encodeURIComponent(f.id) : "/externals", fields);
    guardando = false;
    if (r.ok) ir("/");
    else errores = r.data?.ext?.errors ?? [r.error ?? tr("Could not save.", "No se pudo guardar.")];
  }

  async function quitar() {
    if (!f) return;
    guardando = true;
    const r = await submit("/externals/" + encodeURIComponent(f.id) + "/delete", {});
    guardando = false;
    if (r.ok) ir("/");
    else {
      borrar = false;
      errores = [r.error ?? tr("Could not delete.", "No se pudo borrar.")];
    }
  }
</script>

<Marco titulo={nuevo ? tr("New external service", "Nuevo servicio externo") : tr("Edit external service", "Editar servicio externo")} {demo}>
  <p class="nota text-muted-foreground">{tr("Something Maestro cannot discover (the router, a website), monitored with a check. Push checks go only in maestro.yaml: their token is a secret.", "Algo que Maestro no puede descubrir (el router, un sitio web) y se vigila con un check. El check push va solo en maestro.yaml: su token es un secreto.")}</p>
  <Aviso texto={pagina.error} />
  {#if errores.length}
    <div class="ring-mal rounded-caja p-3 ring-1" role="alert">
      <ul class="list-inside list-disc">{#each errores as e (e)}<li>{e}</li>{/each}</ul>
    </div>
  {/if}

  {#if f}
    <form class="grid max-w-pagina gap-6" onsubmit={guardar}>
      <div class="grid gap-4 md:grid-cols-2">
        <div class="grid gap-2"><Label for="ext-nombre">{tr("Name", "Nombre")}</Label><Input id="ext-nombre" bind:value={f.name} maxlength={80} required autocomplete="off" /></div>
        <div class="grid gap-2">
          <Label for="ext-grupo">{tr("Group (empty: Other)", "Grupo (vacío: Otros)")}</Label>
          <Input id="ext-grupo" bind:value={f.group} maxlength={40} list="ext-grupos" autocomplete="off" />
          <datalist id="ext-grupos">{#each f.groups ?? [] as g (g)}<option value={g}></option>{/each}</datalist>
        </div>
        <div class="grid gap-2"><Label for="ext-link">{tr("Link (optional)", "Link (opcional)")}</Label><Input id="ext-link" type="url" bind:value={f.url} autocomplete="off" /></div>
        <div class="grid gap-2"><Label for="ext-desc">{tr("Description (optional)", "Descripción (opcional)")}</Label><Input id="ext-desc" bind:value={f.description} maxlength={200} autocomplete="off" /></div>
      </div>

      <section class="grid gap-4">
        <div class="flex items-center gap-4">
          <h2 class="text-muted-foreground text-rotulo uppercase tracking-rotulo">Check</h2>
          <ToggleGroup.Root type="single" size="sm" value={f.kind} onValueChange={(v) => f && v && (f.kind = v)}>
            <ToggleGroup.Item value="http">HTTP</ToggleGroup.Item>
            <ToggleGroup.Item value="tcp">TCP</ToggleGroup.Item>
          </ToggleGroup.Root>
        </div>
        <div class="grid gap-4 md:grid-cols-2">
          <div class="grid gap-2 md:col-span-2">
            <Label for="ext-destino">{f.kind === "tcp" ? tr("host:port (192.168.0.1:53)", "host:puerto (192.168.0.1:53)") : "URL (http://192.168.0.1/)"}</Label>
            <Input id="ext-destino" bind:value={f.target} required autocomplete="off" />
          </div>
          {#if f.kind !== "tcp"}
            <div class="grid gap-2"><Label for="ext-codigo">{tr("Expected code (empty: any 2xx)", "Código esperado (vacío: cualquier 2xx)")}</Label><Input id="ext-codigo" bind:value={f.expect} inputmode="numeric" maxlength={3} autocomplete="off" /></div>
            <div class="flex items-center gap-2 md:pt-6"><Checkbox id="ext-redir" bind:checked={f.redirects} /><Label for="ext-redir">{tr("Follow redirects", "Seguir redirecciones")}</Label></div>
          {/if}
          <div class="grid gap-2"><Label for="ext-cada">{tr("How often (empty: 60s)", "Cada cuánto (vacío: 60s)")}</Label><Input id="ext-cada" bind:value={f.interval} autocomplete="off" /></div>
          <div class="grid gap-2"><Label for="ext-timeout">{tr("Timeout (empty: 10s)", "Timeout (vacío: 10s)")}</Label><Input id="ext-timeout" bind:value={f.timeout} autocomplete="off" /></div>
        </div>
      </section>

      <div class="flex flex-wrap items-center gap-2">
        {#if f.id}<Button variant="destructive" disabled={guardando || demo} onclick={() => (borrar = true)}><Trash />{tr("Delete", "Borrar")}</Button>{/if}
        <Button variant="outline" href="/" class="ms-auto">{tr("Cancel", "Cancelar")}</Button>
        <Button type="submit" disabled={guardando || demo}>{f.id ? tr("Save", "Guardar") : tr("Create", "Crear")}</Button>
      </div>
    </form>
  {:else if pagina.data}
    <Empty.Root class="border">
      <Empty.Header>
        <Empty.Title>{tr("That external service does not exist", "Ese servicio externo no existe")}</Empty.Title>
        <Empty.Description>{tr("It may have been deleted. The existing ones are on the home page.", "Puede que lo hayan borrado. Los que hay están en la portada.")}</Empty.Description>
      </Empty.Header>
      <Button href="/">{tr("Back to Services", "Volver a Servicios")}</Button>
    </Empty.Root>
  {/if}
</Marco>

<Dialog.Root bind:open={borrar}>
  <Dialog.Content>
    <Dialog.Header>
      <Dialog.Title>{tr("Delete", "Borrar")} {f?.name}</Dialog.Title>
      <Dialog.Description>{tr("It stops being monitored and disappears from the home page. Its check history is removed over time by compaction.", "Se deja de vigilar y desaparece de la portada. Su historial de checks se va borrando con la compactación.")}</Dialog.Description>
    </Dialog.Header>
    <Dialog.Footer>
      <Button variant="outline" onclick={() => (borrar = false)}>{tr("Cancel", "Cancelar")}</Button>
      <Button variant="destructive" disabled={guardando} onclick={quitar}>{tr("Delete", "Borrar")}</Button>
    </Dialog.Footer>
  </Dialog.Content>
</Dialog.Root>
