<!--
  Encabezado de toda página: el único. Tiene lugares fijos (la grilla de
  página, en PLAN.md, "Coherencia visual"), así el título y los botones
  caen en el mismo lugar en cualquier pantalla:

    [volver][ícono]  Título                 [herramientas]  [acciones]
                     subtítulo

  La fila del título mide 48 px. Las acciones son botones (.btn con
  .collapse o .icon-btn) y siempre van arriba a la derecha. Las
  herramientas (el rango de los gráficos, el tema del muestrario) en el
  celular bajan a una fila propia a todo el ancho.
-->
<script>
  let { title, back = null, backLabel = "Volver a Servicios", lead = null, sub = null, tools = null, actions = null } = $props();
</script>

<header class="page-head">
  {#if back || lead}
    <div class="page-head-lead">
      {#if back}<a class="icon-btn page-back" href={back} title="Volver" aria-label={backLabel}><i>arrow_back</i></a>{/if}
      {@render lead?.()}
    </div>
  {/if}
  <h1 class="page-title" {title}>{title}</h1>
  {#if sub}<div class="page-sub">{@render sub()}</div>{/if}
  {#if tools}<div class="page-tools">{@render tools()}</div>{/if}
  {#if actions}<div class="page-actions">{@render actions()}</div>{/if}
</header>
