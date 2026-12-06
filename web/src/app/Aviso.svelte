<!--
  Aviso de error arriba de una pantalla (no se pudo cargar, una acción
  falló). Sin texto no dibuja nada.
-->
<script lang="ts">
  import CircleAlert from "@lucide/svelte/icons/circle-alert";

  let { texto, detalle = "" }: { texto: string; detalle?: string } = $props();
</script>

{#if texto}
  <div class="ring-mal flex items-start gap-3 rounded-caja p-3 ring-1" role="alert">
    <CircleAlert class="text-mal size-4 shrink-0" />
    <div class="flex flex-col"><span>{texto}</span>{#if detalle}<span class="nota text-muted-foreground text-chico">{detalle}</span>{/if}</div>
  </div>
{/if}
