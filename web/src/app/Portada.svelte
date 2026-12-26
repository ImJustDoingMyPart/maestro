<!--
  Portada (/): los servicios en una tabla, con los grupos como
  separadores de filas (decidido por Roberto el 2026-12-06). Los datos
  llegan de /api/portada cada 15 segundos y al volver a la pestaña.

  - Por defecto las filas van por grupo, en el orden guardado. Ordenar por
    una columna las junta en una sola lista; el tercer clic en la misma
    columna vuelve a los grupos.
  - Pestañas Todos y Con problemas, búsqueda y filtros de estado y grupo.
  - Editar es un interruptor: muestra las manijas para arrastrar filas
    (dentro de un grupo y entre grupos) y grupos, y los botones de cada
    grupo. Mientras se edita no hay filtros, porque lo que se arrastra se
    guarda contra la lista entera.
  - El menú de cada servicio es la última columna. Tocar una fila abre el
    detalle en una hoja.
  - En el teléfono, una lista: los que andan mal arriba y el resto por
    grupo. Ahí no se arrastra; se mueve con tr("Move to group", "Mover a grupo").
-->
<script lang="ts">
  import { tr } from "$lib/i18n.ts";
  import { onMount, tick } from "svelte";
  import ArrowUpDown from "@lucide/svelte/icons/arrow-up-down";
  import ArrowUp from "@lucide/svelte/icons/arrow-up";
  import ArrowDown from "@lucide/svelte/icons/arrow-down";
  import ChevronRight from "@lucide/svelte/icons/chevron-right";
  import CloudOff from "@lucide/svelte/icons/cloud-off";
  import GripVertical from "@lucide/svelte/icons/grip-vertical";
  import ListFilter from "@lucide/svelte/icons/list-filter";
  import Pencil from "@lucide/svelte/icons/pencil";
  import Plus from "@lucide/svelte/icons/plus";
  import Search from "@lucide/svelte/icons/search";
  import SearchX from "@lucide/svelte/icons/search-x";
  import Trash from "@lucide/svelte/icons/trash-2";
  import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
  import Hourglass from "@lucide/svelte/icons/hourglass";
  import type { SortableEvent } from "sortablejs";
  import { getPortada, post } from "$lib/api.ts";
  import type { ApiCard, ApiGroup, ApiPortada } from "$lib/api.gen.ts";
  import { celu } from "$lib/celu.svelte.ts";
  import { bytes, cpu, plural, time } from "$lib/format.ts";
  import { sortable } from "$lib/sortable.ts";
  import { peso, stateLabel } from "$lib/states.ts";
  import { cn } from "$lib/utils.ts";
  import { Badge } from "$lib/components/ui/badge/index.ts";
  import { Button } from "$lib/components/ui/button/index.ts";
  import * as Dialog from "$lib/components/ui/dialog/index.ts";
  import * as DropdownMenu from "$lib/components/ui/dropdown-menu/index.ts";
  import * as Empty from "$lib/components/ui/empty/index.ts";
  import { Input } from "$lib/components/ui/input/index.ts";
  import * as InputGroup from "$lib/components/ui/input-group/index.ts";
  import { Label } from "$lib/components/ui/label/index.ts";
  import { Switch } from "$lib/components/ui/switch/index.ts";
  import * as Table from "$lib/components/ui/table/index.ts";
  import * as Tabs from "$lib/components/ui/tabs/index.ts";
  import Estado from "$lib/components/Estado.svelte";
  import Hoja from "$lib/components/Hoja.svelte";
  import Horas from "$lib/components/Horas.svelte";
  import ServiciosStack from "$lib/components/ServiciosStack.svelte";
  import Sigla from "$lib/components/Sigla.svelte";
  import Detalle from "./Detalle.svelte";
  import Marco from "./Marco.svelte";
  import Icono, { type ObjetivoIcono } from "./Icono.svelte";
  import MenuServicio, { type Accion } from "./MenuServicio.svelte";

  let { demo = false }: { demo?: boolean } = $props();
  const live = $derived(!demo);

  let data = $state<ApiPortada | null>(null);
  let errorCarga = $state("");
  let arrastrando = false;

  // ---------- Datos ----------
  async function refrescar() {
    if (arrastrando) return;
    try {
      data = await getPortada();
      errorCarga = "";
    } catch (e) {
      errorCarga = e instanceof Error ? e.message : String(e);
    }
  }
  onMount(() => {
    refrescar();
    const t = setInterval(refrescar, 15000);
    const vis = () => document.visibilityState === "visible" && refrescar();
    document.addEventListener("visibilitychange", vis);
    return () => {
      clearInterval(t);
      document.removeEventListener("visibilitychange", vis);
    };
  });

  const grupos = $derived(data?.groups ?? []);
  const todas = $derived(grupos.flatMap((g) => g.cards));
  const nombresDeGrupo = $derived(grupos.filter((g) => !g.otros).map((g) => g.name));
  const conProblemas = (c: ApiCard) => c.state === "down" || c.state === "degraded";
  const problemas = $derived(todas.filter(conProblemas).length);

  // ---------- Filtros y orden ----------
  type Columna = "" | "nombre" | "estado" | "cpu" | "ram";
  let vista = $state("todos");
  let busqueda = $state("");
  let estados = $state<string[]>([]);
  let filtroGrupos = $state<string[]>([]);
  let orden = $state<{ col: Columna; asc: boolean }>({ col: "", asc: true });
  const filtrando = $derived(vista !== "todos" || !!busqueda.trim() || estados.length > 0 || filtroGrupos.length > 0);

  const pasa = (c: ApiCard, g: ApiGroup) => {
    const q = busqueda.trim().toLowerCase();
    return (
      (vista !== "problemas" || conProblemas(c)) &&
      (!q || [c.name, c.description, c.reason, c.host].join(" ").toLowerCase().includes(q)) &&
      (!estados.length || estados.includes(c.state)) &&
      (!filtroGrupos.length || filtroGrupos.includes(g.name))
    );
  };
  // bloques son las filas a dibujar: por grupo, o una sola lista ordenada.
  const bloques = $derived.by(() => {
    if (!orden.col) {
      return grupos
        .map((g) => ({ g, filas: g.cards.filter((c) => pasa(c, g)) }))
        .filter((b) => b.filas.length || (editando && !filtrando));
    }
    const filas = grupos.flatMap((g) => g.cards.filter((c) => pasa(c, g)));
    const k = orden.col;
    const val = (c: ApiCard): string | number =>
      k === "nombre" ? c.name.toLowerCase() : k === "estado" ? peso(c.state) : k === "cpu" ? (c.cpu ?? -1) : (c.mem ?? -1);
    filas.sort((a, b) => {
      const x = val(a);
      const y = val(b);
      const r = typeof x === "string" ? x.localeCompare(y as string) : x - (y as number);
      return orden.asc ? r : -r;
    });
    return [{ g: null, filas }];
  });
  const visibles = $derived(bloques.reduce((n, b) => n + b.filas.length, 0));

  function ordenar(col: Exclude<Columna, "">) {
    if (orden.col !== col) orden = { col, asc: col === "nombre" || col === "estado" };
    else if (orden.asc === (col === "nombre" || col === "estado")) orden = { col, asc: !orden.asc };
    else orden = { col: "", asc: true };
  }
  const alternar = (lista: string[], v: string) => (lista.includes(v) ? lista.filter((x) => x !== v) : [...lista, v]);

  // ---------- Stacks desplegados ----------
  // Se recuerdan mientras dure la pestaña del navegador.
  const CLAVE = "maestro-desplegados";
  let desplegados = $state<string[]>(JSON.parse(sessionStorage.getItem(CLAVE) ?? "[]"));
  const desplegado = (c: ApiCard) => !editando && c.members.length > 0 && desplegados.includes(c.key);
  function desplegar(c: ApiCard) {
    desplegados = alternar(desplegados, c.key);
    sessionStorage.setItem(CLAVE, JSON.stringify(desplegados));
  }

  // ---------- Detalle ----------
  let elegida = $state("");
  const detalle = $derived(todas.find((c) => c.key === elegida) ?? null);

  // ---------- Acciones ----------
  let aviso = $state<{ texto: string; error: boolean } | null>(null);
  let avisoTimer: ReturnType<typeof setTimeout> | undefined;
  function avisar(texto: string, error = true) {
    if (!texto) return;
    aviso = { texto, error };
    clearTimeout(avisoTimer);
    avisoTimer = setTimeout(() => (aviso = null), 5000);
  }
  async function correr(url: string, fields: Record<string, string>) {
    const err = await post(url, fields);
    if (!err) await refrescar();
    return err;
  }

  type Dialogo =
    | { kind: "rename"; key: string; name: string }
    | { kind: "move"; key: string; group: string }
    | { kind: "grupo-nuevo" }
    | { kind: "grupo-nombre"; name: string }
    | { kind: "grupo-borrar"; name: string };
  let dialogo = $state<Dialogo | null>(null);
  let icono = $state<ObjetivoIcono | null>(null);
  let errorDialogo = $state("");
  function abrir(d: Dialogo) {
    errorDialogo = "";
    dialogo = d;
  }

  async function act(a: Accion) {
    switch (a.kind) {
      case "rename":
        abrir({ kind: "rename", key: a.key, name: a.name });
        break;
      case "move":
        abrir({ kind: "move", key: a.key, group: a.group });
        break;
      case "separate":
        avisar(await correr("/separate", { key: a.key, separate: a.separate }));
        break;
      case "alert":
        avisar(await correr("/alert", { key: a.key, alert: a.alert }));
        break;
      case "on-demand":
        avisar(await correr("/on-demand", { key: a.key, on: a.on }));
        break;
      case "unshow":
        avisar(await correr("/discovered/unshow", { key: a.key }));
        break;
      case "hide":
        avisar(await correr("/hidden", { key: a.key }));
        break;
      case "icon":
        icono = { key: a.key, name: a.name, icon: a.icon };
        break;
      case "up": {
        const err = await post(a.href, {});
        if (err) return avisar(err);
        avisar(tr("Starting " + a.name + ". The output is in its Compose tab.", "Levantando " + a.name + ". La salida está en su pestaña Compose."), false);
        // Los contenedores aparecen en la próxima vuelta del poller.
        setTimeout(refrescar, 3000);
        setTimeout(refrescar, 10000);
        break;
      }
    }
  }

  // enviar manda el formulario de un diálogo; si sale bien lo cierra.
  async function enviar(e: SubmitEvent, url: string) {
    e.preventDefault();
    const form = e.currentTarget as HTMLFormElement;
    const fields = Object.fromEntries(new FormData(form, e.submitter)) as Record<string, string>;
    const err = await correr(url, fields);
    if (err) errorDialogo = err;
    else dialogo = null;
  }

  // ---------- Modo edición ----------
  let editando = $state(false);
  function editar(on: boolean) {
    editando = on;
    if (on) {
      vista = "todos";
      busqueda = "";
      estados = [];
      filtroGrupos = [];
      orden = { col: "", asc: true };
    } else refrescar();
  }
  const arrastre = (on: boolean) => (arrastrando = on);
  const grupoDe = (el: HTMLElement) => (el.closest("[data-grupo]") as HTMLElement).dataset.grupo ?? "";

  function moverFila(e: SortableEvent) {
    if (!data) return;
    const key = e.item.dataset.key ?? "";
    const desde = data.groups.find((g) => g.name === grupoDe(e.from));
    const hacia = data.groups.find((g) => g.name === grupoDe(e.to));
    if (!desde || !hacia) return;
    const i = desde.cards.findIndex((c) => c.key === key);
    if (i < 0) return;
    const [card] = desde.cards.splice(i, 1);
    hacia.cards.splice(e.newDraggableIndex ?? 0, 0, card);
    hacia.empty = false;
    post("/layout/cards", { group: hacia.otros ? "" : hacia.name, key: hacia.cards.map((c) => c.key) }).then((err) => {
      if (err) {
        avisar(err);
        refrescar(); // deshace lo arrastrado
      }
    });
  }
  function moverGrupo(e: SortableEvent) {
    if (!data) return;
    const movibles = data.groups.filter((g) => !g.otros);
    const [g] = movibles.splice(e.oldDraggableIndex ?? 0, 1);
    movibles.splice(e.newDraggableIndex ?? 0, 0, g);
    data.groups = [...movibles, ...data.groups.filter((g) => g.otros)];
    post("/layout/groups", { name: movibles.map((g) => g.name) }).then((err) => {
      if (err) {
        avisar(err);
        refrescar();
      }
    });
  }

  // Al abrir un diálogo, el foco va a su primer campo.
  function enfocar(node: HTMLElement) {
    tick().then(() => node.querySelector<HTMLInputElement>("input:not([type=hidden])")?.select());
  }

  const columnas = [
    ["nombre", tr("Service", "Servicio")],
    ["estado", tr("Status", "Estado")],
    ["cpu", "CPU"],
    ["ram", "RAM"],
  ] as const;
</script>

{#snippet acciones()}
  {#if live}
    <div class="flex items-center gap-2">
      <Switch id="editar" checked={editando} onCheckedChange={editar} />
      <Label for="editar" class="text-rotulo uppercase tracking-rotulo">{tr("Edit", "Editar")}</Label>
    </div>
  {/if}
{/snippet}

{#snippet cabecera(texto: string, col: Exclude<Columna, "">, clase = "")}
  <Table.Head class={clase}>
    {#if editando}
      {texto}
    {:else}
      <button class="hover:text-foreground inline-flex items-center gap-1 uppercase [&_svg]:size-3" onclick={() => ordenar(col)} aria-label={tr("Sort by ", "Ordenar por ") + texto}>
        {texto}
        {#if orden.col === col}{#if orden.asc}<ArrowUp />{:else}<ArrowDown />{/if}{:else}<ArrowUpDown class="opacity-40" />{/if}
      </button>
    {/if}
  </Table.Head>
{/snippet}

{#snippet nombreYMotivo(c: ApiCard)}
  <div class="flex min-w-0 flex-col">
    <span class="truncate font-medio">{c.name}</span>
    <span class={cn("truncate text-chico", c.reason && c.state !== "up" ? "text-foreground" : "text-muted-foreground")}>
      {c.reason && c.state !== "up" ? c.reason : c.description}
    </span>
  </div>
{/snippet}

{#snippet botonDesplegar(c: ApiCard)}
  {#if c.members.length && !editando}
    <Button
      variant="ghost"
      size="icon-sm"
      class="ms-auto shrink-0"
      aria-expanded={desplegado(c)}
      aria-label={tr("Services of ", "Servicios de ") + c.name}
      onclick={(e: MouseEvent) => {
        e.stopPropagation();
        desplegar(c);
      }}><ChevronRight class={cn("transition-transform", desplegado(c) && "rotate-90")} /></Button>
  {/if}
{/snippet}

{#snippet botonesGrupo(g: ApiGroup)}
  {#if editando && live && !demo}
    {@const motivo = g.otros ? tr("Other is the group for whatever has no group", "Otros es el grupo de lo que no tiene grupo") : g.locked ? tr("The group is set in maestro.yaml", "El grupo viene de maestro.yaml") : ""}
    <Button variant="ghost" size="icon-xs" disabled={!!motivo} title={motivo || tr("Rename", "Cambiar nombre")} aria-label={tr("Rename group ", "Cambiar nombre del grupo ") + g.name} onclick={() => abrir({ kind: "grupo-nombre", name: g.name })}><Pencil /></Button>
    <Button variant="ghost" size="icon-xs" disabled={!!motivo} title={motivo || tr("Delete", "Borrar")} aria-label={tr("Delete group ", "Borrar el grupo ") + g.name} onclick={() => abrir({ kind: "grupo-borrar", name: g.name })}><Trash /></Button>
  {/if}
{/snippet}

{#snippet vacio()}
  <Empty.Root>
    <Empty.Header>
      <Empty.Media variant="icon"><SearchX /></Empty.Media>
      <Empty.Title>{tr("Nothing matches that filter", "Nada con ese filtro")}</Empty.Title>
      <Empty.Description>{tr("Try another name or remove a filter.", "Probá con otro nombre o sacá algún filtro.")}</Empty.Description>
    </Empty.Header>
  </Empty.Root>
{/snippet}

{#snippet filtro(titulo: string, opciones: { v: string; t: string; estado?: string }[], elegidos: string[], cambiar: (v: string) => void)}
  <DropdownMenu.Root>
    <DropdownMenu.Trigger>
      {#snippet child({ props })}
        <Button {...props} variant="outline" size="sm" class="border-dashed">
          <ListFilter />{titulo}{#if elegidos.length}<Badge variant="secondary">{elegidos.length}</Badge>{/if}
        </Button>
      {/snippet}
    </DropdownMenu.Trigger>
    <DropdownMenu.Content align="end">
      {#each opciones as o (o.v)}
        <DropdownMenu.CheckboxItem checked={elegidos.includes(o.v)} onCheckedChange={() => cambiar(o.v)} closeOnSelect={false}>
          {#if o.estado !== undefined}<Estado estado={o.estado} soloPunto />{/if}{o.t}
        </DropdownMenu.CheckboxItem>
      {/each}
    </DropdownMenu.Content>
  </DropdownMenu.Root>
{/snippet}

<Marco
  titulo={tr("Services", "Servicios")}
  sub={data?.updated ? tr("Updated ", "Actualizado ") + time(data.updated) : ""}
  {acciones}
  portada={data}
  {demo}
>
  {#if errorCarga}
    <div class="ring-mal flex items-start gap-3 rounded-caja p-3 ring-1" role="alert">
      <CloudOff class="text-mal size-4 shrink-0" />
      <div class="flex flex-col"><span>{errorCarga}</span><span class="nota text-muted-foreground text-chico">{tr("Retrying every 15 seconds.", "Se vuelve a intentar cada 15 segundos.")}</span></div>
    </div>
  {/if}

  {#if data}
    {#each data.hostProblems as h (h.name)}
      <div class="ring-mal flex items-start gap-3 rounded-caja p-3 ring-1" role="alert">
        <CloudOff class="text-mal size-4 shrink-0" />
        <div class="flex flex-col">
          <span>{tr(`The agent on ${h.name} is not responding`, `El agent de ${h.name} no responde`)}</span>
          <span class="nota text-muted-foreground text-chico">{h.lastOK ? tr("Last data: ", "Último dato: ") + time(h.lastOK) : tr("It never answered", "Nunca respondió")}. {tr("Its services show no data.", "Sus servicios figuran sin datos.")} {h.err}</span>
        </div>
      </div>
    {/each}
    {#if data.foundFailing}
      <a href="/discovered" class="ring-mal hover:bg-muted flex items-center gap-3 rounded-caja p-3 ring-1">
        <TriangleAlert class="text-mal size-4 shrink-0" />
        <div class="flex flex-1 flex-col">
          <span>{data.foundFailing === 1 ? tr("One discovered unit is failing", "Una unidad descubierta falla") : data.foundFailing + tr(" discovered units are failing", " unidades descubiertas fallan")}</span>
          <span class="nota text-muted-foreground text-chico">{tr("They are not on the home page, but they still alert. They come first in Discovered.", "No están en la portada, pero avisan igual. Están primeras en Descubiertos.")}</span>
        </div>
        <ChevronRight class="text-muted-foreground size-4" />
      </a>
    {/if}

    {#if editando}
      <div class="flex flex-wrap items-center gap-2">
        <Button size="sm" onclick={() => abrir({ kind: "grupo-nuevo" })}><Plus />{tr("New group", "Nuevo grupo")}</Button>
        <Button size="sm" variant="outline" href="/externals/new"><Plus />{tr("External service", "Servicio externo")}</Button>
        <p class="nota text-muted-foreground text-chico">
          {tr("Drag services and groups by their handle.", "Arrastrá los servicios y los grupos por su manija.")}
        </p>
      </div>
    {:else}
      <Tabs.Root bind:value={vista}>
        <div class="flex flex-wrap items-center gap-2">
          <Tabs.List class={celu.si ? "w-full" : ""}>
            <Tabs.Trigger value="todos">{tr("All", "Todos")} <Badge variant="secondary">{todas.length}</Badge></Tabs.Trigger>
            <Tabs.Trigger value="problemas">{tr("With problems", "Con problemas")} <Badge variant={problemas ? "destructive" : "secondary"}>{problemas}</Badge></Tabs.Trigger>
          </Tabs.List>
          <div class={cn("flex flex-wrap items-center gap-2", celu.si ? "w-full" : "ms-auto")}>
            <InputGroup.Root class={celu.si ? "w-full" : "w-auto"}>
              <InputGroup.Input placeholder={tr("Filter services", "Filtrar servicios")} bind:value={busqueda} />
              <InputGroup.Addon><Search /></InputGroup.Addon>
            </InputGroup.Root>
            {@render filtro(
              tr("Status", "Estado"),
              ["down", "degraded", "unknown", "stopped", "up"].map((e) => ({ v: e, t: stateLabel(e), estado: e })),
              estados,
              (v) => (estados = alternar(estados, v)),
            )}
            {@render filtro(
              tr("Group", "Grupo"),
              grupos.map((g) => ({ v: g.name, t: g.name })),
              filtroGrupos,
              (v) => (filtroGrupos = alternar(filtroGrupos, v)),
            )}
            {#if celu.si}
              <DropdownMenu.Root>
                <DropdownMenu.Trigger>
                  {#snippet child({ props })}
                    <Button {...props} variant="outline" size="sm" class="ms-auto border-dashed"><ArrowUpDown />{orden.col ? columnas.find((c) => c[0] === orden.col)?.[1] : tr("By group", "Por grupo")}</Button>
                  {/snippet}
                </DropdownMenu.Trigger>
                <DropdownMenu.Content align="end">
                  <DropdownMenu.CheckboxItem checked={!orden.col} onCheckedChange={() => (orden = { col: "", asc: true })}>{tr("By group", "Por grupo")}</DropdownMenu.CheckboxItem>
                  {#each columnas as [c, t] (c)}
                    <DropdownMenu.CheckboxItem checked={orden.col === c} onCheckedChange={() => (orden = { col: c, asc: c === "nombre" || c === "estado" })}>{t}</DropdownMenu.CheckboxItem>
                  {/each}
                </DropdownMenu.Content>
              </DropdownMenu.Root>
            {/if}
          </div>
        </div>
      </Tabs.Root>
    {/if}

    {#if !todas.length && !grupos.some((g) => g.empty)}
      <Empty.Root class="border">
        <Empty.Header>
          <Empty.Media variant="icon"><Hourglass /></Empty.Media>
          <Empty.Title>{live ? tr("No services yet", "Todavía no hay servicios") : tr("No services", "No hay servicios")}</Empty.Title>
          <Empty.Description>{live ? tr("They show up when the agents send their first data.", "Aparecen cuando los agents mandan su primer dato.") : ""}</Empty.Description>
        </Empty.Header>
      </Empty.Root>
    {:else if !celu.si}
      <div class="ring-border overflow-hidden rounded-caja ring-1">
        <Table.Root
          {@attach sortable(
            editando && {
              draggable: "tbody[data-grupo]:not([data-otros])",
              handle: "[data-manija-grupo]",
              ondrag: arrastre,
              onmove: moverGrupo,
            },
          )}
        >
          <Table.Header class="bg-muted">
            <Table.Row class="hover:bg-transparent">
              {#if editando}<Table.Head class="w-8"></Table.Head>{/if}
              {@render cabecera(tr("Service", "Servicio"), "nombre", "ps-4")}
              {@render cabecera(tr("Status", "Estado"), "estado")}
              <Table.Head class="hidden lg:table-cell">Host</Table.Head>
              {@render cabecera("CPU", "cpu", "hidden md:table-cell")}
              {@render cabecera("RAM", "ram", "hidden md:table-cell")}
              <Table.Head class="hidden xl:table-cell">{tr("Last 24h", "Últimas 24h")}</Table.Head>
              <Table.Head class="w-10"><span class="sr-only">{tr("Actions", "Acciones")}</span></Table.Head>
            </Table.Row>
          </Table.Header>
          {#each bloques as b (b.g?.name ?? "")}
            <tbody
              data-grupo={b.g?.name}
              data-otros={b.g?.otros || undefined}
              {@attach sortable(
                editando && {
                  draggable: "tr[data-key]",
                  handle: "[data-manija]",
                  group: "filas",
                  ondrag: arrastre,
                  onmove: moverFila,
                },
              )}
            >
              {#if b.g}
                <tr class="bg-muted/50 border-b">
                  <td colspan={editando ? 8 : 7} class="px-4 py-1">
                    <div class="flex items-center gap-2">
                      {#if editando && !b.g.otros && !b.g.orderLocked}
                        <span data-manija-grupo class="text-muted-foreground -ms-2 cursor-grab [&_svg]:size-4" title={tr("Drag to sort the groups", "Arrastrar para ordenar los grupos")}><GripVertical /></span>
                      {/if}
                      <span class="text-muted-foreground text-rotulo font-medio uppercase tracking-rotulo">{b.g.name}</span>
                      <span class="text-muted-foreground text-chico tabular-nums">{b.filas.length}</span>
                      {@render botonesGrupo(b.g)}
                      {#if b.g.empty && editando}<span class="nota text-muted-foreground text-chico">{tr("Empty group: drag rows here.", "Grupo vacío: arrastrá filas acá.")}</span>{/if}
                    </div>
                  </td>
                </tr>
              {/if}
              {#each b.filas as c (c.key || c.name)}
                <Table.Row data-key={c.key} class="cursor-pointer" data-state={elegida === c.key ? "selected" : undefined} onclick={() => (elegida = c.key)}>
                  {#if editando}
                    <Table.Cell class="w-8 pe-0">
                      <span data-manija class="text-muted-foreground cursor-grab [&_svg]:size-4" title={tr("Drag to sort or change group", "Arrastrar para ordenar o cambiar de grupo")}><GripVertical /></span>
                    </Table.Cell>
                  {/if}
                  <Table.Cell class="max-w-0 ps-4 md:w-1/3">
                    <div class="flex items-center gap-3">
                      <Sigla nombre={c.name} logo={c.logo} icono={c.icon} />
                      {@render nombreYMotivo(c)}
                      {@render botonDesplegar(c)}
                    </div>
                  </Table.Cell>
                  <Table.Cell><Estado estado={c.state} /></Table.Cell>
                  <Table.Cell class="text-muted-foreground hidden lg:table-cell">{c.host || "—"}</Table.Cell>
                  <Table.Cell class="hidden tabular-nums md:table-cell">{cpu(c.cpu)}</Table.Cell>
                  <Table.Cell class="hidden tabular-nums md:table-cell">{bytes(c.mem)}</Table.Cell>
                  <Table.Cell class="hidden xl:table-cell"><Horas horas={c.hours} /></Table.Cell>
                  <Table.Cell onclick={(e: MouseEvent) => e.stopPropagation()}>
                    {#if live}<MenuServicio card={c} {act} />{/if}
                  </Table.Cell>
                </Table.Row>
                {#if desplegado(c)}
                  <tr class="border-b"><td colspan="7" class="ps-8 pe-2 pb-2"><div class="border-s ps-2"><ServiciosStack card={c} act={live ? act : undefined} /></div></td></tr>
                {/if}
              {/each}
            </tbody>
          {/each}
          {#if !visibles && filtrando}
            <tbody><tr><td colspan="8">{@render vacio()}</td></tr></tbody>
          {/if}
        </Table.Root>
      </div>
    {:else}
      {@const mal = !orden.col && !filtrando && !editando ? todas.filter(conProblemas) : []}
      {#if mal.length}
        <section class="flex flex-col gap-2">
          <h2 class="text-muted-foreground text-rotulo uppercase tracking-rotulo">{tr("Need attention", "Necesitan atención")}</h2>
          {#each mal as c (c.key)}
            <!-- Un stack se despliega acá mismo; uno solo no tiene qué. -->
            <div class={cn("overflow-hidden rounded-caja ring-1", c.state === "down" ? "ring-mal" : "ring-aviso")}>
              <div class="flex items-center gap-2 pe-2">
                <button class="flex min-w-0 flex-1 items-center gap-3 p-3 text-start" onclick={() => (elegida = c.key)}>
                  <Sigla nombre={c.name} logo={c.logo} icono={c.icon} estado={c.state} />
                  {@render nombreYMotivo(c)}
                </button>
                {@render botonDesplegar(c)}
              </div>
              {#if desplegado(c)}<div class="border-t"><ServiciosStack card={c} act={live ? act : undefined} /></div>{/if}
            </div>
          {/each}
        </section>
      {/if}
      <!-- En modo edición, la lista del teléfono se ordena como la tabla:
           los servicios por su manija (también a otro grupo) y los grupos
           por la suya. -->
      <div
        class="flex flex-col gap-4"
        {@attach sortable(
          editando && {
            draggable: "section[data-grupo]:not([data-otros])",
            handle: "[data-manija-grupo]",
            ondrag: arrastre,
            onmove: moverGrupo,
          },
        )}
      >
        {#each bloques as b (b.g?.name ?? "")}
          {@const filas = b.filas.filter((c) => !mal.includes(c))}
          {#if filas.length || editando}
            <section class="flex flex-col gap-2" data-grupo={b.g?.name} data-otros={b.g?.otros || undefined}>
              {#if b.g}
                <div class="flex items-center gap-2">
                  {#if editando && !b.g.otros && !b.g.orderLocked}
                    <span data-manija-grupo class="text-muted-foreground -m-2 cursor-grab touch-none p-2 [&_svg]:size-4" title={tr("Drag to sort the groups", "Arrastrar para ordenar los grupos")}><GripVertical /></span>
                  {/if}
                  <h2 class="text-muted-foreground text-rotulo uppercase tracking-rotulo">{b.g.name}</h2>
                  {@render botonesGrupo(b.g)}
                </div>
              {/if}
              <div
                class={cn("bg-card ring-border divide-y overflow-hidden rounded-caja ring-1", !filas.length && "min-h-16")}
                {@attach sortable(
                  editando && {
                    draggable: "[data-key]",
                    handle: "[data-manija]",
                    group: "filas",
                    ondrag: arrastre,
                    onmove: moverFila,
                  },
                )}
              >
                {#each filas as c (c.key || c.name)}
                  <!-- Un stack que no está entero arriba se despliega acá, y la flecha
                       ocupa el lugar del uso (que sigue en su hoja). -->
                  {@const flecha = !editando && c.members.length > 0 && c.state !== "up"}
                  <div data-key={c.key}>
                  <div class="flex items-center gap-3 px-3 py-3">
                    {#if editando}
                      <span data-manija class="text-muted-foreground -m-2 cursor-grab touch-none p-2 [&_svg]:size-4" title={tr("Drag to sort or change group", "Arrastrar para ordenar o cambiar de grupo")}><GripVertical /></span>
                    {/if}
                    <button class="flex min-w-0 flex-1 items-center gap-3 text-start" onclick={() => (elegida = c.key)}>
                      <Sigla nombre={c.name} logo={c.logo} icono={c.icon} estado={c.state} />
                      {@render nombreYMotivo(c)}
                      {#if c.cpu != null && !flecha}
                        <span class="text-muted-foreground ms-auto flex shrink-0 flex-col items-end text-chico tabular-nums"><span>{cpu(c.cpu)}</span><span>{bytes(c.mem)}</span></span>
                      {/if}
                    </button>
                    {#if flecha}{@render botonDesplegar(c)}{/if}
                    {#if live}<MenuServicio card={c} {act} />{/if}
                  </div>
                  {#if flecha && desplegado(c)}<div class="border-t"><ServiciosStack card={c} act={live ? act : undefined} /></div>{/if}
                  </div>
                {/each}
              </div>
              {#if !filas.length}<p class="nota text-muted-foreground text-chico">{tr("Empty group: drag services here.", "Grupo vacío: arrastrá servicios acá.")}</p>{/if}
            </section>
          {/if}
        {/each}
      </div>
      {#if !visibles && filtrando}{@render vacio()}{/if}
    {/if}
    {#if !editando}
      <p class="text-muted-foreground text-chico">{visibles} {tr("of", "de")} {plural(todas.length, tr("service", "servicio"), tr("services", "servicios"))}</p>
    {/if}
  {:else if !errorCarga}
    <p class="text-muted-foreground">{tr("Loading…", "Cargando…")}</p>
  {/if}
</Marco>

<Hoja abierta={detalle !== null} cerrar={() => (elegida = "")} titulo={detalle?.name ?? ""}>
  {#if detalle}<Detalle card={detalle} act={live ? act : () => {}} />{/if}
</Hoja>

{#if aviso}
  <div
    class={cn(
      "fixed inset-x-4 top-4 z-50 rounded-flotante px-4 py-3 md:start-auto md:end-6 md:top-auto md:bottom-6 md:max-w-dialogo",
      aviso.error ? "bg-mal text-primary-foreground" : "bg-primary text-primary-foreground",
    )}
    role={aviso.error ? "alert" : "status"}
  >
    {aviso.texto}
  </div>
{/if}

<datalist id="nombres-de-grupo">{#each nombresDeGrupo as n (n)}<option value={n}></option>{/each}</datalist>

<Icono objetivo={icono} cerrar={() => (icono = null)} guardado={refrescar} />

<Dialog.Root open={dialogo !== null} onOpenChange={(o) => !o && (dialogo = null)}>
  <Dialog.Content>
    {#if dialogo?.kind === "rename"}
      <form class="grid gap-4" onsubmit={(e) => enviar(e, "/names")} {@attach enfocar}>
        <Dialog.Header><Dialog.Title>{tr("Rename", "Cambiar nombre")}</Dialog.Title><Dialog.Description>{tr("Leave it empty to restore the original name.", "Vacío vuelve al nombre original.")}</Dialog.Description></Dialog.Header>
        <input type="hidden" name="key" value={dialogo.key} />
        <div class="grid gap-2"><Label for="d-nombre">{tr("Name", "Nombre")}</Label><Input id="d-nombre" name="name" maxlength={80} autocomplete="off" value={dialogo.name} /></div>
        {#if errorDialogo}<p class="text-mal text-chico" role="alert">{errorDialogo}</p>{/if}
        <Dialog.Footer>
          <Button variant="outline" onclick={() => (dialogo = null)}>{tr("Cancel", "Cancelar")}</Button>
          <Button type="submit">{tr("Save", "Guardar")}</Button>
        </Dialog.Footer>
      </form>
    {:else if dialogo?.kind === "move"}
      <form class="grid gap-4" onsubmit={(e) => enviar(e, "/groups/move")} {@attach enfocar}>
        <Dialog.Header><Dialog.Title>{tr("Move to group", "Mover a grupo")}</Dialog.Title><Dialog.Description>{tr("A group that does not exist is created. Empty goes to Other.", "Uno que no existe se crea. Vacío va a Otros.")}</Dialog.Description></Dialog.Header>
        <input type="hidden" name="key" value={dialogo.key} />
        <div class="grid gap-2"><Label for="d-grupo">{tr("Group", "Grupo")}</Label><Input id="d-grupo" name="group" maxlength={40} autocomplete="off" list="nombres-de-grupo" value={dialogo.group} /></div>
        {#if errorDialogo}<p class="text-mal text-chico" role="alert">{errorDialogo}</p>{/if}
        <Dialog.Footer>
          <Button type="submit" variant="ghost" name="original" value="1" title={tr("The one set by the compose labels", "El que dicen los labels del compose")} class="sm:me-auto">{tr("Original group", "Grupo original")}</Button>
          <Button variant="outline" onclick={() => (dialogo = null)}>{tr("Cancel", "Cancelar")}</Button>
          <Button type="submit">{tr("Move", "Mover")}</Button>
        </Dialog.Footer>
      </form>
    {:else if dialogo?.kind === "grupo-nuevo"}
      <form class="grid gap-4" onsubmit={(e) => enviar(e, "/groups")} {@attach enfocar}>
        <Dialog.Header><Dialog.Title>{tr("New group", "Nuevo grupo")}</Dialog.Title><Dialog.Description>{tr('It appears empty at the end: drag rows into it or use "Move to group".', 'Aparece vacío al final: arrastrá filas o usá "Mover a grupo".')}</Dialog.Description></Dialog.Header>
        <div class="grid gap-2"><Label for="d-nuevo">{tr("Name", "Nombre")}</Label><Input id="d-nuevo" name="name" maxlength={40} autocomplete="off" required /></div>
        {#if errorDialogo}<p class="text-mal text-chico" role="alert">{errorDialogo}</p>{/if}
        <Dialog.Footer>
          <Button variant="outline" onclick={() => (dialogo = null)}>{tr("Cancel", "Cancelar")}</Button>
          <Button type="submit">{tr("Create", "Crear")}</Button>
        </Dialog.Footer>
      </form>
    {:else if dialogo?.kind === "grupo-nombre"}
      <form class="grid gap-4" onsubmit={(e) => enviar(e, "/groups/rename")} {@attach enfocar}>
        <Dialog.Header><Dialog.Title>{tr("Rename group", "Cambiar nombre del grupo")}</Dialog.Title><Dialog.Description>{tr("If a group with that name already exists, the two are merged.", "Si ya hay un grupo con ese nombre, los dos quedan en uno.")}</Dialog.Description></Dialog.Header>
        <input type="hidden" name="name" value={dialogo.name} />
        <div class="grid gap-2"><Label for="d-renombrar">{tr("Name", "Nombre")}</Label><Input id="d-renombrar" name="to" maxlength={40} autocomplete="off" required value={dialogo.name} /></div>
        {#if errorDialogo}<p class="text-mal text-chico" role="alert">{errorDialogo}</p>{/if}
        <Dialog.Footer>
          <Button variant="outline" onclick={() => (dialogo = null)}>{tr("Cancel", "Cancelar")}</Button>
          <Button type="submit">{tr("Save", "Guardar")}</Button>
        </Dialog.Footer>
      </form>
    {:else if dialogo?.kind === "grupo-borrar"}
      <form class="grid gap-4" onsubmit={(e) => enviar(e, "/groups/delete")}>
        <Dialog.Header><Dialog.Title>{tr("Delete group", "Borrar el grupo")} {dialogo.name}</Dialog.Title><Dialog.Description>{tr("Its services move to Other.", "Sus servicios pasan a Otros.")}</Dialog.Description></Dialog.Header>
        <input type="hidden" name="name" value={dialogo.name} />
        {#if errorDialogo}<p class="text-mal text-chico" role="alert">{errorDialogo}</p>{/if}
        <Dialog.Footer>
          <Button variant="outline" onclick={() => (dialogo = null)}>{tr("Cancel", "Cancelar")}</Button>
          <Button type="submit" variant="destructive">{tr("Delete", "Borrar")}</Button>
        </Dialog.Footer>
      </form>
    {/if}
  </Dialog.Content>
</Dialog.Root>
