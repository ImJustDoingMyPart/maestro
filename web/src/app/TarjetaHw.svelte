<!--
  Tarjeta de Hardware (hwCard de internal/hub/hardware.go): mosaicos,
  almacenamiento, discos, LXC y VMs, con las mismas partes en el mismo
  lugar: nombre, valor grande, barra y una línea de detalle.
-->
<script lang="ts">
  import type { HwCard } from "$lib/api.gen.ts";
  import { logoDe } from "$lib/format.ts";
  import { cn } from "$lib/utils.ts";
  import { Progress } from "$lib/components/ui/progress/index.ts";
  import Estado from "$lib/components/Estado.svelte";
  import Ojo from "$lib/components/Ojo.svelte";
  import Sigla from "$lib/components/Sigla.svelte";
  import ImageIcon from "@lucide/svelte/icons/image";
  import GripVertical from "@lucide/svelte/icons/grip-vertical";
  import { Button } from "$lib/components/ui/button/index.ts";

  let { c, alternar, editando = false, cambiarIcono }: { c: HwCard; alternar?: () => void; editando?: boolean; cambiarIcono?: () => void } = $props();
</script>

<article
  class={cn(
    "bg-card ring-border relative flex min-w-0 flex-col gap-2 rounded-caja p-4 ring-1",
    c.Warn && "ring-aviso",
    c.Hidden && editando && "opacity-50",
    c.Hidden && !editando && "hidden",
  )}
  data-hw-item={c.ID || undefined}
>
  <div class="flex min-w-0 items-center gap-2">
    {#if editando && c.ID}<span data-manija class="text-muted-foreground relative -ms-2 cursor-grab touch-none [&_svg]:size-4" title="Arrastrar para ordenar"><GripVertical /></span>{/if}
    {#if c.Logo || c.Key}<Sigla nombre={c.Title} logo={logoDe(c.Logo)} icono={c.Icon} />{/if}
    <span class="text-muted-foreground min-w-0 flex-1 truncate text-rotulo uppercase tracking-rotulo" title={c.Title}>
      {#if c.Href}<a class="after:absolute after:inset-0 hover:underline" href={c.Href}>{c.Title}</a>{:else}{c.Title}{/if}
    </span>
    {#if c.Aside}<span class="text-muted-foreground text-chico">{c.Aside}</span>{/if}
    {#if c.StateLabel}<span title={c.StateTitle || undefined}><Estado estado={c.State} texto={c.StateLabel} /></span>{/if}
    {#if c.Key && cambiarIcono && editando}<span class="relative"><Button variant="ghost" size="icon-sm" title="Cambiar ícono" aria-label={"Cambiar el ícono de " + c.Title} onclick={cambiarIcono}><ImageIcon /></Button></span>{/if}
    {#if c.ID && alternar && editando}<span class="relative"><Ojo oculto={c.Hidden} onclick={alternar} /></span>{/if}
  </div>
  <div class="text-cifra font-medio tabular-nums">{c.Value}{#if c.Unit}<span class="text-muted-foreground ms-1 text-cuerpo">{c.Unit}</span>{/if}</div>
  <Progress value={c.HasBar ? c.Pct : 0} class={cn(!c.HasBar && "invisible", c.Warn && "[&_[data-slot=progress-indicator]]:bg-aviso")} />
  <div class="text-muted-foreground truncate text-chico" title={c.Sub}>{c.Sub}</div>
</article>
