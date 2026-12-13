<!--
  Descubiertos (/discovered): unidades y timers de systemd, LXC y
  VMs de Proxmox que encontraron los agents, por host y con lo que falla
  primero. Mostrar los pasa a la portada; Volver a la bandeja los saca.
-->
<script lang="ts">
  import { tr } from "$lib/i18n.ts";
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
  import Marco from "./Marco.svelte";
  import Aviso from "./Aviso.svelte";
  import Icono, { type ObjetivoIcono } from "./Icono.svelte";

  let { demo = false }: { demo?: boolean } = $props();
  const pagina = cargar<Pick<PageData, "found">>("/discovered");

  let busqueda = $state("");
  let soloFallas = $state(false);
  let ocupado = $state("");
  let error = $state("");
  let icono = $state<ObjetivoIcono | null>(null);

  const falla = (r: FoundRow) => r.state === "down" || r.state === "degraded";
  function visible(r: FoundRow) {
    if (soloFallas && !falla(r)) return false;
    const q = busqueda.trim().toLowerCase();
    return !q || (r.label + " " + r.name + " " + r.sub).toLowerCase().includes(q);
  }
  const hosts = $derived(
    (pagina.data?.found ?? []).map((h) => ({ ...h, filas: (h.rows ?? []).filter(visible) })).filter((h) => h.filas.length),
  );

  async function accion(url: string, key: string) {
    ocupado = key;
    error = await post(url, { key });
    ocupado = "";
    await pagina.recargar();
  }
</script>

<Marco titulo={tr("Discovered", "Descubiertos")} activo={tr("Discovered", "Descubiertos")} {demo}>
  <p class="nota text-muted-foreground">{tr("systemd units and timers, and Proxmox LXCs and VMs found by the agents. They do not go to the home page until you show them; a failing unit alerts anyway.", "Unidades y timers de systemd, LXC y VMs de Proxmox que encontraron los agents. No van a la portada hasta que se los muestra; una unidad que falla avisa igual.")}</p>
  <Aviso texto={error || pagina.error} />
  {#if pagina.data?.found?.length}
    <div class="flex flex-wrap items-center gap-4">
      <InputGroup.Root class="w-full sm:w-auto">
        <InputGroup.Input placeholder={tr("Filter", "Filtrar")} aria-label={tr("Filter discovered items", "Filtrar descubiertos")} bind:value={busqueda} />
        <InputGroup.Addon><Search /></InputGroup.Addon>
      </InputGroup.Root>
      <div class="flex items-center gap-2"><Checkbox id="solo-fallas" bind:checked={soloFallas} /><Label for="solo-fallas">{tr("Only what is failing", "Solo lo que falla")}</Label></div>
    </div>
    {#each hosts as h (h.host)}
      <section class="flex flex-col gap-2">
        <div class="flex items-center gap-2">
          <h2 class="text-muted-foreground text-rotulo uppercase tracking-rotulo">{h.host}</h2>
          {#if h.failing}<Badge variant="destructive">{h.failing} {tr("failing", "con fallas")}</Badge>{/if}
        </div>
        <div class="bg-card ring-border divide-y overflow-hidden rounded-caja ring-1">
          {#each h.filas as r (r.key)}
            <div class="flex items-center gap-3 px-3 py-3">
              <Sigla nombre={r.label} logo={r.logo} icono={r.icon} estado={r.state} />
              <a href={r.href} class="flex min-w-0 flex-1 flex-col hover:underline">
                <span class="truncate font-medio">{r.label}</span>
                <span class="text-muted-foreground truncate text-chico" title={r.sub}>{r.sub}</span>
              </a>
              <Button variant="ghost" size="icon-sm" title={tr("Change icon", "Cambiar ícono")} aria-label={tr("Change the icon of ", "Cambiar el ícono de ") + r.label} disabled={demo} onclick={() => (icono = { key: r.key, name: r.label, icon: r.iconSet })}><ImageIcon /></Button>
              {#if r.inFile}
                <Button variant="outline" size="sm" disabled title={tr("It is declared in maestro.yaml: change it there", "Está declarado en maestro.yaml: se cambia ahí")}><FileText /><span class="hidden sm:inline">{tr("In the file", "En el archivo")}</span></Button>
              {:else if r.shown}
                <Button variant="outline" size="sm" title={tr("Take it off the home page", "Sacarlo de la portada")} disabled={demo || ocupado === r.key} onclick={() => accion("/discovered/unshow", r.key)}><Inbox /><span class="hidden sm:inline">{tr("Back to the tray", "Volver a la bandeja")}</span></Button>
              {:else}
                <Button size="sm" title={tr("Put it on the home page", "Pasarlo a la portada")} disabled={demo || ocupado === r.key} onclick={() => accion("/discovered/show", r.key)}><Eye /><span class="hidden sm:inline">{tr("Show", "Mostrar")}</span></Button>
              {/if}
            </div>
          {/each}
        </div>
      </section>
    {/each}
    {#if !hosts.length}<p class="text-muted-foreground">{tr("Nothing matches the filter.", "Nada coincide con el filtro.")}</p>{/if}
  {:else if pagina.data}
    <Empty.Root class="border">
      <Empty.Header>
        <Empty.Media variant="icon"><Radar /></Empty.Media>
        <Empty.Title>{tr("Nothing discovered yet", "Todavía no hay nada descubierto")}</Empty.Title>
        <Empty.Description>{tr("systemd units and Proxmox LXCs and VMs arrive with the agents on those hosts.", "Las unidades de systemd y las LXC y VMs de Proxmox llegan con los agents de esos hosts.")}</Empty.Description>
      </Empty.Header>
    </Empty.Root>
  {/if}
</Marco>

<Icono objetivo={icono} cerrar={() => (icono = null)} guardado={pagina.recargar} />
