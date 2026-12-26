<!--
  Hardware (/hardware?host=…): un host por vez, con pestañas para
  pasar a los demás. Se refresca cada 15 segundos (lo que tarda el hub en
  consultar a los agents); los gráficos se refrescan solos, cada minuto.

  Modo edición, por host: arrastrar tarjetas, gráficos y secciones para
  ordenarlos, el ojo para ocultarlos, y arrastrar las pestañas de los
  hosts (el primero es el que se abre al entrar). Cada cambio se guarda
  enseguida; si el hub lo rechaza, se recarga lo que había.
-->
<script lang="ts">
  import { tr } from "$lib/i18n.ts";
  import { ir } from "$lib/ruta.svelte.ts";
  import { onMount } from "svelte";
  import type { SortableEvent } from "sortablejs";
  import ChevronRight from "@lucide/svelte/icons/chevron-right";
  import ArrowDown from "@lucide/svelte/icons/arrow-down";
  import ArrowUp from "@lucide/svelte/icons/arrow-up";
  import GripVertical from "@lucide/svelte/icons/grip-vertical";
  import Server from "@lucide/svelte/icons/server";
  import Hourglass from "@lucide/svelte/icons/hourglass";
  import type { HostHardware, PageData } from "$lib/api.gen.ts";
  import { post } from "$lib/api.ts";
  import { cargar } from "$lib/cargar.svelte.ts";
  import { dateTime } from "$lib/format.ts";
  import { sortable } from "$lib/sortable.ts";
  import { cn } from "$lib/utils.ts";
  import * as Empty from "$lib/components/ui/empty/index.ts";
  import { Label } from "$lib/components/ui/label/index.ts";
  import { Switch } from "$lib/components/ui/switch/index.ts";
  import * as Table from "$lib/components/ui/table/index.ts";
  import CajaTabla from "$lib/components/CajaTabla.svelte";
  import Estado from "$lib/components/Estado.svelte";
  import Grafico from "$lib/components/Grafico.svelte";
  import Ojo from "$lib/components/Ojo.svelte";
  import Rangos from "$lib/components/Rangos.svelte";
  import Sigla from "$lib/components/Sigla.svelte";
  import Marco from "./Marco.svelte";
  import Aviso from "./Aviso.svelte";
  import Memoria from "./Memoria.svelte";
  import TarjetaHw from "./TarjetaHw.svelte";
  import Icono, { type ObjetivoIcono } from "./Icono.svelte";

  let { demo = false }: { demo?: boolean } = $props();
  const pagina = cargar<Pick<PageData, "hardware" | "hwHost" | "live">>("/hardware" + location.search);

  let editando = $state(false);
  let arrastrando = false;
  let error = $state("");
  let icono = $state<ObjetivoIcono | null>(null);

  const hosts = $derived(pagina.data?.hardware ?? []);
  const elegido = $derived(pagina.data?.hwHost ?? "");
  const h = $derived(hosts.find((x) => x.name === elegido));
  const editable = $derived(!demo && !!pagina.data?.live);
  // Una PC de uso diario que no responde está apagada o sin red: no es una
  // falla. Si la máquina contesta y el agent no, sí hay algo que mirar.
  const apagada = (x: HostHardware) => x.personal && !x.ok;
  const punto = (x: HostHardware): { estado: string; texto?: string } => {
    if (x.stale) return { estado: "degraded", texto: tr("Stale data", "Datos viejos") };
    if (x.ok) return { estado: "up" };
    if (!x.personal) return { estado: "down", texto: tr("Not responding", "Sin respuesta") };
    if (x.agentDown) return { estado: "degraded", texto: tr("On, agent not responding", "Prendida, sin agent") };
    return { estado: "stopped", texto: tr("Off or offline", "Apagada o sin conexión") };
  };
  function detalle(x: HostHardware): string {
    const viejo = apagada(x) || x.stale;
    const ultimo = viejo && dateTime(x.at);
    const tiempo = viejo ? ultimo && tr("last data: ", "último dato: ") + ultimo : x.uptime && tr("up for ", "encendido hace ") + x.uptime;
    return [x.info.cpu_model, tiempo].filter(Boolean).join(" · ");
  }

  onMount(() => {
    // Seguir editando al pasar a otro host desde su pestaña.
    try {
      if (sessionStorage.getItem("maestro.hwEditando")) {
        sessionStorage.removeItem("maestro.hwEditando");
        editando = true;
      }
    } catch {}
    const quieto = () => !document.hidden && !editando && !arrastrando;
    const t = setInterval(() => quieto() && pagina.recargar(), 15000);
    const vis = () => quieto() && pagina.recargar();
    document.addEventListener("visibilitychange", vis);
    return () => {
      clearInterval(t);
      document.removeEventListener("visibilitychange", vis);
    };
  });

  function editar(on: boolean) {
    editando = on;
    if (!on) pagina.recargar();
  }
  function pestania() {
    if (!editando) return;
    try {
      sessionStorage.setItem("maestro.hwEditando", "1");
    } catch {}
  }

  async function mandar(url: string, fields: Record<string, string | string[]>) {
    const err = await post(url, { host: elegido, ...fields });
    error = err;
    if (err) await pagina.recargar(); // deshace lo que no se guardó
  }

  // El ojo: oculta o muestra una pieza (tarjeta, gráfico o sección).
  function alternar(it: { id: string; hidden: boolean }) {
    it.hidden = !it.hidden;
    mandar("/hardware/hidden", { item: it.id, hidden: it.hidden ? "1" : "0" });
  }

  // Las listas que se ordenan, por nombre.
  type Lista = "sections" | "storage" | "tiles" | "charts" | "guestCards" | "guestCharts";
  const arrastre = (on: boolean) => (arrastrando = on);
  function ordenar(host: HostHardware, lista: Lista) {
    return sortable(
      editando && {
        draggable: "[data-hw-item]",
        // Con manija también en las tarjetas: en el teléfono, apretar una
        // tarjeta abre su enlace o el menú del navegador, no el arrastre.
        handle: lista === "sections" ? "[data-manija-seccion]" : "[data-manija]",
        filter: "[data-hw-ojo]",
        ondrag: arrastre,
        onmove: (e: SortableEvent) => {
          const l = host[lista];
          if (!l || e.oldDraggableIndex == null || e.newDraggableIndex == null) return;
          const [it] = l.splice(e.oldDraggableIndex, 1);
          l.splice(e.newDraggableIndex, 0, it as never);
          mandar("/hardware/order", { item: l.map((x) => x.id) });
        },
      },
    );
  }
  const ordenarHosts = $derived(
    sortable(
      editando && {
        draggable: "[data-host]",
        ondrag: arrastre,
        onmove: (e: SortableEvent) => {
          const l = pagina.data?.hardware;
          if (!l || e.oldDraggableIndex == null || e.newDraggableIndex == null) return;
          const [it] = l.splice(e.oldDraggableIndex, 1);
          l.splice(e.newDraggableIndex, 0, it);
          post("/hardware/hosts", { host: l.map((x) => x.name) }).then((err) => (error = err));
        },
      },
    ),
  );

  // Los stacks abiertos de la tabla de contenedores.
  let abiertos = $state(new Set<string>());
  function alternarStack(n: string) {
    const s = new Set(abiertos);
    if (!s.delete(n)) s.add(n);
    abiertos = s;
  }

  const grilla = "grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4";
  const grillaGraficos = "grid grid-cols-1 gap-4 lg:grid-cols-2";
</script>

{#snippet acciones()}
  <div class="flex flex-wrap items-center gap-4">
    <Rangos />
    {#if editable}
      <div class="flex items-center gap-2">
        <Switch id="editar" checked={editando} onCheckedChange={editar} />
        <Label for="editar" class="text-rotulo uppercase tracking-rotulo">{tr("Edit", "Editar")}</Label>
      </div>
    {/if}
  </div>
{/snippet}

<Marco titulo="Hardware" activo="Hardware" sub={h ? h.name : ""} {acciones} {demo}>
  <Aviso texto={error || pagina.error} />

  {#if pagina.data && !hosts.length}
    <Empty.Root class="border">
      <Empty.Header>
        <Empty.Media variant="icon"><Server /></Empty.Media>
        <Empty.Title>{tr("No hosts with an agent", "Sin hosts con agent")}</Empty.Title>
        <Empty.Description>{tr("Hosts with an agent are declared in maestro.yaml.", "Los hosts con agent se declaran en maestro.yaml.")}</Empty.Description>
      </Empty.Header>
    </Empty.Root>
  {/if}

  {#if hosts.length > 1}
    <nav class="flex flex-wrap gap-2 border-b pb-2" aria-label="Hosts" {@attach ordenarHosts}>
      {#each hosts as x (x.name)}
        {@const url = "/hardware?host=" + encodeURIComponent(x.name)}
        {@const clase = cn("flex items-center gap-2 rounded-control px-3 py-1 text-rotulo uppercase tracking-rotulo", x.name === elegido ? "bg-primary text-primary-foreground" : "hover:bg-muted", editando && "cursor-grab touch-none")}
        <!-- En modo edición la pestaña es un botón: en el teléfono, mantener
             apretado un enlace abre el menú del navegador y no el arrastre. -->
        {#if editando}
          <button type="button" data-host={x.name} class={clase} aria-current={x.name === elegido ? "page" : undefined} onclick={() => { pestania(); ir(url); }}>
            <Estado {...punto(x)} soloPunto />{x.name}
          </button>
        {:else}
          <a data-host={x.name} href={url} aria-current={x.name === elegido ? "page" : undefined} class={clase}>
            <Estado {...punto(x)} soloPunto />{x.name}
          </a>
        {/if}
      {/each}
    </nav>
  {/if}

  {#if h}
    {#if editando}
      <p class="nota text-muted-foreground">{tr(`Drag cards, charts and sections (by their handle) to sort them, and use the eye to hide them; it applies only to ${h.name}.`, `Arrastrá las tarjetas, los gráficos y las secciones (desde su manija) para ordenarlos, y usá el ojo para ocultarlos; vale solo para ${h.name}.`)}{#if hosts.length > 1} {tr("Host tabs can be dragged too: the first one is what opens when you enter.", "Las pestañas de los hosts también se arrastran: el primero es el que se abre al entrar.")}{/if}</p>
    {/if}

    <div class="flex items-center gap-4">
      <span class="bg-muted flex size-10 items-center justify-center rounded-caja"><Server class="size-4" /></span>
      <div class="flex min-w-0 flex-1 flex-col">
        <span class="font-medio">{h.name}{#if h.info.hostname && h.info.hostname !== h.name}<span class="text-muted-foreground ms-2">{h.info.hostname}</span>{/if}</span>
        <span class="text-muted-foreground truncate text-chico">{detalle(h)}</span>
      </div>
      {#if !h.ok || h.stale}<Estado {...punto(h)} />{/if}
    </div>

    <!-- De una PC apagada desde antes de que arrancara el hub no hay nada
         que mostrar, y no es que el agent sea viejo. -->
    {#if (h.noSystem || h.waiting) && !apagada(h)}
      <Empty.Root class="border">
        <Empty.Header>
          <Empty.Media variant="icon"><Hourglass /></Empty.Media>
          <Empty.Title>{h.noSystem ? tr("The agent sends no metrics", "El agent no manda métricas") : tr("The agent just started", "El agent recién arranca")}</Empty.Title>
          <Empty.Description>{h.noSystem ? tr(`It is from an older version: update it to see the hardware of ${h.name}.`, `Es de una versión anterior: actualizalo para ver el hardware de ${h.name}.`) : tr("Metrics show up with the second sample, in about 15 seconds.", "Las métricas aparecen con la segunda muestra, en unos 15 segundos.")}</Empty.Description>
        </Empty.Header>
      </Empty.Root>
    {/if}

    <div class="flex flex-col gap-8" {@attach ordenar(h, "sections")}>
      {#each h.sections ?? [] as sec (sec.id)}
        <section class={cn("flex flex-col gap-3", sec.hidden && !editando && "hidden")} data-hw-item={sec.id}>
          <div class="flex items-center gap-2">
            {#if editando}<span data-manija-seccion class="text-muted-foreground cursor-grab touch-none [&_svg]:size-4" title={tr("Drag the section", "Arrastrar la sección")}><GripVertical /></span>{/if}
            <h2 class={cn("text-muted-foreground text-rotulo uppercase tracking-rotulo", sec.hidden && "line-through")}>{sec.title}</h2>
            {#if editando}<Ojo oculto={sec.hidden} onclick={() => alternar(sec)} />{/if}
          </div>
          {#if !sec.hidden || editando}
            <div class={cn("flex flex-col gap-4", sec.hidden && "opacity-50")}>
              {#if sec.id === "section:storage"}
                <div class={grilla} {@attach ordenar(h, "storage")}>
                  {#each h.storage ?? [] as c (c.id || c.title)}<TarjetaHw {c} {editando} alternar={() => alternar(c)} cambiarIcono={() => (icono = { key: c.key, name: c.title, icon: c.iconSet })} />{/each}
                </div>
                {#if h.fsChart}<Grafico spec={h.fsChart} />{/if}
              {:else if sec.id === "section:tiles"}
                <div class={grilla} {@attach ordenar(h, "tiles")}>
                  {#each h.tiles ?? [] as c (c.id || c.title)}<TarjetaHw {c} {editando} alternar={() => alternar(c)} cambiarIcono={() => (icono = { key: c.key, name: c.title, icon: c.iconSet })} />{/each}
                </div>
              {:else if sec.id === "section:charts"}
                <div class={grillaGraficos} {@attach ordenar(h, "charts")}>
                  {#each h.charts ?? [] as c (c.id || c.title)}<Grafico spec={c} {editando} alternar={() => alternar(c)} />{/each}
                </div>
              {:else if sec.id === "section:guests"}
                <div class={grilla} {@attach ordenar(h, "guestCards")}>
                  {#each h.guestCards ?? [] as c (c.id || c.title)}<TarjetaHw {c} {editando} alternar={() => alternar(c)} cambiarIcono={() => (icono = { key: c.key, name: c.title, icon: c.iconSet })} />{/each}
                </div>
                <div class={grillaGraficos} {@attach ordenar(h, "guestCharts")}>
                  {#each h.guestCharts ?? [] as c (c.id || c.title)}<Grafico spec={c} {editando} alternar={() => alternar(c)} />{/each}
                </div>
              {:else if sec.id === "section:containers"}
                {@render contenedores(h)}
              {:else if sec.id === "section:memory"}
                <Memoria modulos={h.memory ?? []} ranuras={h.memorySlots} />
              {/if}
            </div>
          {/if}
        </section>
      {/each}
    </div>

    {#if h.errors?.length}
      <details class="text-muted-foreground text-chico">
        <summary class="cursor-pointer">{tr("The agent reported", "El agent avisó")} {h.errors.length} {h.errors.length === 1 ? tr("problem", "problema") : tr("problems", "problemas")} {tr("while reading", "al leer")}</summary>
        <ul class="mt-2 list-inside list-disc">{#each h.errors as e (e)}<li>{e}</li>{/each}</ul>
      </details>
    {/if}
  {/if}
</Marco>

<Icono objetivo={icono} cerrar={() => (icono = null)} guardado={pagina.recargar} />

{#snippet red(rx: string, tx: string)}
  <span class="inline-flex items-center gap-1 [&_svg]:size-3"><ArrowDown aria-label={tr("Receives", "Recibe")} />{rx}<ArrowUp class="ms-2" aria-label={tr("Sends", "Envía")} />{tx}</span>
{/snippet}

{#snippet contenedores(host: HostHardware)}
  <CajaTabla>
    <Table.Root>
      <Table.Header class="bg-muted">
        <Table.Row class="hover:bg-transparent">
          <Table.Head class="ps-4">{tr("Stack or container", "Stack o contenedor")}</Table.Head>
          <Table.Head>CPU</Table.Head>
          <Table.Head class="hidden md:table-cell">{tr("Network", "Red")}</Table.Head>
          <Table.Head>{tr("Memory", "Memoria")}</Table.Head>
        </Table.Row>
      </Table.Header>
      <Table.Body>
        {#each host.containers ?? [] as r (r.name)}
          {@const abierto = abiertos.has(r.name)}
          <Table.Row class={cn(r.members?.length && "cursor-pointer")} onclick={() => r.members?.length && alternarStack(r.name)}>
            <Table.Cell class="max-w-0 ps-4">
              <div class="flex items-center gap-3">
                <Sigla nombre={r.name} logo={r.logo} icono={r.icon} />
                {#if r.members?.length}
                  <span class="truncate font-medio">{r.name}</span>
                  <span class="text-muted-foreground text-chico tabular-nums">{r.members.length}</span>
                  <ChevronRight class={cn("text-muted-foreground size-4 shrink-0 transition-transform", abierto && "rotate-90")} />
                {:else if r.href}
                  <a class="truncate font-medio hover:underline" href={r.href}>{r.name}</a>
                {:else}
                  <span class="truncate font-medio">{r.name}</span>
                {/if}
              </div>
            </Table.Cell>
            <Table.Cell class="tabular-nums">{r.cpu}</Table.Cell>
            <Table.Cell class="text-muted-foreground hidden tabular-nums md:table-cell">{@render red(r.netRx, r.netTx)}</Table.Cell>
            <Table.Cell class="tabular-nums">{r.mem}</Table.Cell>
          </Table.Row>
          {#if abierto}
            {#each r.members ?? [] as m (m.name)}
              <Table.Row class="bg-muted/50">
                <Table.Cell class="max-w-0 ps-16">
                  {#if m.href}<a class="block truncate hover:underline" href={m.href}>{m.name}</a>{:else}<span class="block truncate">{m.name}</span>{/if}
                </Table.Cell>
                <Table.Cell class="tabular-nums">{m.cpu}</Table.Cell>
                <Table.Cell class="text-muted-foreground hidden tabular-nums md:table-cell">{@render red(m.netRx, m.netTx)}</Table.Cell>
                <Table.Cell class="tabular-nums">{m.mem}</Table.Cell>
              </Table.Row>
            {/each}
            <Table.Row class="bg-muted/50">
              <Table.Cell colspan={4} class="ps-16"><a class="hover:underline" href={r.href}>{tr("Open the stack", "Abrir el stack")}</a></Table.Cell>
            </Table.Row>
          {/if}
        {/each}
        {#if host.moreCount}
          <Table.Row class="hover:bg-transparent"><Table.Cell colspan={4} class="text-muted-foreground ps-4 text-chico">{tr(`And ${host.moreCount} more, using less memory.`, `Y ${host.moreCount} más, que usan menos memoria.`)}</Table.Cell></Table.Row>
        {/if}
      </Table.Body>
    </Table.Root>
  </CajaTabla>
{/snippet}
