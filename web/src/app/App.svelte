<!--
  La aplicación: el hub sirve el mismo shell en cada URL y acá se elige la
  pantalla por la ruta. Cada pantalla pide sus datos a su propia URL (con
  Accept: application/json) o a /api/…. Pasar de una a otra no recarga:
  lib/ruta.svelte.ts intercepta los enlaces y cambia la URL con history.
-->
<script lang="ts">
  import { tr } from "$lib/i18n.ts";
  import type { Component } from "svelte";
  import Muestrario from "./Muestrario.svelte";
  import Portada from "./Portada.svelte";
  import Ocultos from "./Ocultos.svelte";
  import Exportar from "./Exportar.svelte";
  import Ajustes from "./Ajustes.svelte";
  import Descubiertos from "./Descubiertos.svelte";
  import Externo from "./Externo.svelte";
  import Hardware from "./Hardware.svelte";
  import Servicio from "./Servicio.svelte";
  import Propuesta from "./Propuesta.svelte";
  import Propuestas from "./Propuestas.svelte";
  import Login from "./Login.svelte";
  import Confirmar from "./Confirmar.svelte";
  import { iniciar, ruta as navegacion } from "$lib/ruta.svelte.ts";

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
    { re: /^\/settings$/, pagina: Ajustes },
    { re: /^\/discovered$/, pagina: Descubiertos },
    { re: /^\/hardware$/, pagina: Hardware },
    { re: /^\/(services|metrics|compose)\/.+$/, pagina: Servicio },
    { re: /^\/stacks\/[^/]+\/[^/]+$/, pagina: Servicio },
    { re: /^\/proposals$/, pagina: Propuestas },
    { re: /^\/proposals\/\d+$/, pagina: Propuesta },
    { re: /^\/externals\/[^/]+$/, pagina: Externo },
  ];
  if (!login) iniciar(rutas.map((r) => r.re));
  // La pantalla se elige de nuevo en cada navegación (navegacion.n).
  const ruta = $derived.by(() => {
    void navegacion.n;
    return rutas.find((r) => r.re.test(location.pathname));
  });
</script>

{#if login}
  <Login setup={raiz?.hasAttribute("data-setup") ?? false} error={raiz?.dataset.error ?? ""} usuario={raiz?.dataset.usuario ?? ""} />
{:else if ruta}
  {#key navegacion.n}
    <ruta.pagina {demo} />
  {/key}
  <Confirmar />
{:else}
  <p class="p-4">{tr("That page does not exist.", "No existe esa página.")}</p>
{/if}
