<!-- El ojo del modo edición: oculta o vuelve a mostrar una pieza. -->
<script lang="ts">
  import Eye from "@lucide/svelte/icons/eye";
  import EyeOff from "@lucide/svelte/icons/eye-off";
  import { Button } from "$lib/components/ui/button/index.ts";

  let { oculto, onclick }: { oculto: boolean; onclick: () => void } = $props();
</script>

<Button variant="ghost" size="icon-sm" data-hw-ojo title={oculto ? "Mostrar" : "Ocultar"} aria-label={oculto ? "Mostrar" : "Ocultar"} aria-pressed={oculto} {onclick}>
  {#if oculto}<EyeOff />{:else}<Eye />{/if}
</Button>
