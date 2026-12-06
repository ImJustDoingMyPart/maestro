<!--
  Identidad de un servicio: su logo; si no tiene, el ícono de Lucide que
  corresponde a su nombre de Material (lib/simbolos.ts), y si tampoco, sus
  dos primeras letras. Va en un cuadrado, con el punto de estado en la esquina si se lo pasa. El
  logo trae a veces una variante para el tema oscuro; uno monocromo (negro)
  se invierte en oscuro. svc-icon es el gancho de lib/logos.ts, que centra
  el dibujo de cada logo.
-->
<script lang="ts">
  import Estado from "./Estado.svelte";
  import type { ApiLogo } from "$lib/api.gen.ts";
  import { cn } from "$lib/utils.ts";
  import { simbolo } from "$lib/simbolos.ts";

  // icono es el nombre de Material Symbols que manda el hub sin logo (o el
  // declarado); si lib/simbolos.ts lo conoce, va el de Lucide en lugar de
  // las iniciales.
  let { nombre, logo = null, icono = "", estado, grande = false }: { nombre: string; logo?: ApiLogo | null; icono?: string; estado?: string; grande?: boolean } = $props();
  const Simbolo = $derived(simbolo(icono));
  // Un logo que no carga (el hub todavía no lo bajó, o no existe) deja las
  // iniciales en vez de la imagen rota; uno nuevo lo vuelve a probar.
  let roto = $state<string | null>(null);
  const caido = $derived(logo !== null && roto === logo.src);
</script>

<span class={cn("svc-icon bg-muted relative flex shrink-0 items-center justify-center rounded-caja font-fuerte", grande ? "size-16 text-titulo" : "size-10 text-cuerpo")}>
  {#if logo && !caido}
    {@const img = cn("object-contain", grande ? "size-10" : "size-6")}
    {#if logo.srcDark}
      <img src={logo.src} alt="" loading="lazy" decoding="async" class={cn(img, "dark:hidden")} onerror={() => (roto = logo.src)} />
      <img src={logo.srcDark} alt="" loading="lazy" decoding="async" class={cn(img, "hidden dark:block")} onerror={() => (roto = logo.src)} />
    {:else}
      <img src={logo.src} alt="" loading="lazy" decoding="async" class={cn(img, logo.mono && "dark:invert")} onerror={() => (roto = logo.src)} />
    {/if}
  {:else if Simbolo}
    <Simbolo class={grande ? "size-8" : "size-6"} aria-hidden="true" />
  {:else}
    {nombre.slice(0, 2)}
  {/if}
  {#if estado !== undefined}<span class="ring-card absolute -end-0.5 -bottom-0.5 rounded-full ring-2"><Estado {estado} soloPunto /></span>{/if}
</span>
