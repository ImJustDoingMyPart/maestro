<!--
  Lo que se ve de las notificaciones: las activas y las anteriores, en una
  caja chica con su propio desplazamiento. La despliega la campanita
  (Notifications) y la muestra tal cual el muestrario.
-->
<script>
  import NotifList from "./NotifList.svelte";

  let { data, failed = false, onpick } = $props();

  const empty = $derived(data && !data.active.length && !data.items.length);
</script>

<div class="notif-panel">
  <h2 class="notif-head">Notificaciones</h2>
  <div class="notif-scroll">
    {#if failed}<p class="reason down notif-note">No se pudieron actualizar.</p>{/if}
    {#if empty}
      <article class="empty-state">
        <i>notifications</i>
        <p>No hay notificaciones.</p>
      </article>
    {/if}
    {#if data?.active.length}
      <h3 class="notif-section">Activas</h3>
      <NotifList items={data.active} {onpick} />
    {/if}
    {#if data?.items.length}
      <h3 class="notif-section">Anteriores</h3>
      <NotifList items={data.items} {onpick} />
    {/if}
  </div>
</div>
