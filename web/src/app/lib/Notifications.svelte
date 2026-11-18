<!--
  La campanita con su panel, que se despliega desde ella como el menú de
  tres puntos: hacia abajo en la barra de arriba y, con nav, hacia arriba en
  la barra del celular. La aplicación monta una por barra y solo pide datos
  (cada 15 segundos) la de la barra que se ve. Abrir el panel marca todo
  como leído; las filas siguen resaltadas hasta cerrarlo, para que se vea
  qué era nuevo.
-->
<script>
  import { onMount } from "svelte";
  import { scale } from "svelte/transition";
  import { getJSON, post } from "./api.js";
  import { dur, ease } from "./motion.js";
  import Bell from "./Bell.svelte";
  import NotifPanel from "./NotifPanel.svelte";

  let { demo = false, nav = false } = $props();

  let data = $state(null);
  let open = $state(false);
  let failed = $state(false);
  let unread = $state(0);
  let level = $state("");
  let panel = $state();
  let trigger = null; // a dónde vuelve el foco con Escape
  let marking = Promise.resolve();

  // Las mismas medidas que .s y .m/.l de Beer CSS.
  const visible = () => matchMedia("(max-width: 600px)").matches === nav;

  async function refresh() {
    try {
      data = await getJSON("/api/notifications");
      failed = false;
      unread = data.unread;
      level = data.level;
    } catch {
      failed = true; // queda lo último que se leyó
    }
  }

  function close() {
    open = false;
    marking.then(refresh); // ya marcado: las filas dejan de estar resaltadas
  }

  async function toggle() {
    if (open) return close();
    trigger = document.activeElement;
    open = true;
    await refresh();
    if (open && data?.unread) {
      unread = 0;
      if (!demo) marking = post("/notifications/seen", { at: data.now });
    }
  }

  function outside(e) {
    if (open && !panel?.contains(e.target) && !e.target.closest(".bell, .nav-bell")) close();
  }

  function keydown(e) {
    if (open && e.key === "Escape") {
      close();
      trigger?.focus();
    }
  }

  // El foco entra al panel para que Tab siga por sus filas.
  const focus = (node) => node.focus({ preventScroll: true });

  // En la barra de abajo el panel no puede quedar adentro (ver maestro.css).
  function place(node) {
    if (nav) document.body.append(node);
    return { destroy: () => node.remove() };
  }

  onMount(() => {
    const poll = () => !document.hidden && !open && visible() && refresh();
    poll();
    const t = setInterval(poll, 15000);
    document.addEventListener("visibilitychange", poll);
    return () => {
      clearInterval(t);
      document.removeEventListener("visibilitychange", poll);
    };
  });
</script>

<svelte:document onclick={outside} onkeydown={keydown} />

{#snippet pop()}
  {#if open}
    <div
      bind:this={panel}
      use:place
      use:focus
      class="notif-pop"
      class:nav
      role="dialog"
      aria-label="Notificaciones"
      tabindex="-1"
      in:scale={{ start: 0.92, opacity: 0, duration: dur("--dur-m"), easing: ease }}
      out:scale={{ start: 0.96, opacity: 0, duration: dur("--dur-s"), easing: ease }}
    >
      <NotifPanel {data} {failed} onpick={close} />
    </div>
  {/if}
{/snippet}

{#if nav}
  <!-- Directo en la barra: Beer CSS les da la forma a sus hijos. -->
  <Bell nav {unread} {level} {open} onclick={toggle} />
  {@render pop()}
{:else}
  <div class="bell-menu">
    <Bell {unread} {level} {open} onclick={toggle} />
    {@render pop()}
  </div>
{/if}
