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
  import { logoDe } from "$lib/format.ts";
  import { sortable } from "$lib/sortable.ts";
  import { cn } from "$lib/utils.ts";
  import * as Empty from "$lib/components/ui/empty/index.ts";
  import { Label } from "$lib/components/ui/label/index.ts";
  import { Switch } from "$lib/components/ui/switch/index.ts";
  import * as Table from "$lib/components/ui/table/index.ts";
  import Estado from "$lib/components/Estado.svelte";
  import Grafico from "$lib/components/Grafico.svelte";
  import Ojo from "$lib/components/Ojo.svelte";
  import Rangos from "$lib/components/Rangos.svelte";
  import Sigla from "$lib/components/Sigla.svelte";
  import Marco from "./Marco.svelte";
  import Aviso from "./Aviso.svelte";
  import TarjetaHw from "./TarjetaHw.svelte";
  import Icono, { type ObjetivoIcono } from "./Icono.svelte";

  let { demo = false }: { demo?: boolean } = $props();
  const pagina = cargar<Pick<PageData, "Hardware" | "HWHost" | "Live">>("/hardware" + location.search);

  let editando = $state(false);
  let arrastrando = false;
  let error = $state("");
  let icono = $state<ObjetivoIcono | null>(null);

  const hosts = $derived(pagina.data?.Hardware ?? []);
  const elegido = $derived(pagina.data?.HWHost ?? "");
  const h = $derived(hosts.find((x) => x.Name === elegido));
  const editable = $derived(!demo && !!pagina.data?.Live);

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
  function alternar(it: { ID: string; Hidden: boolean }) {
    it.Hidden = !it.Hidden;
    mandar("/hardware/hidden", { item: it.ID, hidden: it.Hidden ? "1" : "0" });
  }

  // Las listas que se ordenan, por nombre.
  type Lista = "Sections" | "Storage" | "Tiles" | "Charts" | "GuestCards" | "GuestCharts";
  const arrastre = (on: boolean) => (arrastrando = on);
  function ordenar(host: HostHardware, lista: Lista) {
    return sortable(
      editando && {
        draggable: "[data-hw-item]",
        // Con manija también en las tarjetas: en el teléfono, apretar una
        // tarjeta abre su enlace o el menú del navegador, no el arrastre.
        handle: lista === "Sections" ? "[data-manija-seccion]" : "[data-manija]",
        filter: "[data-hw-ojo]",
        ondrag: arrastre,
        onmove: (e: SortableEvent) => {
          const l = host[lista];
          if (!l || e.oldDraggableIndex == null || e.newDraggableIndex == null) return;
          const [it] = l.splice(e.oldDraggableIndex, 1);
          l.splice(e.newDraggableIndex, 0, it as never);
          mandar("/hardware/order", { item: l.map((x) => x.ID) });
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
          const l = pagina.data?.Hardware;
          if (!l || e.oldDraggableIndex == null || e.newDraggableIndex == null) return;
          const [it] = l.splice(e.oldDraggableIndex, 1);
          l.splice(e.newDraggableIndex, 0, it);
          post("/hardware/hosts", { host: l.map((x) => x.Name) }).then((err) => (error = err));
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
        <Label for="editar" class="text-rotulo uppercase tracking-rotulo">Editar</Label>
      </div>
    {/if}
  </div>
{/snippet}

<Marco titulo="Hardware" activo="Hardware" sub={h ? h.Name : ""} {acciones} {demo}>
  <Aviso texto={error || pagina.error} />

  {#if pagina.data && !hosts.length}
    <Empty.Root class="border">
      <Empty.Header>
        <Empty.Media variant="icon"><Server /></Empty.Media>
        <Empty.Title>Sin hosts con agent</Empty.Title>
        <Empty.Description>Los hosts con agent se declaran en maestro.yaml.</Empty.Description>
      </Empty.Header>
    </Empty.Root>
  {/if}

  {#if hosts.length > 1}
    <nav class="flex flex-wrap gap-2 border-b pb-2" aria-label="Hosts" {@attach ordenarHosts}>
      {#each hosts as x (x.Name)}
        {@const url = "/hardware?host=" + encodeURIComponent(x.Name)}
        {@const clase = cn("flex items-center gap-2 rounded-control px-3 py-1 text-rotulo uppercase tracking-rotulo", x.Name === elegido ? "bg-primary text-primary-foreground" : "hover:bg-muted", editando && "cursor-grab touch-none")}
        <!-- En modo edición la pestaña es un botón: en el teléfono, mantener
             apretado un enlace abre el menú del navegador y no el arrastre. -->
        {#if editando}
          <button type="button" data-host={x.Name} class={clase} aria-current={x.Name === elegido ? "page" : undefined} onclick={() => { pestania(); location.href = url; }}>
            <Estado estado={x.OK ? "up" : "down"} soloPunto />{x.Name}
          </button>
        {:else}
          <a data-host={x.Name} href={url} aria-current={x.Name === elegido ? "page" : undefined} class={clase}>
            <Estado estado={x.OK ? "up" : "down"} soloPunto />{x.Name}
          </a>
        {/if}
      {/each}
    </nav>
  {/if}

  {#if h}
    {#if editando}
      <p class="nota text-muted-foreground">Arrastrá las tarjetas, los gráficos y las secciones (desde su manija) para ordenarlos, y usá el ojo para ocultarlos; vale solo para {h.Name}.{#if hosts.length > 1} Las pestañas de los hosts también se arrastran: el primero es el que se abre al entrar.{/if}</p>
    {/if}

    <div class="flex items-center gap-4">
      <span class="bg-muted flex size-10 items-center justify-center rounded-caja"><Server class="size-4" /></span>
      <div class="flex min-w-0 flex-1 flex-col">
        <span class="font-medio">{h.Name}{#if h.Info.hostname && h.Info.hostname !== h.Name}<span class="text-muted-foreground ms-2">{h.Info.hostname}</span>{/if}</span>
        <span class="text-muted-foreground truncate text-chico">{[h.Info.cpu_model, h.Uptime && "encendido hace " + h.Uptime].filter(Boolean).join(" · ")}</span>
      </div>
      {#if !h.OK}<Estado estado="down" texto="Sin respuesta" />{/if}
    </div>

    {#if h.NoSystem || h.Waiting}
      <Empty.Root class="border">
        <Empty.Header>
          <Empty.Media variant="icon"><Hourglass /></Empty.Media>
          <Empty.Title>{h.NoSystem ? "El agent no manda métricas" : "El agent recién arranca"}</Empty.Title>
          <Empty.Description>{h.NoSystem ? "Es de una versión anterior: actualizalo para ver el hardware de " + h.Name + "." : "Las métricas aparecen con la segunda muestra, en unos 15 segundos."}</Empty.Description>
        </Empty.Header>
      </Empty.Root>
    {/if}

    <div class="flex flex-col gap-8" {@attach ordenar(h, "Sections")}>
      {#each h.Sections ?? [] as sec (sec.ID)}
        <section class={cn("flex flex-col gap-3", sec.Hidden && !editando && "hidden")} data-hw-item={sec.ID}>
          <div class="flex items-center gap-2">
            {#if editando}<span data-manija-seccion class="text-muted-foreground cursor-grab touch-none [&_svg]:size-4" title="Arrastrar la sección"><GripVertical /></span>{/if}
            <h2 class={cn("text-muted-foreground text-rotulo uppercase tracking-rotulo", sec.Hidden && "line-through")}>{sec.Title}</h2>
            {#if editando}<Ojo oculto={sec.Hidden} onclick={() => alternar(sec)} />{/if}
          </div>
          {#if !sec.Hidden || editando}
            <div class={cn("flex flex-col gap-4", sec.Hidden && "opacity-50")}>
              {#if sec.ID === "section:storage"}
                <div class={grilla} {@attach ordenar(h, "Storage")}>
                  {#each h.Storage ?? [] as c (c.ID || c.Title)}<TarjetaHw {c} {editando} alternar={() => alternar(c)} cambiarIcono={() => (icono = { key: c.Key, name: c.Title, icon: c.IconSet })} />{/each}
                </div>
                {#if h.FSChart}<Grafico spec={h.FSChart} />{/if}
              {:else if sec.ID === "section:tiles"}
                <div class={grilla} {@attach ordenar(h, "Tiles")}>
                  {#each h.Tiles ?? [] as c (c.ID || c.Title)}<TarjetaHw {c} {editando} alternar={() => alternar(c)} cambiarIcono={() => (icono = { key: c.Key, name: c.Title, icon: c.IconSet })} />{/each}
                </div>
              {:else if sec.ID === "section:charts"}
                <div class={grillaGraficos} {@attach ordenar(h, "Charts")}>
                  {#each h.Charts ?? [] as c (c.ID || c.Title)}<Grafico spec={c} {editando} alternar={() => alternar(c)} />{/each}
                </div>
              {:else if sec.ID === "section:guests"}
                <div class={grilla} {@attach ordenar(h, "GuestCards")}>
                  {#each h.GuestCards ?? [] as c (c.ID || c.Title)}<TarjetaHw {c} {editando} alternar={() => alternar(c)} cambiarIcono={() => (icono = { key: c.Key, name: c.Title, icon: c.IconSet })} />{/each}
                </div>
                <div class={grillaGraficos} {@attach ordenar(h, "GuestCharts")}>
                  {#each h.GuestCharts ?? [] as c (c.ID || c.Title)}<Grafico spec={c} {editando} alternar={() => alternar(c)} />{/each}
                </div>
              {:else if sec.ID === "section:containers"}
                {@render contenedores(h)}
              {/if}
            </div>
          {/if}
        </section>
      {/each}
    </div>

    {#if h.Errors?.length}
      <details class="text-muted-foreground text-chico">
        <summary class="cursor-pointer">El agent avisó {h.Errors.length} {h.Errors.length === 1 ? "problema" : "problemas"} al leer</summary>
        <ul class="mt-2 list-inside list-disc">{#each h.Errors as e (e)}<li>{e}</li>{/each}</ul>
      </details>
    {/if}
  {/if}
</Marco>

<Icono objetivo={icono} cerrar={() => (icono = null)} guardado={pagina.recargar} />

{#snippet red(rx: string, tx: string)}
  <span class="inline-flex items-center gap-1 [&_svg]:size-3"><ArrowDown aria-label="Recibe" />{rx}<ArrowUp class="ms-2" aria-label="Envía" />{tx}</span>
{/snippet}

{#snippet contenedores(host: HostHardware)}
  <div class="ring-border overflow-hidden rounded-caja ring-1">
    <Table.Root>
      <Table.Header class="bg-muted">
        <Table.Row class="hover:bg-transparent">
          <Table.Head class="ps-4">Stack o contenedor</Table.Head>
          <Table.Head>CPU</Table.Head>
          <Table.Head class="hidden md:table-cell">Red</Table.Head>
          <Table.Head>Memoria</Table.Head>
        </Table.Row>
      </Table.Header>
      <Table.Body>
        {#each host.Containers ?? [] as r (r.Name)}
          {@const abierto = abiertos.has(r.Name)}
          <Table.Row class={cn(r.Members?.length && "cursor-pointer")} onclick={() => r.Members?.length && alternarStack(r.Name)}>
            <Table.Cell class="max-w-0 ps-4">
              <div class="flex items-center gap-3">
                <Sigla nombre={r.Name} logo={logoDe(r.Logo)} icono={r.Icon} />
                {#if r.Members?.length}
                  <span class="truncate font-medio">{r.Name}</span>
                  <span class="text-muted-foreground text-chico tabular-nums">{r.Members.length}</span>
                  <ChevronRight class={cn("text-muted-foreground size-4 shrink-0 transition-transform", abierto && "rotate-90")} />
                {:else if r.Href}
                  <a class="truncate font-medio hover:underline" href={r.Href}>{r.Name}</a>
                {:else}
                  <span class="truncate font-medio">{r.Name}</span>
                {/if}
              </div>
            </Table.Cell>
            <Table.Cell class="tabular-nums">{r.CPU}</Table.Cell>
            <Table.Cell class="text-muted-foreground hidden tabular-nums md:table-cell">{@render red(r.NetRx, r.NetTx)}</Table.Cell>
            <Table.Cell class="tabular-nums">{r.Mem}</Table.Cell>
          </Table.Row>
          {#if abierto}
            {#each r.Members ?? [] as m (m.Name)}
              <Table.Row class="bg-muted/50">
                <Table.Cell class="max-w-0 ps-16">
                  {#if m.Href}<a class="block truncate hover:underline" href={m.Href}>{m.Name}</a>{:else}<span class="block truncate">{m.Name}</span>{/if}
                </Table.Cell>
                <Table.Cell class="tabular-nums">{m.CPU}</Table.Cell>
                <Table.Cell class="text-muted-foreground hidden tabular-nums md:table-cell">{@render red(m.NetRx, m.NetTx)}</Table.Cell>
                <Table.Cell class="tabular-nums">{m.Mem}</Table.Cell>
              </Table.Row>
            {/each}
            <Table.Row class="bg-muted/50">
              <Table.Cell colspan={4} class="ps-16"><a class="hover:underline" href={r.Href}>Abrir el stack</a></Table.Cell>
            </Table.Row>
          {/if}
        {/each}
        {#if host.MoreCount}
          <Table.Row class="hover:bg-transparent"><Table.Cell colspan={4} class="text-muted-foreground ps-4 text-chico">Y {host.MoreCount} más, que usan menos memoria.</Table.Cell></Table.Row>
        {/if}
      </Table.Body>
    </Table.Root>
  </div>
{/snippet}
