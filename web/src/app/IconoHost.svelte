<!--
  El glifo de un equipo: una torre si es físico (PC o servidor) y una ventana
  si es virtual (LXC o VM, que acá se usan igual). Los invitados sin logo usan
  el mismo de virtual (guestIcon, en el hub).
-->
<script lang="ts">
  import AppWindow from "@lucide/svelte/icons/app-window";
  import PcCase from "@lucide/svelte/icons/pc-case";

  let { virtual = false, class: clase = undefined }: { virtual?: boolean; class?: string } = $props();
  const Glifo = $derived(virtual ? AppWindow : PcCase);
</script>

<Glifo class={clase} />
