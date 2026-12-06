<!--
  Menú de un servicio de la portada (la última columna de la tabla, y el
  pie de la hoja de detalle). Cada opción que fija maestro.yaml sale
  apagada con su motivo. Las acciones las hace la portada (act).
-->
<script lang="ts" module>
  import type { ApiCard, ApiMember } from "$lib/api.gen.ts";

  // Accion es lo que el menú le pide a la portada.
  export type Accion =
    | { kind: "rename"; key: string; name: string }
    | { kind: "move"; key: string; group: string }
    | { kind: "separate"; key: string; separate: "0" | "1" }
    | { kind: "alert"; key: string; alert: "0" | "1" }
    | { kind: "unshow"; key: string }
    | { kind: "hide"; key: string }
    | { kind: "up"; href: string; name: string }
    | { kind: "icon"; key: string; name: string; icon: string };
</script>

<script lang="ts">
  import { nuevo } from "$lib/rutas.ts";
  import Ellipsis from "@lucide/svelte/icons/ellipsis";
  import ExternalLink from "@lucide/svelte/icons/external-link";
  import FileText from "@lucide/svelte/icons/file-text";
  import ChartLine from "@lucide/svelte/icons/chart-line";
  import FileCode from "@lucide/svelte/icons/file-code";
  import Play from "@lucide/svelte/icons/play";
  import Pencil from "@lucide/svelte/icons/pencil";
  import ImageIcon from "@lucide/svelte/icons/image";
  import FolderInput from "@lucide/svelte/icons/folder-input";
  import Settings2 from "@lucide/svelte/icons/settings-2";
  import Undo2 from "@lucide/svelte/icons/undo-2";
  import Unlink from "@lucide/svelte/icons/unlink";
  import BellRing from "@lucide/svelte/icons/bell-ring";
  import BellOff from "@lucide/svelte/icons/bell-off";
  import Inbox from "@lucide/svelte/icons/inbox";
  import EyeOff from "@lucide/svelte/icons/eye-off";
  import * as DropdownMenu from "$lib/components/ui/dropdown-menu/index.ts";
  import { Button } from "$lib/components/ui/button/index.ts";

  let {
    card,
    miembro,
    act,
    variante = "ghost",
  }: {
    // card es la tarjeta; miembro, si el menú es de un servicio dentro de
    // un stack (entonces card es su stack).
    card: ApiCard;
    miembro?: ApiMember;
    act: (a: Accion) => void;
    variante?: "ghost" | "outline";
  } = $props();

  const archivo = "Viene de maestro.yaml";
  const x = $derived(miembro ?? card);
</script>

<DropdownMenu.Root>
  <DropdownMenu.Trigger>
    {#snippet child({ props })}
      <Button {...props} variant={variante} size="icon-sm" aria-label={"Acciones de " + x.name}><Ellipsis /></Button>
    {/snippet}
  </DropdownMenu.Trigger>
  <DropdownMenu.Content align="end">
    <DropdownMenu.Label>{x.name}</DropdownMenu.Label>
    {#if !miembro}
      {#if card.href}<DropdownMenu.Item onSelect={() => (location.href = nuevo(card.href))}><FileText />Abrir la página</DropdownMenu.Item>{/if}
      {#if card.upHref}
        <DropdownMenu.Item onSelect={() => act({ kind: "up", href: card.upHref ?? "", name: card.name })}><Play />Levantar el stack</DropdownMenu.Item>
      {:else if card.url}
        <DropdownMenu.Item onSelect={() => window.open(card.url, "_blank", "noopener")}><ExternalLink />Abrir el servicio</DropdownMenu.Item>
      {/if}
      {#if card.metricsHref}<DropdownMenu.Item onSelect={() => (location.href = nuevo(card.metricsHref))}><ChartLine />Métricas</DropdownMenu.Item>{/if}
      {#if card.stackHref}<DropdownMenu.Item onSelect={() => (location.href = nuevo(card.stackHref))}><FileCode />Compose</DropdownMenu.Item>{/if}
      <DropdownMenu.Separator />
    {:else}
      <DropdownMenu.Item onSelect={() => (location.href = nuevo(miembro.href))}><FileText />Abrir la página</DropdownMenu.Item>
      <DropdownMenu.Separator />
    {/if}
    <DropdownMenu.Item disabled={x.nameLocked} title={x.nameLocked ? archivo : undefined} onSelect={() => act({ kind: "rename", key: x.key, name: x.name })}><Pencil />Cambiar nombre</DropdownMenu.Item>
    {#if !miembro}
      <DropdownMenu.Item disabled={card.iconLocked} title={card.iconLocked ? archivo : undefined} onSelect={() => act({ kind: "icon", key: card.key, name: card.name, icon: card.iconSet })}><ImageIcon />Cambiar ícono</DropdownMenu.Item>
      <DropdownMenu.Item disabled={card.groupLocked} title={card.groupLocked ? archivo : undefined} onSelect={() => act({ kind: "move", key: card.key, group: card.group })}><FolderInput />Mover a grupo</DropdownMenu.Item>
      {#if card.editHref}<DropdownMenu.Item onSelect={() => (location.href = card.editHref.replace(/^\/externals\//, "/nuevo/externos/"))}><Settings2 />Editar</DropdownMenu.Item>{/if}
      {#if card.separated}
        <DropdownMenu.Item disabled={card.separateLocked} title={card.separateLocked ? archivo : undefined} onSelect={() => act({ kind: "separate", key: card.key, separate: "0" })}><Undo2 />Volver al stack</DropdownMenu.Item>
      {/if}
    {:else}
      <DropdownMenu.Item disabled={miembro.separateLocked} title={miembro.separateLocked ? archivo : undefined} onSelect={() => act({ kind: "separate", key: miembro.key, separate: "1" })}><Unlink />Sacar del stack</DropdownMenu.Item>
    {/if}
    <DropdownMenu.Item disabled={x.alertLocked} title={x.alertLocked ? archivo : undefined} onSelect={() => act({ kind: "alert", key: x.key, alert: x.alert ? "0" : "1" })}>
      {#if x.alert}<BellOff />Dejar de avisar{:else}<BellRing />Avisar por Telegram{/if}
    </DropdownMenu.Item>
    <DropdownMenu.Separator />
    {#if !miembro && card.found}
      <DropdownMenu.Item onSelect={() => act({ kind: "unshow", key: card.key })}><Inbox />Volver a la bandeja</DropdownMenu.Item>
    {:else}
      <DropdownMenu.Item disabled={x.hiddenLocked} title={x.hiddenLocked ? "maestro.yaml dice hidden: false" : undefined} onSelect={() => act({ kind: "hide", key: x.key })}><EyeOff />Ocultar</DropdownMenu.Item>
    {/if}
  </DropdownMenu.Content>
</DropdownMenu.Root>
