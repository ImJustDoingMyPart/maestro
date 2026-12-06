<!--
  La interfaz nueva (etapa 12). Cada pantalla se carga entera desde el hub
  (/nuevo, /nuevo/muestrario); los enlaces a las que todavía no se
  rehicieron llevan a la interfaz de hoy.
-->
<script lang="ts">
  import type { Component } from "svelte";
  import Muestrario from "./Muestrario.svelte";
  import Portada from "./Portada.svelte";
  import Ocultos from "./Ocultos.svelte";
  import Exportar from "./Exportar.svelte";
  import Descubiertos from "./Descubiertos.svelte";
  import Externo from "./Externo.svelte";
  import Hardware from "./Hardware.svelte";
  import Servicio from "./Servicio.svelte";

  const demo = document.getElementById("app")?.hasAttribute("data-demo") ?? false;
  const rutas: { re: RegExp; pagina: Component<{ demo?: boolean }> }[] = [
    { re: /^\/nuevo\/?$/, pagina: Portada },
    { re: /^\/nuevo\/muestrario$/, pagina: Muestrario },
    { re: /^\/nuevo\/ocultos$/, pagina: Ocultos },
    { re: /^\/nuevo\/exportar$/, pagina: Exportar },
    { re: /^\/nuevo\/descubiertos$/, pagina: Descubiertos },
    { re: /^\/nuevo\/hardware$/, pagina: Hardware },
    { re: /^\/nuevo\/(services|metrics|compose)\/.+$/, pagina: Servicio },
    { re: /^\/nuevo\/stacks\/[^/]+\/[^/]+$/, pagina: Servicio },
    { re: /^\/nuevo\/externos\/[^/]+$/, pagina: Externo },
  ];
  const ruta = rutas.find((r) => r.re.test(location.pathname));
</script>

{#if ruta}
  <ruta.pagina {demo} />
{:else}
  <p class="p-4">No existe esa página.</p>
{/if}
