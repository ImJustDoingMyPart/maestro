<!--
  Selector de una opción entre varias: el único de la aplicación. options
  son [valor, texto, título]. Con fit cada opción mide lo que su texto (el
  más largo manda) en lugar de repartirse un ancho fijo.
-->
<script>
  let { options, value, onchange, label, fit = false } = $props();
</script>

<nav class="segmented" class:fit role="group" aria-label={label}>
  {#each options as [v, text, title]}
    <button type="button" data-value={v} class:active={value === v} aria-pressed={value === v} {title} onclick={() => onchange(v)}>{text}</button>
  {/each}
</nav>
