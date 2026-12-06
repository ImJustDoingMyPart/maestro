<!--
  Identidad de un servicio: su logo, o sus dos primeras letras si no tiene,
  en un cuadrado, con el punto de estado en la esquina si se lo pasa. El
  logo trae a veces una variante para el tema oscuro; uno monocromo (negro)
  se invierte en oscuro.
-->
<script lang="ts">
  import Estado from "./Estado.svelte";
  import type { ApiLogo } from "$lib/api.gen.ts";
  import { cn } from "$lib/utils.ts";

  let { nombre, logo = null, estado, grande = false }: { nombre: string; logo?: ApiLogo | null; estado?: string; grande?: boolean } = $props();
</script>

<span class={cn("bg-muted relative flex shrink-0 items-center justify-center rounded-caja font-fuerte", grande ? "size-16 text-titulo" : "size-10 text-cuerpo")}>
  {#if logo}
    {@const img = cn("object-contain", grande ? "size-10" : "size-6")}
    {#if logo.srcDark}
      <img src={logo.src} alt="" loading="lazy" decoding="async" class={cn(img, "dark:hidden")} />
      <img src={logo.srcDark} alt="" loading="lazy" decoding="async" class={cn(img, "hidden dark:block")} />
    {:else}
      <img src={logo.src} alt="" loading="lazy" decoding="async" class={cn(img, logo.mono && "dark:invert")} />
    {/if}
  {:else}
    {nombre.slice(0, 2)}
  {/if}
  {#if estado !== undefined}<span class="ring-card absolute -end-0.5 -bottom-0.5 rounded-full ring-2"><Estado {estado} soloPunto /></span>{/if}
</span>
