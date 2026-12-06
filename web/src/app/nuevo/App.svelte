<!--
  La interfaz nueva: por ahora solo el muestrario, en /nuevo/muestrario.
  Las pantallas llegan acá a medida que se rehacen.
-->
<script lang="ts">
  import Muestrario from "./Muestrario.svelte";

  const rutas = [{ re: /^\/nuevo\/muestrario$/, pagina: Muestrario }];
  const ruta = rutas.find((r) => r.re.test(location.pathname));
</script>

{#if ruta}
  <ruta.pagina />
{:else}
  <p class="p-4">No existe esa página.</p>
{/if}
