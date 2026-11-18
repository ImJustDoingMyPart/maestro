<!--
  La campanita: el botón de la barra de arriba o, con nav, el lugar de la
  barra de abajo del celular. Toma el color de la peor alarma activa (level
  es un estado); la insignia cuenta lo que no se leyó.
-->
<script>
  let { unread = 0, level = "", nav = false, open = false, onclick } = $props();

  const icon = $derived(level ? "notifications_active" : "notifications");
  const count = $derived(unread > 99 ? "99+" : unread);
  const label = $derived(unread ? `Notificaciones: ${unread} sin leer` : "Notificaciones");
</script>

{#snippet badge()}
  {#if unread}<span class="count">{count}</span>{/if}
{/snippet}

{#if nav}
  <a
    class="nav-bell {level}"
    href="#notificaciones"
    role="button"
    aria-label={label}
    aria-expanded={open}
    onclick={(e) => {
      e.preventDefault();
      onclick?.();
    }}><i>{icon}</i>{@render badge()}<span>Avisos</span></a
  >
{:else}
  <button type="button" class="icon-btn bell {level}" class:open title={label} aria-label={label} aria-expanded={open} {onclick}><i>{icon}</i>{@render badge()}</button>
{/if}
