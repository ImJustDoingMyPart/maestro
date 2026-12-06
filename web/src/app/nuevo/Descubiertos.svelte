<!--
  Descubiertos (/nuevo/descubiertos): unidades y timers de systemd, LXC y
  VMs de Proxmox que encontraron los agents, por host y con lo que falla
  primero. Mostrar los pasa a la portada; Volver a la bandeja los saca.
-->
<script lang="ts">
  import { nuevo } from "$lib/rutas.ts";
  import Eye from "@lucide/svelte/icons/eye";
  import FileText from "@lucide/svelte/icons/file-text";
  import Inbox from "@lucide/svelte/icons/inbox";
  import Radar from "@lucide/svelte/icons/radar";
  import ImageIcon from "@lucide/svelte/icons/image";
  import Search from "@lucide/svelte/icons/search";
  import type { FoundRow, PageData } from "$lib/api.gen.ts";
  import { post } from "$lib/api.ts";
  import { cargar } from "$lib/cargar.svelte.ts";
  import { Badge } from "$lib/components/ui/badge/index.ts";
  import { Button } from "$lib/components/ui/button/index.ts";
  import { Checkbox } from "$lib/components/ui/checkbox/index.ts";
  import * as Empty from "$lib/components/ui/empty/index.ts";
  import * as InputGroup from "$lib/components/ui/input-group/index.ts";
  import { Label } from "$lib/components/ui/label/index.ts";
  import Sigla from "$lib/components/Sigla.svelte";
  import { logoDe } from "$lib/format.ts";
  import Marco from "./Marco.svelte";
  import Aviso from "./Aviso.svelte";
  import Icono, { type ObjetivoIcono } from "./Icono.svelte";

  let { demo = false }: { demo?: boolean } = $props();
  const pagina = cargar<Pick<PageData, "Found">>("/discovered");

  let busqueda = $state("");
  let soloFallas = $state(false);
  let ocupado = $state("");
  let error = $state("");
  let icono = $state<ObjetivoIcono | null>(null);

  const falla = (r: FoundRow) => r.State === "down" || r.State === "degraded";
  function visible(r: FoundRow) {
    if (soloFallas && !falla(r)) return false;
    const q = busqueda.trim().toLowerCase();
    return !q || (r.Label + " " + r.Name + " " + r.Sub).toLowerCase().includes(q);
  }
  const hosts = $derived(
    (pagina.data?.Found ?? []).map((h) => ({ ...h, filas: (h.Rows ?? []).filter(visible) })).filter((h) => h.filas.length),
  );

  async function accion(url: string, key: string) {
    ocupado = key;
    error = await post(url, { key });
    ocupado = "";
    await pagina.recargar();
  }
</script>

<Marco titulo="Descubiertos" activo="Descubiertos" {demo}>
  <p class="nota text-muted-foreground">Unidades y timers de systemd, LXC y VMs de Proxmox que encontraron los agents. No van a la portada hasta que se los muestra; una unidad que falla avisa igual.</p>
  <Aviso texto={error || pagina.error} />
  {#if pagina.data?.Found?.length}
    <div class="flex flex-wrap items-center gap-4">
      <InputGroup.Root class="w-full sm:w-auto">
        <InputGroup.Input placeholder="Filtrar" aria-label="Filtrar descubiertos" bind:value={busqueda} />
        <InputGroup.Addon><Search /></InputGroup.Addon>
      </InputGroup.Root>
      <div class="flex items-center gap-2"><Checkbox id="solo-fallas" bind:checked={soloFallas} /><Label for="solo-fallas">Solo lo que falla</Label></div>
    </div>
    {#each hosts as h (h.Host)}
      <section class="flex flex-col gap-2">
        <div class="flex items-center gap-2">
          <h2 class="text-muted-foreground text-rotulo uppercase tracking-rotulo">{h.Host}</h2>
          {#if h.Failing}<Badge variant="destructive">{h.Failing} con fallas</Badge>{/if}
        </div>
        <div class="bg-card ring-border divide-y overflow-hidden rounded-caja ring-1">
          {#each h.filas as r (r.Key)}
            <div class="flex items-center gap-3 px-3 py-3">
              <Sigla nombre={r.Label} logo={logoDe(r.Logo)} estado={r.State} />
              <a href={nuevo(r.Href)} class="flex min-w-0 flex-1 flex-col hover:underline">
                <span class="truncate font-medio">{r.Label}</span>
                <span class="text-muted-foreground truncate text-chico" title={r.Sub}>{r.Sub}</span>
              </a>
              <Button variant="ghost" size="icon-sm" title="Cambiar ícono" aria-label={"Cambiar el ícono de " + r.Label} disabled={demo} onclick={() => (icono = { key: r.Key, name: r.Label, icon: r.IconSet })}><ImageIcon /></Button>
              {#if r.InFile}
                <Button variant="outline" size="sm" disabled title="Está declarado en maestro.yaml: se cambia ahí"><FileText /><span class="hidden sm:inline">En el archivo</span></Button>
              {:else if r.Shown}
                <Button variant="outline" size="sm" title="Sacarlo de la portada" disabled={demo || ocupado === r.Key} onclick={() => accion("/discovered/unshow", r.Key)}><Inbox /><span class="hidden sm:inline">Volver a la bandeja</span></Button>
              {:else}
                <Button size="sm" title="Pasarlo a la portada" disabled={demo || ocupado === r.Key} onclick={() => accion("/discovered/show", r.Key)}><Eye /><span class="hidden sm:inline">Mostrar</span></Button>
              {/if}
            </div>
          {/each}
        </div>
      </section>
    {/each}
    {#if !hosts.length}<p class="text-muted-foreground">Nada coincide con el filtro.</p>{/if}
  {:else if pagina.data}
    <Empty.Root class="border">
      <Empty.Header>
        <Empty.Media variant="icon"><Radar /></Empty.Media>
        <Empty.Title>Todavía no hay nada descubierto</Empty.Title>
        <Empty.Description>Las unidades de systemd y las LXC y VMs de Proxmox llegan con los agents de esos hosts.</Empty.Description>
      </Empty.Header>
    </Empty.Root>
  {/if}
</Marco>

<Icono objetivo={icono} cerrar={() => (icono = null)} guardado={pagina.recargar} />
