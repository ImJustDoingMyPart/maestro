<!--
  La caja de una tabla: la de servicios en la portada y la de
  contenedores en Hardware.
-->
<script lang="ts">
  import type { Snippet } from "svelte";

  let { children }: { children: Snippet } = $props();
</script>

<div class="ring-border overflow-hidden rounded-caja ring-1">{@render children()}</div>
