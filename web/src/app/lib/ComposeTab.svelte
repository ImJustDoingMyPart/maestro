<!--
  Pestaña Compose: los botones up/restart/pull/down con su salida en vivo y
  el editor del compose y del .env (web/src/compose.js, con CodeMirror, que
  se carga aparte al entrar acá). El marcado es el que espera compose.js; el
  contenido va en textareas que el editor toma. Irse del servicio con
  cambios sin guardar pide confirmación; pasar a otra pestaña (tabURLs) no,
  porque el editor queda montado.
-->
<script>
  import { getContext, onMount } from "svelte";
  import ComposeToolbar from "./ComposeToolbar.svelte";
  import LogPane from "./LogPane.svelte";

  let { stack: st, active = true, tabURLs = [] } = $props();
  const app = getContext("app");
  const base = (p) => (p || "").split("/").pop();

  let root = $state();
  let editor = $state.raw(null);
  let file = $state("compose");
  const files = $derived([
    ["compose", base(st.Compose?.path) || "compose.yml"],
    ["env", ".env"],
  ]);

  onMount(() => {
    let dead = false;
    const off = app.guard((to) => {
      const path = new URL(to, location.href).pathname;
      return editor?.dirty() && !tabURLs.includes(path) ? "Hay cambios sin guardar en el editor. ¿Irse igual?" : "";
    });
    if (root) {
      import("../../compose.js").then((m) => {
        if (!dead) editor = new m.Compose(root);
      });
    }
    return () => {
      dead = true;
      off();
      editor?.destroy();
      editor = null;
    };
  });

  $effect(() => {
    editor?.setVisible(active);
  });
</script>

{#if st.Err}
  <article class="small-round no-elevate surface-container-low center-align tab-message">
    <p>{st.Err}</p>
  </article>
{:else}
  <section class="compose" bind:this={root} data-base={st.Base} data-run={st.Run} data-run-name={st.RunName} data-busy={st.Busy ? "" : null}>
    <ComposeToolbar {files} {file} onfile={(v) => (file = v)} />
    {#if st.Services?.length !== 1}
      <p class="small-text secondary-text tab-note">
        {#if st.Services?.length}
          Las acciones valen para el stack entero: {#each st.Services as s, i}{i ? ", " : ""}<a class="link" href={s.Href}>{s.Name}</a>{/each}.
        {:else}
          El stack no tiene contenedores: está bajado o nunca se levantó.
        {/if}
      </p>
    {/if}
    <p class="small-text tab-note compose-busy" hidden>Hay una operación en curso en este stack.</p>

    <section class="log-viewer run-output" hidden>
      <h6 class="small run-title">Salida</h6>
      <LogPane label="la salida" />
    </section>

    <div class="editor-host tab-surface">
      <textarea class="editor-source" data-file="compose" data-hash={st.Compose.hash} data-path={st.Compose.path} readonly aria-label={base(st.Compose.path)} value={st.Compose.content}></textarea>
      <textarea class="editor-source" data-file="env" data-hash={st.Env.hash} data-path={st.Env.path} readonly hidden aria-label=".env" value={st.Env.content}></textarea>
    </div>

    <div class="tab-surface-foot editor-bar">
      <span class="small-text secondary-text editor-path"></span>
      <span class="small-text secondary-text editor-check" role="status"></span>
      <button type="button" class="btn text" data-revert disabled><i>undo</i><span>Descartar</span></button>
      <button type="button" class="btn filled" data-save disabled><i>save</i><span>Guardar</span></button>
    </div>

    <article class="small-round no-elevate state-reasons issue-box editor-issues" hidden>
      <nav><i class="issues-icon">warning</i><div class="max issues-list"></div></nav>
    </article>

    <article class="small-round no-elevate compose-msg" hidden role="status">
      <nav>
        <i class="msg-icon"></i>
        <div class="max msg-text"></div>
        <button type="button" class="icon-btn small" data-dismiss aria-label="Cerrar"><i>close</i></button>
      </nav>
      <pre class="msg-output" hidden></pre>
    </article>

    <dialog class="diff-dialog large-width">
      <h6 class="small">Guardar <span class="diff-file"></span></h6>
      <p class="small-text secondary-text">Antes de escribir se validó con <code>docker compose config</code>. Si la carpeta es un repo de git, se hace un commit solo de este archivo.</p>
      <article class="small-round no-elevate state-reasons issue-box diff-warnings" hidden>
        <nav><i class="issues-icon">warning</i><div class="max issues-list"></div></nav>
      </article>
      <pre class="diff"></pre>
      <nav class="right-align">
        <button type="button" class="btn text" data-cancel>Cancelar</button>
        <button type="button" class="btn filled" data-confirm><i>save</i><span>Guardar</span></button>
      </nav>
    </dialog>

    <dialog class="down-dialog">
      <h6 class="small">¿Bajar el stack {st.Project}?</h6>
      <p>docker compose down detiene y borra los contenedores{st.Services?.length > 1 ? " de los " + st.Services.length + " servicios" : ""}. Los volúmenes y los datos quedan. Se vuelve a levantar con Up.</p>
      <nav class="right-align">
        <button type="button" class="btn text" data-cancel>Cancelar</button>
        <button type="button" class="btn danger" data-confirm><i>stop</i><span>Down</span></button>
      </nav>
    </dialog>
  </section>
{/if}
