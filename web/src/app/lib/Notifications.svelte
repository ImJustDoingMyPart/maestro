<!--
  Las notificaciones: las pide cada 15 segundos (lo que muestra la campanita
  sale de acá, por unread y level) y las abre en un diálogo. Abrirlo las
  marca como leídas; las filas siguen resaltadas hasta cerrarlo, para que se
  vea qué era nuevo.
-->
<script>
  import { onMount } from "svelte";
  import { getJSON, post } from "./api.js";
  import Modal from "./Modal.svelte";
  import NotifList from "./NotifList.svelte";

  let { demo = false, unread = $bindable(0), level = $bindable("") } = $props();

  let data = $state(null);
  let open = $state(false);
  let failed = $state(false);
  let modal = $state();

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

  export async function show() {
    if (open) return;
    await refresh();
    open = true;
    if (data?.unread) {
      unread = 0;
      if (!demo) post("/notifications/seen", { at: data.now });
    }
  }

  onMount(() => {
    refresh();
    const t = setInterval(() => {
      if (!document.hidden && !open) refresh();
    }, 15000);
    const vis = () => !document.hidden && !open && refresh();
    document.addEventListener("visibilitychange", vis);
    return () => {
      clearInterval(t);
      document.removeEventListener("visibilitychange", vis);
    };
  });

  const empty = $derived(!data?.active.length && !data?.items.length);
</script>

{#if open}
  <Modal
    bind:this={modal}
    title="Notificaciones"
    class="notif-dialog"
    onclose={() => {
      open = false;
      refresh();
    }}
  >
    {#snippet children(close)}
      <div class="notif-body">
        {#if failed}
          <article class="banner error">
            <i>cloud_off</i>
            <div class="banner-text"><div class="banner-title">No se pudieron actualizar</div><div class="banner-sub">Probá de nuevo en un rato.</div></div>
          </article>
        {/if}
        {#if empty}
          <article class="empty-state">
            <i>notifications</i>
            <p>No hay notificaciones.</p>
          </article>
        {/if}
        {#if data?.active.length}
          <h2 class="section-title">Activas</h2>
          <NotifList items={data.active} onpick={() => modal.close()} />
        {/if}
        {#if data?.items.length}
          <h2 class="section-title">Anteriores</h2>
          <NotifList items={data.items} onpick={() => modal.close()} />
        {/if}
      </div>
      <nav class="right-align">
        <button type="button" data-focus onclick={close}>Cerrar</button>
      </nav>
    {/snippet}
  </Modal>
{/if}
