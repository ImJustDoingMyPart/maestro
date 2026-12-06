<!--
  Identidad de un servicio sin logo: sus dos primeras letras en un
  cuadrado, con el punto de estado en la esquina si se lo pasa.
-->
<script lang="ts">
  import Estado from "./Estado.svelte";
  import { cn } from "$lib/utils.ts";

  let { nombre, estado, grande = false }: { nombre: string; estado?: string; grande?: boolean } = $props();
</script>

<span class={cn("bg-muted relative flex shrink-0 items-center justify-center rounded-caja font-fuerte", grande ? "size-16 text-titulo" : "size-10 text-cuerpo")}>
  {nombre.slice(0, 2)}
  {#if estado}<span class="ring-card absolute -end-0.5 -bottom-0.5 rounded-full ring-2"><Estado {estado} soloPunto /></span>{/if}
</span>
