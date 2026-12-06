<!--
  Menú de los tres puntos. Lo abierto lo guarda la portada (uno a la vez,
  y sigue abierto aunque llegue un refresco). La lista crece desde su
  esquina: opacity y scale. Se abre debajo del botón; si ahí no entra y
  arriba sí, se abre encima.
-->
<script>
  import { scale } from "svelte/transition";
  import { popIn, popOut } from "./motion.ts";

  let { open, ontoggle, label, small = false, children } = $props();

  // Lo visible para el menú va del borde inferior de la barra de arriba al
  // superior de la de abajo (la del celular); la que está oculta mide 0.
  // offsetHeight y no el rectángulo de la lista: el scale de la entrada no
  // lo achica.
  function place(list) {
    const anchor = list.parentElement.getBoundingClientRect();
    const top = document.querySelector(".topbar")?.getBoundingClientRect();
    const bottom = document.querySelector("nav.bottom")?.getBoundingClientRect();
    const floor = bottom?.height ? bottom.top : document.documentElement.clientHeight;
    const ceiling = top?.height ? top.bottom : 0;
    // Lo que la lista ocupa además de su alto: la separación del botón y
    // el mismo aire contra el borde.
    const need = list.offsetHeight + 8;
    list.classList.toggle("up", floor - anchor.bottom < need && anchor.top - ceiling >= need);
  }
</script>

<div class="card-menu" class:open>
  <button
    type="button"
    class="icon-btn"
    class:small
    title="Opciones"
    aria-label={"Opciones de " + label}
    aria-expanded={open}
    onclick={(e) => {
      e.stopPropagation();
      ontoggle();
    }}><i>more_vert</i></button
  >
  {#if open}
    <div class="card-menu-list" use:place in:scale={popIn()} out:scale={popOut()}>
      {@render children()}
    </div>
  {/if}
</div>
