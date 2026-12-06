<!--
  La aplicación: el hub sirve el mismo shell en cada URL y acá se elige la
  pantalla por la ruta. Cada pantalla pide sus datos a su propia URL (con
  Accept: application/json) o a /api/…; pasar de una a otra recarga.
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
  import Login from "./Login.svelte";

  const raiz = document.getElementById("app");
  const demo = raiz?.hasAttribute("data-demo") ?? false;
  // El login no es una ruta: es otra plantilla (templates/login.html), que
  // también se sirve en /setup cuando crear el usuario falla.
  const login = raiz?.dataset.pantalla === "login";
  const rutas: { re: RegExp; pagina: Component<{ demo?: boolean }> }[] = [
    { re: /^\/$/, pagina: Portada },
    { re: /^\/muestrario$/, pagina: Muestrario },
    { re: /^\/hidden$/, pagina: Ocultos },
    { re: /^\/export$/, pagina: Exportar },
    { re: /^\/discovered$/, pagina: Descubiertos },
    { re: /^\/hardware$/, pagina: Hardware },
    { re: /^\/(services|metrics|compose)\/.+$/, pagina: Servicio },
    { re: /^\/stacks\/[^/]+\/[^/]+$/, pagina: Servicio },
    { re: /^\/externals\/[^/]+$/, pagina: Externo },
  ];
  const ruta = rutas.find((r) => r.re.test(location.pathname));
</script>

{#if login}
  <Login setup={raiz?.hasAttribute("data-setup") ?? false} error={raiz?.dataset.error ?? ""} usuario={raiz?.dataset.usuario ?? ""} />
{:else if ruta}
  <ruta.pagina {demo} />
{:else}
  <p class="p-4">No existe esa página.</p>
{/if}
