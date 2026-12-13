<!--
  Tarjeta de Hardware (hwCard de internal/hub/hardware.go): mosaicos,
  almacenamiento, discos, LXC y VMs, con las mismas partes en el mismo
  lugar: nombre, valor grande, barra y una línea de detalle.
-->
<script lang="ts">
  import { tr } from "$lib/i18n.ts";
  import type { HwCard } from "$lib/api.gen.ts";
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
    c.warn && "ring-aviso",
    c.hidden && editando && "opacity-50",
    c.hidden && !editando && "hidden",
  )}
  data-hw-item={c.id || undefined}
>
  <div class="flex min-w-0 items-center gap-2">
    {#if editando && c.id}<span data-manija class="text-muted-foreground relative -ms-2 cursor-grab touch-none [&_svg]:size-4" title={tr("Drag to sort", "Arrastrar para ordenar")}><GripVertical /></span>{/if}
    {#if c.logo || c.key}<Sigla nombre={c.title} logo={c.logo} icono={c.icon} />{/if}
    <span class="text-muted-foreground min-w-0 flex-1 truncate text-rotulo uppercase tracking-rotulo" title={c.title}>
      {#if c.href}<a class="after:absolute after:inset-0 hover:underline" href={c.href}>{c.title}</a>{:else}{c.title}{/if}
    </span>
    {#if c.aside}<span class="text-muted-foreground text-chico">{c.aside}</span>{/if}
    {#if c.stateLabel}<span title={c.stateTitle || undefined}><Estado estado={c.state} texto={c.stateLabel} /></span>{/if}
    {#if c.key && cambiarIcono && editando}<span class="relative"><Button variant="ghost" size="icon-sm" title={tr("Change icon", "Cambiar ícono")} aria-label={tr("Change the icon of ", "Cambiar el ícono de ") + c.title} onclick={cambiarIcono}><ImageIcon /></Button></span>{/if}
    {#if c.id && alternar && editando}<span class="relative"><Ojo oculto={c.hidden} onclick={alternar} /></span>{/if}
  </div>
  <div class="text-cifra font-medio tabular-nums">{c.value}{#if c.unit}<span class="text-muted-foreground ms-1 text-cuerpo">{c.unit}</span>{/if}</div>
  <Progress value={c.hasBar ? c.pct : 0} class={cn(!c.hasBar && "invisible", c.warn && "[&_[data-slot=progress-indicator]]:bg-aviso")} />
  <div class="text-muted-foreground truncate text-chico" title={c.sub}>{c.sub}</div>
</article>
