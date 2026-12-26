<!--
  Paleta de comandos (Ctrl+K o ⌘K): buscar y saltar a una pantalla, un
  servicio, el compose o las métricas de uno, o abrir los avisos. Solo
  navega o abre cosas: nada de lo que se elige acá cambia un servicio.
-->
<script lang="ts">
  import { tr } from "$lib/i18n.ts";
  import type { Component } from "svelte";
  import Server from "@lucide/svelte/icons/server";
  import Cpu from "@lucide/svelte/icons/cpu";
  import Radar from "@lucide/svelte/icons/radar";
  import EyeOff from "@lucide/svelte/icons/eye-off";
  import Download from "@lucide/svelte/icons/download";
  import Bot from "@lucide/svelte/icons/bot";
  import Settings from "@lucide/svelte/icons/settings";
  import FileCode from "@lucide/svelte/icons/file-code";
  import ChartLine from "@lucide/svelte/icons/chart-line";
  import Bell from "@lucide/svelte/icons/bell";
  import LogOut from "@lucide/svelte/icons/log-out";
  import * as Dialog from "$lib/components/ui/dialog/index.ts";
  import * as Command from "$lib/components/ui/command/index.ts";
  import Estado from "$lib/components/Estado.svelte";
  import type { ApiPortada } from "$lib/api.gen.ts";
  import { ir } from "$lib/ruta.svelte.ts";

  let {
    abierta = $bindable(false),
    datos,
    demo = false,
    verAvisos,
  }: {
    abierta?: boolean;
    datos: ApiPortada | null;
    demo?: boolean;
    verAvisos: () => void;
  } = $props();

  interface Opcion {
    t: string; // lo que se ve
    extra?: string; // a la derecha, apagado (el stack, el host)
    claves?: string[]; // con qué más se encuentra
    i?: Component;
    estado?: string;
    hacer: () => void;
  }

  const pantallas: Opcion[] = [
    { t: tr("Services", "Servicios"), i: Server, hacer: () => ir("/") },
    { t: "Hardware", i: Cpu, hacer: () => ir("/hardware") },
    { t: tr("Discovered", "Descubiertos"), i: Radar, hacer: () => ir("/discovered") },
    { t: tr("Hidden", "Ocultos"), i: EyeOff, hacer: () => ir("/hidden") },
    { t: tr("Settings", "Ajustes"), i: Settings, hacer: () => ir("/settings") },
    { t: tr("Proposals", "Propuestas"), i: Bot, claves: ["MCP", "IA", "AI"], hacer: () => ir("/proposals") },
    { t: tr("Export maestro.yaml", "Exportar maestro.yaml"), i: Download, hacer: () => ir("/export") },
  ];

  // Cada servicio con página, y el compose y las métricas de cada tarjeta.
  const servicios: Opcion[] = $derived.by(() => {
    const out: Opcion[] = [];
    for (const c of (datos?.groups ?? []).flatMap((g) => g.cards)) {
      const claves = [c.name, c.host, c.group].filter(Boolean);
      if (c.members?.length) {
        for (const m of c.members) {
          if (m.href) out.push({ t: m.name, extra: c.name, claves, estado: m.state, hacer: () => ir(m.href) });
        }
      } else if (c.href) {
        out.push({ t: c.name, extra: c.host, claves, estado: c.state, hacer: () => ir(c.href) });
      }
    }
    return out;
  });
  const pestanas: Opcion[] = $derived.by(() => {
    const out: Opcion[] = [];
    for (const c of (datos?.groups ?? []).flatMap((g) => g.cards)) {
      if (c.stackHref) out.push({ t: (c.members?.length ? "Stack " : tr("Compose of ", "Compose de ")) + c.name, i: FileCode, claves: [c.host, "compose"], hacer: () => ir(c.stackHref) });
      if (c.metricsHref) out.push({ t: tr("Metrics of ", "Métricas de ") + c.name, i: ChartLine, claves: [c.host, tr("metrics", "métricas")], hacer: () => ir(c.metricsHref) });
    }
    return out;
  });
  const acciones: Opcion[] = $derived([
    { t: tr("See alerts", "Ver los avisos"), i: Bell, hacer: verAvisos },
    ...(demo ? [] : [{ t: tr("Sign out", "Salir"), i: LogOut, hacer: salir }]),
  ]);

  function salir() {
    const f = document.createElement("form");
    f.method = "post";
    f.action = "/logout";
    document.body.append(f);
    f.submit();
  }

  // filtro busca el texto entero, sin tildes ni mayúsculas, en lo que se ve
  // y en las claves (el filtro de bits-ui acepta letras salteadas, y «eco»
  // traía «Servicios»). Primero lo que empieza así, después lo que empieza
  // una palabra, después lo que lo contiene.
  const plano = (s: string) => s.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase();
  function filtro(_valor: string, busqueda: string, claves?: string[]): number {
    const q = plano(busqueda.trim());
    if (!q) return 1;
    const [titulo = "", ...resto] = (claves ?? []).map(plano);
    if (titulo.startsWith(q)) return 1;
    if (titulo.split(/[\s\-_/.]+/).some((w) => w.startsWith(q))) return 0.8;
    if (titulo.includes(q)) return 0.6;
    if (resto.some((c) => c.includes(q))) return 0.4;
    return 0;
  }

  // El foco va al buscador apenas existe: el diálogo se lo da recién unos
  // milisegundos después, y lo que se escribía en ese rato se perdía.
  let buscador = $state<HTMLInputElement | null>(null);
  $effect(() => buscador?.focus());

  function elegir(o: Opcion) {
    abierta = false;
    o.hacer();
  }
</script>

<Dialog.Root bind:open={abierta}>
  <Dialog.Content showCloseButton={false} class="gap-0 overflow-hidden p-0">
    <Dialog.Title class="sr-only">{tr("Go to…", "Ir a…")}</Dialog.Title>
    <Command.Root filter={filtro}>
      <Command.Input bind:ref={buscador} placeholder={tr("Search for a screen or a service", "Buscar una pantalla o un servicio")} />
      <Command.List>
        <Command.Empty>{tr("Nothing by that name.", "Nada con ese nombre.")}</Command.Empty>
        {#each [{ h: tr("Screens", "Pantallas"), l: pantallas }, { h: tr("Services", "Servicios"), l: servicios }, { h: tr("Compose and metrics", "Compose y métricas"), l: pestanas }, { h: tr("Actions", "Acciones"), l: acciones }] as g (g.h)}
          {#if g.l.length}
            <Command.Group heading={g.h}>
              {#each g.l as o, k (g.h + k)}
                <Command.Item value={g.h + ":" + k + ":" + o.t} keywords={[o.t, ...(o.claves ?? [])]} onSelect={() => elegir(o)}>
                  {#if o.i}<o.i />{:else if o.estado}<Estado estado={o.estado} soloPunto />{/if}
                  <span class="truncate">{o.t}</span>
                  {#if o.extra}<Command.Shortcut>{o.extra}</Command.Shortcut>{/if}
                </Command.Item>
              {/each}
            </Command.Group>
          {/if}
        {/each}
      </Command.List>
    </Command.Root>
  </Dialog.Content>
</Dialog.Root>
