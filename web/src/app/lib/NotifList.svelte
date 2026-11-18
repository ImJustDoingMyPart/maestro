<!--
  Lista de notificaciones: filas de la familia de siempre, compactas, con
  el ícono en el color de su estado. La fila sin leer va resaltada.
-->
<script>
  import { dateTime } from "./format.js";

  let { items, onpick } = $props();
</script>

{#snippet text(n)}
  <span class="row-title"><span>{n.title}</span></span>
  {#if n.detail}<span class="row-sub">{n.detail}</span>{/if}
  <time class="notif-time" datetime={n.at}>{dateTime(n.at)}</time>
{/snippet}

<ul class="rows notif-list">
  {#each items as n (n.id)}
    <li class="row-item" class:unread={n.unread}>
      <span class="svc-icon notif-icon {n.level}"><i>{n.icon}</i></span>
      {#if n.href}
        <a class="row-main" href={n.href} onclick={onpick}>{@render text(n)}</a>
      {:else}
        <div class="row-main">{@render text(n)}</div>
      {/if}
    </li>
  {/each}
</ul>
