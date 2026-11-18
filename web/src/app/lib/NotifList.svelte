<!--
  Lista de notificaciones: cada una es un ítem del menú de tres puntos con
  más texto debajo. El ícono lleva el color de su estado y lo que no se leyó,
  el título más marcado y un punto.
-->
<script>
  import { dateTime } from "./format.js";

  let { items, onpick } = $props();
</script>

{#snippet item(n)}
  <i class={n.level}>{n.icon}</i>
  <span class="notif-text">
    <span class="notif-title">{n.title}</span>
    {#if n.detail}<span class="notif-detail">{n.detail}</span>{/if}
    <time class="notif-time" datetime={n.at}>{dateTime(n.at)}</time>
  </span>
  {#if n.unread}
    <span class="notif-mark"><span class="dot" role="img" aria-label="Sin leer" title="Sin leer"></span></span>
  {/if}
{/snippet}

<ul class="notif-list">
  {#each items as n (n.id)}
    <li>
      {#if n.href}
        <a class="notif-item" class:unread={n.unread} href={n.href} onclick={onpick}>{@render item(n)}</a>
      {:else}
        <div class="notif-item" class:unread={n.unread}>{@render item(n)}</div>
      {/if}
    </li>
  {/each}
</ul>
