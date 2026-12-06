<!--
  Marco de la interfaz nueva: el lateral con las secciones, los hosts y
  las utilidades en la computadora; la barra de abajo con "Más" en el
  teléfono. La sección activa va invertida («Líneas»).
-->
<script lang="ts" module>
  export interface HostMarco {
    name: string;
    estado: string;
  }
</script>

<script lang="ts">
  import type { Component, Snippet } from "svelte";
  import Activity from "@lucide/svelte/icons/activity";
  import Server from "@lucide/svelte/icons/server";
  import Cpu from "@lucide/svelte/icons/cpu";
  import Radar from "@lucide/svelte/icons/radar";
  import EyeOff from "@lucide/svelte/icons/eye-off";
  import LayoutGrid from "@lucide/svelte/icons/layout-grid";
  import Download from "@lucide/svelte/icons/download";
  import LogOut from "@lucide/svelte/icons/log-out";
  import Ellipsis from "@lucide/svelte/icons/ellipsis";
  import { Badge } from "$lib/components/ui/badge/index.ts";
  import { Button } from "$lib/components/ui/button/index.ts";
  import Estado from "$lib/components/Estado.svelte";
  import Hoja from "$lib/components/Hoja.svelte";
  import { cn } from "$lib/utils.ts";

  let {
    titulo,
    activo = "Servicios",
    sub = "",
    acciones,
    descubiertos = 0,
    ocultos = 0,
    hosts = [],
    demo = false,
    children,
  }: {
    titulo: string;
    activo?: string;
    sub?: string; // segunda línea del título ("Actualizado 18:42:07")
    acciones?: Snippet;
    descubiertos?: number;
    ocultos?: number;
    hosts?: HostMarco[];
    demo?: boolean;
    children: Snippet;
  } = $props();

  interface Destino {
    t: string;
    i: Component;
    u: string;
    n?: number;
  }
  const secciones: Destino[] = $derived([
    { t: "Servicios", i: Server, u: "/nuevo" },
    { t: "Hardware", i: Cpu, u: "/hardware" },
    { t: "Descubiertos", i: Radar, u: "/discovered", n: descubiertos },
    { t: "Ocultos", i: EyeOff, u: "/hidden", n: ocultos },
  ]);
  const utilidades: Destino[] = [
    { t: "Muestrario", i: LayoutGrid, u: "/nuevo/muestrario" },
    { t: "Exportar maestro.yaml", i: Download, u: "/export" },
  ];
  let mas = $state(false);
</script>

{#snippet enlace(d: Destino, sel: boolean)}
  <a href={d.u} aria-current={sel ? "page" : undefined} class={cn("flex items-center gap-2 rounded-control px-2 py-2 text-rotulo font-medio uppercase tracking-rotulo [&_svg]:size-4", sel ? "bg-primary text-primary-foreground" : "hover:bg-muted")}>
    <d.i />{d.t}
    {#if d.n}<span class={cn("ms-auto tabular-nums", sel ? "" : "text-muted-foreground")}>{d.n}</span>{/if}
  </a>
{/snippet}

{#snippet salir()}
  {#if !demo}
    <form method="post" action="/logout">
      <button class="hover:bg-muted flex w-full items-center gap-2 rounded-control px-2 py-2 text-rotulo font-medio uppercase tracking-rotulo [&_svg]:size-4"><LogOut />Salir</button>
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
    <a href="/nuevo" class="flex items-center gap-2 px-2 py-1 text-titulo font-fuerte"><Activity class="size-4" />Maestro</a>
    <nav class="flex flex-col gap-1">
      {#each secciones as d (d.t)}{@render enlace(d, d.t === activo)}{/each}
    </nav>
    {@render listaHosts()}
    <nav class="mt-auto flex flex-col gap-1">
      {#each utilidades as d (d.t)}{@render enlace(d, d.t === activo)}{/each}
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
    <main class="flex flex-1 flex-col gap-4 p-4 pb-16 md:p-6">{@render children()}</main>
  </div>
</div>

<nav class="bg-background fixed inset-x-0 bottom-0 z-10 grid grid-cols-4 border-t px-1 py-2 md:hidden">
  {#each secciones.slice(0, 3) as d (d.t)}
    {@render boton(d.t, d.i, d.t === activo, d.u, d.n)}
  {/each}
  {@render boton("Más", Ellipsis, false, "", ocultos, () => (mas = true))}
</nav>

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

<Hoja abierta={mas} cerrar={() => (mas = false)} titulo="Más">
  <div class="flex flex-col gap-4 p-4">
    <nav class="flex flex-col gap-1">
      {#each [secciones[3], ...utilidades] as d (d.t)}{@render enlace(d, d.t === activo)}{/each}
      {@render salir()}
    </nav>
    {@render listaHosts()}
    <Button variant="outline" onclick={() => (mas = false)}>Cerrar</Button>
  </div>
</Hoja>
