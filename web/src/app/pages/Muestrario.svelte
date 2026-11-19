<!--
  Muestrario: cada pieza de la interfaz, por familia, con datos inventados
  (internal/hub/muestrario.go) y los componentes reales de las páginas. Lo
  que se vive como el mismo tipo de cosa tiene que verse igual; las
  medidas salen de la escala de maestro.css. El tema se elige acá sin
  cambiar el del sistema (ui() de Beer CSS).
-->
<script>
  import PageHead from "../lib/PageHead.svelte";
  import Card from "./Card.svelte";
  import HwCard from "../lib/HwCard.svelte";
  import StatePill from "../lib/StatePill.svelte";
  import Ranges from "../lib/Ranges.svelte";
  import Bell from "../lib/Bell.svelte";
  import Menu from "../lib/Menu.svelte";
  import NotifPanel from "../lib/NotifPanel.svelte";
  import ServiceShell from "../lib/ServiceShell.svelte";
  import SvcIcon from "../lib/SvcIcon.svelte";
  import CheckList from "../lib/CheckList.svelte";
  import Segmented from "../lib/Segmented.svelte";
  import LogToolbar from "../lib/LogToolbar.svelte";
  import ComposeToolbar from "../lib/ComposeToolbar.svelte";
  import { stateLabel } from "../lib/states.js";
  import { time } from "../lib/format.js";

  let { data } = $props();
  const m = $derived(data?.Muestra);

  let mode = $state("auto");
  function setMode(v) {
    mode = v;
    if (typeof ui === "function") ui("mode", v);
  }

  // La página de un servicio: pestaña, nivel y archivo de ejemplo.
  let svcTab = $state("activity");
  let file = $state("compose");
  const files = [["compose", "compose.yml"], ["env", ".env"]];
  const logLines = [["", "21:04:58", "GET /health 200 3 ms"], ["lvl-warn", "21:05:00", "transcoding queue is full"], ["lvl-error", "21:05:02", "database is locked"], ["", "21:05:04", "GET /health 200 2 ms"]];
  const pick = (id, e) => {
    e.preventDefault();
    svcTab = id;
  };

  const none = () => ({ duration: 0 });
  let menuOpen = $state(true);
  let open = $state([]);
  const toggle = (k) => (open = open.includes(k) ? open.filter((x) => x !== k) : [...open, k]);

  const issues = {
    down: [[4, "«image» está repetida (también en la línea 3).", 'compose.yml: yaml: construct errors: line 1: line 4: mapping key "image" already defined at line 3']],
    degraded: [[7, "«def» no está en el .env ni en el entorno, así que queda vacía. Si el $ es parte del valor (una contraseña, por ejemplo), escribilo $$.", 'The "def" variable is not set. Defaulting to a blank string.']],
  };
</script>

<PageHead title="Muestrario" tools={modes} />
{#snippet modes()}<div class="mu-modes"><Segmented options={[["auto", "Sistema"], ["light", "Claro"], ["dark", "Oscuro"]]} value={mode} label="Tema" onchange={setMode} /></div>{/snippet}
<p class="page-lead">Cada pieza de la interfaz, por familia, con los mismos componentes que las páginas. Lo que se vive como el mismo tipo de cosa tiene que verse igual; las medidas salen de la escala de <code>maestro.css</code>.</p>

{#if m}
  <h2 class="section-title">Escala</h2>
  <div class="mu-grid">
    <section class="mu-box">
      <h3 class="mu-title">Espacio</h3>
      {#each ["hair", "1", "2", "3", "4", "6", "8", "10", "16"] as t}
        <div class="mu-scale"><code>--sp-{t}</code><span class="mu-bar" data-sp={t}></span></div>
      {/each}
    </section>
    <section class="mu-box">
      <h3 class="mu-title">Radios</h3>
      <div class="mu-radii">
        {#each ["xs", "s", "m", "l", "full", "icon"] as t}
          <div class="mu-radius"><span data-r={t}></span><code>--r-{t}</code></div>
        {/each}
      </div>
    </section>
    <section class="mu-box">
      <h3 class="mu-title">Tipos</h3>
      {#each ["headline", "title-l", "title-m", "label-l", "label-m", "label-s", "body-m", "body-s", "caption", "badge", "mono"] as t}
        <div class="mu-type"><code>--type-{t}</code><span data-type={t}>Jellyfin 14,2 GB</span></div>
      {/each}
    </section>
    <section class="mu-box">
      <h3 class="mu-title">Íconos</h3>
      <div class="mu-icons">
        {#each ["xs", "s", "m", "l", "xl", "xxl"] as t}
          <div class="mu-icon"><i data-icon={t}>dns</i><code>--icon-{t}</code></div>
        {/each}
      </div>
    </section>
  </div>

  <h2 class="section-title">Botones</h2>
  <div class="mu-row">
    <button type="button" class="btn filled"><i>save</i><span>Guardar</span></button>
    <button type="button" class="btn tonal"><i>visibility</i><span>Mostrar</span></button>
    <button type="button" class="btn outlined"><i>inbox</i><span>Volver a la bandeja</span></button>
    <button type="button" class="btn text">Automático</button>
    <button type="button" class="btn danger"><i>delete</i><span>Borrar</span></button>
    <button type="button" class="btn tonal" disabled><i>block</i><span>Deshabilitado</span></button>
  </div>
  <div class="mu-row">
    <button type="button" class="icon-btn" title="Normal"><i>more_vert</i></button>
    <button type="button" class="icon-btn tonal" title="Tonal"><i>open_in_new</i></button>
    <span class="icon-btn off" title="Lugar sin acción"><i>monitoring</i></span>
    <button type="button" class="icon-btn" disabled title="Deshabilitado"><i>description</i></button>
    <button type="button" class="icon-btn small" title="Chico"><i>visibility</i></button>
    <Ranges />
  </div>

  <h2 class="section-title">Encabezado de página</h2>
  <p class="page-lead">El único (<code>PageHead</code>): el título y las acciones en la misma fila de 48 px, las acciones siempre arriba a la derecha; las herramientas (el rango, la hora de actualización), en el celular, en una fila propia de 40 px, así la barra que sigue cae a la misma altura.</p>
  <div class="mu-box">
    <PageHead title="Servicios" tools={muUpdated} actions={muEdit} />
    <PageHead title="Hardware" tools={muRanges} actions={muEdit} />
    <PageHead title="Jellyfin" back="/muestrario" lead={muIcon} sub={muState} actions={muSvc} />
  </div>
  {#snippet muUpdated()}<span class="updated">Actualizado {time(data.Updated)}</span>{/snippet}
  {#snippet muRanges()}<Ranges />{/snippet}
  {#snippet muEdit()}<button type="button" class="btn outlined collapse" aria-label="Editar"><i>edit</i><span>Editar</span></button>{/snippet}
  {#snippet muIcon()}<SvcIcon icon="movie" />{/snippet}
  {#snippet muState()}<StatePill state="up" label="Arriba" /><span>Películas y series</span>{/snippet}
  {#snippet muSvc()}<button type="button" class="btn tonal collapse" aria-label="Abrir"><i>open_in_new</i><span>Abrir</span></button><button type="button" class="btn outlined collapse" aria-label="Copiar informe"><i>content_copy</i><span>Copiar informe</span></button>{/snippet}

  <h2 class="section-title">Insignias y chips</h2>
  <div class="mu-row">
    <button type="button" class="btn outlined"><i>travel_explore</i><span>Descubiertos</span><span class="btn-badge">12</span></button>
    <button type="button" class="icon-btn" title="En la esquina de un botón"><i>stacks</i><span class="count">5</span></button>
    <span class="group-count">4</span>
    <span class="hw-count">3</span>
  </div>
  <div class="mu-row">
    <span class="stat up"><span class="dot up"></span>14 arriba</span>
    <span class="stat degraded"><span class="dot degraded"></span>1 degradado</span>
    <span class="stat down"><span class="dot down"></span>2 caídos</span>
    <span class="stat down zero"><span class="dot down"></span>0 caídos</span>
    <a class="stat link" href="/muestrario"><i>visibility_off</i>3 ocultos</a>
    <a class="host-tab active" href="/muestrario"><span class="dot up"></span>vm</a>
    <a class="host-tab" href="/muestrario"><span class="dot up"></span>adguard</a>
    <a class="host-tab" href="/muestrario"><span class="dot down"></span>pve</a>
  </div>

  <h2 class="section-title">Estado</h2>
  <div class="mu-row">
    {#each m.States as s}<StatePill state={s} label={stateLabel(s)} />{/each}
  </div>
  <div class="mu-row mu-meters">
    <div class="meter"><span class="mu-pct-30"></span></div>
    <div class="warn"><div class="meter"><span class="mu-pct-90"></span></div></div>
    <div class="check-bars">
      {#each ["up", "up", "partial", "up", "down", "none", "up", "up"] as b}<span class="bar {b}"></span>{/each}
    </div>
  </div>

  <h2 class="section-title">Avisos</h2>
  <article class="banner error">
    <i>cloud_off</i>
    <div class="banner-text">
      <div class="banner-title">El agent de pve no responde</div>
      <div class="banner-sub">Último dato: hace 3 minutos. Sus servicios figuran sin datos.</div>
    </div>
  </article>
  {#each [["down", "error"], ["degraded", "warning"]] as [state, icon]}
    <article class="small-round no-elevate state-reasons issue-box {state}">
      <nav>
        <i class="issues-icon">{icon}</i>
        <div class="max issues-list">
          {#each issues[state] as [line, msg, raw]}
            <div class="issue"><a class="issue-line" href="/muestrario">Línea {line}</a> {msg}<div class="issue-raw">{raw}</div></div>
          {/each}
        </div>
      </nav>
    </article>
  {/each}
  <p class="edit-hint mu-show"><i>info</i><span>Arrastrá las tarjetas para ordenarlas y usá el ojo para ocultarlas.</span></p>

  <h2 class="section-title">Tarjetas de la portada</h2>
  <div class="cards">
    {#each m.Cards as card, i (i)}
      <div class="card-slot">
        <Card {card} live={false} open={open.includes(card.name)} ontogglestack={() => toggle(card.name)} menu="" setmenu={() => {}} act={() => {}} send={none} receive={none} instant={() => true} />
      </div>
    {/each}
  </div>

  <h2 class="section-title">Tarjetas de Hardware</h2>
  <div class="hw-tiles balanced">
    {#each m.Tiles as c (c.Title)}<HwCard {c} />{/each}
  </div>

  <h2 class="section-title">Filas</h2>
  <ul class="rows">
    {#each m.Rows as r (r.Name)}
      <li class="row-item">
        <span class="svc-icon"><i>visibility_off</i></span>
        <div class="row-main">
          <span class="row-title">{r.Name}</span>
          <span class="row-sub">{r.Detail}</span>
        </div>
        <button type="button" class="btn tonal" disabled={r.Locked}><i>visibility</i><span>Mostrar</span></button>
      </li>
    {/each}
  </ul>

  <h2 class="section-title">Página de un servicio</h2>
  <ServiceShell svc={m.Service} tab={svcTab} back="/muestrario" ontab={pick}>
    <div class="tab-panel">
      {#if svcTab === "activity"}
        <CheckList checks={m.Service.Checks} />
        <LogToolbar label="los logs" live />
        <div class="tab-surface mu-surface">
          {#each logLines as [cls, at, text]}<div class="log-line {cls}"><span class="log-time">{at}</span><span class="log-text">{text}</span></div>{/each}
        </div>
      {:else if svcTab === "metrics"}
        <div class="tab-toolbar"><Ranges /></div>
        <div class="hw-charts">
          {#each ["CPU", "Memoria"] as t}
            <article class="chart"><div class="chart-head"><h3 class="chart-title">{t}</h3></div><div class="mu-plot"></div></article>
          {/each}
        </div>
      {:else}
        <ComposeToolbar {files} {file} onfile={(v) => (file = v)} />
        <div class="tab-surface mu-surface"><pre>{file === "compose" ? "services:\n  jellyfin:\n    image: jellyfin/jellyfin:10.11" : "TZ=America/Montevideo"}</pre></div>
        <div class="tab-surface-foot">
          <span class="small-text secondary-text">/home/anon/docker/media/{file === "compose" ? "compose.yml" : ".env"} · Sin problemas</span>
          <button type="button" class="btn text" disabled><i>undo</i><span>Descartar</span></button>
          <button type="button" class="btn filled" disabled><i>save</i><span>Guardar</span></button>
        </div>
      {/if}
    </div>
  </ServiceShell>

  <h2 class="section-title">Página de un stack de varios servicios</h2>
  <ServiceShell svc={m.Stack} tab="compose" back="/muestrario" ontab={(_, e) => e.preventDefault()} />

  <h2 class="section-title">Notificaciones</h2>
  <div class="mu-row">
    <Bell />
    <Bell unread={3} />
    <Bell unread={1} level="degraded" />
    <Bell unread={120} level="down" />
    <Bell level="down" />
  </div>
  <div class="mu-row mu-top">
    <Menu open={menuOpen} ontoggle={() => (menuOpen = !menuOpen)} label="ejemplo">
      <button type="button"><i>edit</i><span>Cambiar nombre</span></button>
      <button type="button"><i>imagesmode</i><span>Cambiar ícono</span></button>
      <button type="button" disabled><i>drive_file_move</i><span>Mover a grupo</span></button>
      <button type="button"><i>visibility_off</i><span>Ocultar</span></button>
    </Menu>
    <NotifPanel data={m.Notifs} />
    <NotifPanel data={{ active: [], items: [] }} />
  </div>

  <h2 class="section-title">Vacío</h2>
  <article class="empty-state">
    <i>visibility</i>
    <p>No hay nada oculto.</p>
  </article>
{/if}
