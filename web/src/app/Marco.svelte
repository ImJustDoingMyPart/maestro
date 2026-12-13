<!--
  Marco de la interfaz: el lateral con las secciones, los hosts y
  las utilidades en la computadora; la barra de abajo con tr("More", "Más") en el
  teléfono. La sección activa va invertida («Líneas»).
-->
<script lang="ts" module>
  import type { ApiNotifications, ApiPortada } from "$lib/api.gen.ts";

  export interface HostMarco {
    name: string;
    estado: string;
  }

  // Lo último que el marco leyó queda entre pantallas: al navegar sin
  // recarga el marco se vuelve a montar, y así los contadores, los hosts y
  // los avisos aparecen enseguida en vez de parpadear hasta el pedido nuevo.
  let ultimaPortada: ApiPortada | null = null;
  let ultimosAvisos: ApiNotifications | null = null;
</script>

<script lang="ts">
  import { tr } from "$lib/i18n.ts";
  import type { Component, Snippet } from "svelte";
  import Activity from "@lucide/svelte/icons/activity";
  import Server from "@lucide/svelte/icons/server";
  import Cpu from "@lucide/svelte/icons/cpu";
  import Radar from "@lucide/svelte/icons/radar";
  import EyeOff from "@lucide/svelte/icons/eye-off";
  import Download from "@lucide/svelte/icons/download";
  import LogOut from "@lucide/svelte/icons/log-out";
  import Ellipsis from "@lucide/svelte/icons/ellipsis";
  import Bell from "@lucide/svelte/icons/bell";
  import BellRing from "@lucide/svelte/icons/bell-ring";
  import { onMount } from "svelte";
  import { Badge } from "$lib/components/ui/badge/index.ts";
  import { Button } from "$lib/components/ui/button/index.ts";
  import Estado from "$lib/components/Estado.svelte";
  import Hoja from "$lib/components/Hoja.svelte";
  import { getJSON, getPortada, post } from "$lib/api.ts";
  import Avisos from "./Avisos.svelte";
  import Paleta from "./Paleta.svelte";
  import Idioma from "./Idioma.svelte";
  import { cn } from "$lib/utils.ts";

  let {
    titulo,
    activo = tr("Services", "Servicios"),
    sub = "",
    acciones,
    portada,
    demo = false,
    children,
  }: {
    titulo: string;
    activo?: string;
    sub?: string; // segunda línea del título ("Actualizado 18:42:07")
    acciones?: Snippet;
    // portada son los datos de /api/portada, si la página ya los tiene (la
    // portada); si no, el marco los pide una vez para los contadores y los
    // hosts.
    portada?: ApiPortada | null;
    demo?: boolean;
    children: Snippet;
  } = $props();

  let propia = $state<ApiPortada | null>(ultimaPortada);
  $effect(() => {
    if (portada === undefined) getPortada().then((p) => (propia = ultimaPortada = p), () => {});
  });
  $effect(() => {
    if (portada) ultimaPortada = portada;
  });
  const datos = $derived(portada ?? propia);
  const descubiertos = $derived(datos?.foundPending ?? 0);
  const ocultos = $derived(datos?.hiddenCount ?? 0);
  // Los hosts son los de los servicios más los que no responden.
  const hosts: HostMarco[] = $derived.by(() => {
    const caidos = new Set((datos?.hostProblems ?? []).map((h) => h.name));
    const nombres = new Set([...(datos?.groups ?? []).flatMap((g) => g.cards.map((c) => c.host)).filter(Boolean), ...caidos]);
    return [...nombres].sort().map((name) => ({ name, estado: caidos.has(name) ? "down" : "up" }));
  });
  $effect(() => {
    document.title = titulo + " · Maestro";
  });

  interface Destino {
    t: string;
    i: Component;
    u: string;
    n?: number;
  }
  const secciones: Destino[] = $derived([
    { t: tr("Services", "Servicios"), i: Server, u: "/" },
    { t: "Hardware", i: Cpu, u: "/hardware" },
    { t: tr("Discovered", "Descubiertos"), i: Radar, u: "/discovered", n: descubiertos },
    { t: tr("Hidden", "Ocultos"), i: EyeOff, u: "/hidden", n: ocultos },
  ]);
  const utilidades: Destino[] = [
    { t: tr("Export maestro.yaml", "Exportar maestro.yaml"), i: Download, u: "/export" },
  ];
  let mas = $state(false);
  let paleta = $state(false);
  // Ctrl+K (⌘K en Mac) abre y cierra la paleta desde cualquier pantalla.
  function atajo(e: KeyboardEvent) {
    if ((e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey && e.key.toLowerCase() === "k") {
      e.preventDefault();
      paleta = !paleta;
    }
  }

  // Avisos: se piden cada 15 segundos mientras la pestaña se ve y la hoja
  // está cerrada. Abrirla marca todo como leído.
  let avisos = $state<ApiNotifications | null>(ultimosAvisos);
  let falloAvisos = $state(false);
  let verAvisos = $state(false);
  let marcando: Promise<unknown> = Promise.resolve();
  const sinLeer = $derived(avisos?.unread ?? 0);
  async function pedirAvisos() {
    try {
      avisos = ultimosAvisos = await getJSON<ApiNotifications>("/api/notifications");
      falloAvisos = false;
    } catch {
      falloAvisos = true; // queda lo último que se leyó
    }
  }
  async function abrirAvisos() {
    mas = false;
    verAvisos = true;
    await pedirAvisos();
    if (avisos?.unread && !demo) marcando = post("/notifications/seen", { at: avisos.now });
  }
  function cerrarAvisos() {
    verAvisos = false;
    marcando.then(pedirAvisos);
  }
  onMount(() => {
    const ciclo = () => !document.hidden && !verAvisos && pedirAvisos();
    ciclo();
    const t = setInterval(ciclo, 15000);
    document.addEventListener("visibilitychange", ciclo);
    return () => {
      clearInterval(t);
      document.removeEventListener("visibilitychange", ciclo);
    };
  });
</script>

{#snippet botonAvisos()}
  <button onclick={abrirAvisos} class={cn("hover:bg-muted flex w-full items-center gap-2 rounded-control px-2 py-2 text-rotulo font-medio uppercase tracking-rotulo [&_svg]:size-4", avisos?.level === "down" && "text-mal", avisos?.level === "degraded" && "text-aviso")}>
    {#if avisos?.level}<BellRing />{:else}<Bell />{/if}{tr("Alerts", "Avisos")}
    {#if sinLeer}<Badge class="ms-auto">{sinLeer > 99 ? "99+" : sinLeer}</Badge>{/if}
  </button>
{/snippet}

{#snippet enlace(d: Destino, sel: boolean)}
  <a href={d.u} aria-current={sel ? "page" : undefined} class={cn("flex items-center gap-2 rounded-control px-2 py-2 text-rotulo font-medio uppercase tracking-rotulo [&_svg]:size-4", sel ? "bg-primary text-primary-foreground" : "hover:bg-muted")}>
    <d.i />{d.t}
    {#if d.n}<span class={cn("ms-auto tabular-nums", sel ? "" : "text-muted-foreground")}>{d.n}</span>{/if}
  </a>
{/snippet}

{#snippet salir()}
  {#if !demo}
    <form method="post" action="/logout">
      <button class="hover:bg-muted flex w-full items-center gap-2 rounded-control px-2 py-2 text-rotulo font-medio uppercase tracking-rotulo [&_svg]:size-4"><LogOut />{tr("Sign out", "Salir")}</button>
    </form>
  {/if}
{/snippet}

{#snippet listaHosts()}
  {#if hosts.length}
    <div class="flex flex-col gap-1">
      <span class="text-muted-foreground px-2 text-rotulo uppercase tracking-rotulo">Hosts</span>
      {#each hosts as h (h.name)}
        <span class="flex items-center gap-2 px-2 py-1 text-chico"><Estado estado={h.estado} soloPunto />{h.name}</span>
      {/each}
    </div>
  {/if}
{/snippet}

<div class="flex min-h-dvh">
  <aside class="sticky top-0 hidden h-dvh w-lateral shrink-0 flex-col gap-6 overflow-y-auto border-e p-3 md:flex">
    <a href="/" class="flex items-center gap-2 px-2 py-1 text-titulo font-fuerte"><Activity class="size-4" />Maestro</a>
    <nav class="flex flex-col gap-1">
      {#each secciones as d (d.t)}{@render enlace(d, d.t === activo)}{/each}
      {@render botonAvisos()}
    </nav>
    {@render listaHosts()}
    <nav class="mt-auto flex flex-col gap-1">
      {#each utilidades as d (d.t)}{@render enlace(d, d.t === activo)}{/each}
      <Idioma />
      {@render salir()}
    </nav>
  </aside>
  <div class="flex min-w-0 flex-1 flex-col">
    <header class="flex flex-wrap items-center gap-2 border-b px-4 py-3 md:px-6">
      <div class="me-auto flex min-w-0 flex-col">
        <h1 class="truncate text-pagina font-fuerte md:text-titulo">{titulo}</h1>
        {#if sub || demo}<span class="text-muted-foreground text-chico">{[demo && "demo", sub].filter(Boolean).join(" · ")}</span>{/if}
      </div>
      {@render acciones?.()}
    </header>
    <main class="flex flex-1 flex-col gap-4 p-4 md:p-6">{@render children()}</main>
    <!-- En el teléfono, la navegación queda pegada abajo con sticky y no
         fixed: ocupa su lugar al final de la columna, así el final del
         contenido nunca queda debajo de ella. -->
    <nav data-nav-celu class="bg-background sticky bottom-0 z-10 grid grid-cols-4 border-t px-1 py-2 md:hidden">
      {#each secciones.slice(0, 3) as d (d.t)}
        {@render boton(d.t, d.i, d.t === activo, d.u, d.n)}
      {/each}
      {@render boton(tr("More", "Más"), Ellipsis, false, "", ocultos + sinLeer, () => (mas = true))}
    </nav>
  </div>
</div>

{#snippet boton(t: string, Icono: Component, sel: boolean, u: string, n?: number, abrir?: () => void)}
  {@const activa = sel}
  {@const cuerpo = cn("flex flex-col items-center gap-1 text-rotulo font-medio uppercase tracking-rotulo", activa ? "text-foreground" : "text-muted-foreground")}
  {#snippet marca()}
    <span class={cn("relative flex h-8 w-16 items-center justify-center rounded-full [&_svg]:size-4", activa && "bg-primary text-primary-foreground")}>
      <Icono />
      {#if n}<Badge class="absolute -end-1 -top-1">{n}</Badge>{/if}
    </span>
    {t}
  {/snippet}
  {#if abrir}
    <button class={cuerpo} onclick={abrir}>{@render marca()}</button>
  {:else}
    <a href={u} class={cuerpo} aria-current={activa ? "page" : undefined}>{@render marca()}</a>
  {/if}
{/snippet}

<Hoja abierta={mas} cerrar={() => (mas = false)} titulo={tr("More", "Más")}>
  <div class="flex flex-col gap-4 p-4">
    <nav class="flex flex-col gap-1">
      {@render botonAvisos()}
      {#each [secciones[3], ...utilidades] as d (d.t)}{@render enlace(d, d.t === activo)}{/each}
      <Idioma />
      {@render salir()}
    </nav>
    {@render listaHosts()}
    <Button variant="outline" onclick={() => (mas = false)}>{tr("Close", "Cerrar")}</Button>
  </div>
</Hoja>

<svelte:window onkeydown={atajo} />
<Paleta bind:abierta={paleta} {datos} {demo} verAvisos={abrirAvisos} />
<Avisos abierta={verAvisos} cerrar={cerrarAvisos} datos={avisos} fallo={falloAvisos} />
