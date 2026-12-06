<!--
  Pestaña Compose: las acciones up/restart/pull/down con su salida en vivo
  y el editor del compose y del .env (web/src/compose.ts, con CodeMirror,
  que se carga aparte al entrar acá). compose.ts encuentra sus partes por
  clases y atributos data-*; con data-nuevo no les toca las clases y deja
  el estado en data-kind y data-estado, que acá se leen con variantes.
  Irse con cambios sin guardar lo frena el navegador (beforeunload).
-->
<script lang="ts">
  import { onMount } from "svelte";
  import CircleAlert from "@lucide/svelte/icons/circle-alert";
  import CircleCheck from "@lucide/svelte/icons/circle-check";
  import Download from "@lucide/svelte/icons/download";
  import Info from "@lucide/svelte/icons/info";
  import Play from "@lucide/svelte/icons/play";
  import RotateCcw from "@lucide/svelte/icons/rotate-ccw";
  import Save from "@lucide/svelte/icons/save";
  import Square from "@lucide/svelte/icons/square";
  import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
  import Undo from "@lucide/svelte/icons/undo-2";
  import X from "@lucide/svelte/icons/x";
  import type { StackPage } from "$lib/api.gen.ts";
  import { nuevo } from "$lib/rutas.ts";
  import { Button } from "$lib/components/ui/button/index.ts";
  import * as ToggleGroup from "$lib/components/ui/toggle-group/index.ts";
  import VisorCuerpo from "$lib/components/VisorCuerpo.svelte";

  let { stack: st, activo = true }: { stack: StackPage; activo?: boolean } = $props();
  const base = (p: string | undefined) => (p || "").split("/").pop() || "";

  let raiz = $state<HTMLElement>();
  let editor = $state.raw<{ setVisible(on: boolean): void; destroy(): void } | null>(null);
  let archivo = $state("compose");

  onMount(() => {
    let muerto = false;
    if (raiz) {
      const r = raiz;
      import("../../compose.ts").then((m) => {
        if (!muerto) editor = new m.Compose(r);
      });
    }
    return () => {
      muerto = true;
      editor?.destroy();
      editor = null;
    };
  });
  $effect(() => {
    editor?.setVisible(activo);
  });

  const dialogo = "bg-popover text-foreground ring-border backdrop:bg-velo m-auto max-h-svh w-full max-w-dialogo overflow-auto rounded-flotante p-6 ring-1";
  // Cajas de problemas (la de debajo del editor y la del diálogo de guardar).
  const problemas = "group flex items-start gap-3 rounded-caja p-3 ring-1 data-[estado=down]:ring-mal data-[estado=degraded]:ring-aviso";
</script>

{#if st.Err}
  <p class="text-muted-foreground">{st.Err}</p>
{:else}
  <section class="flex flex-col gap-4" data-compose data-nuevo bind:this={raiz} data-base={st.Base} data-run={st.Run || undefined} data-run-name={st.RunName || undefined} data-busy={st.Busy ? "" : undefined}>
    <div class="flex flex-wrap items-center gap-3">
      <ToggleGroup.Root type="single" size="sm" variant="outline" class="file-tabs" aria-label="Archivo" value={archivo} onValueChange={(v) => v && (archivo = v)}>
        <ToggleGroup.Item value="compose" data-value="compose">{base(st.Compose?.path) || "compose.yml"}</ToggleGroup.Item>
        <ToggleGroup.Item value="env" data-value="env">.env</ToggleGroup.Item>
      </ToggleGroup.Root>
      <div class="ms-auto flex flex-wrap gap-2">
        <Button size="sm" data-action="up" title="docker compose up -d"><Play />Up</Button>
        <Button size="sm" variant="outline" data-action="restart" title="docker compose restart"><RotateCcw />Restart</Button>
        <Button size="sm" variant="outline" data-action="pull" title="docker compose pull"><Download />Pull</Button>
        <Button size="sm" variant="destructive" data-action="down" title="docker compose down"><Square />Down</Button>
      </div>
    </div>
    {#if st.Services?.length !== 1}
      <p class="nota text-muted-foreground text-chico">
        {#if st.Services?.length}
          Las acciones valen para el stack entero: {#each st.Services as s, i (s.Href)}{i ? ", " : ""}<a class="underline" href={nuevo(s.Href)}>{s.Name}</a>{/each}.
        {:else}
          El stack no tiene contenedores: está bajado o nunca se levantó.
        {/if}
      </p>
    {/if}
    <p class="compose-busy text-aviso text-chico" hidden>Hay una operación en curso en este stack.</p>

    <section class="run-output relative flex flex-col gap-3" data-logs hidden>
      <h3 class="run-title font-medio">Salida</h3>
      <VisorCuerpo rotulo="la salida" />
    </section>

    <div class="compose-msg group ring-border flex flex-col gap-2 rounded-caja p-3 ring-1 data-[kind=error]:ring-mal data-[kind=warn]:ring-aviso data-[kind=ok]:ring-bien" hidden role="status">
      <div class="flex items-start gap-3 [&>svg]:size-4 [&>svg]:shrink-0">
        <CircleCheck class="text-bien hidden group-data-[kind=ok]:block" />
        <Info class="hidden group-data-[kind=info]:block" />
        <TriangleAlert class="text-aviso hidden group-data-[kind=warn]:block" />
        <CircleAlert class="text-mal hidden group-data-[kind=error]:block" />
        <div class="msg-text flex-1"></div>
        <Button variant="ghost" size="icon-xs" data-dismiss aria-label="Cerrar"><X /></Button>
      </div>
      <pre class="msg-output bg-muted overflow-auto rounded-caja p-3 text-chico" hidden></pre>
    </div>

    <div class="editor-host ring-border overflow-hidden rounded-caja ring-1">
      <textarea class="editor-source" data-file="compose" data-hash={st.Compose.hash} data-path={st.Compose.path} readonly aria-label={base(st.Compose.path)} value={st.Compose.content}></textarea>
      <textarea class="editor-source" data-file="env" data-hash={st.Env.hash} data-path={st.Env.path} readonly hidden aria-label=".env" value={st.Env.content}></textarea>
    </div>

    <div class="editor-bar flex flex-wrap items-center gap-3">
      <span class="editor-path text-muted-foreground min-w-0 truncate text-chico"></span>
      <span class="editor-check text-muted-foreground text-chico data-[estado=degraded]:text-aviso data-[estado=down]:text-mal" role="status"></span>
      <div class="ms-auto flex gap-2">
        <Button size="sm" variant="ghost" data-revert disabled><Undo />Descartar</Button>
        <Button size="sm" data-save disabled><Save />Guardar</Button>
      </div>
    </div>

    <div class="editor-issues {problemas}" hidden>
      <TriangleAlert class="text-aviso size-4 shrink-0 group-data-[estado=down]:hidden" />
      <CircleAlert class="text-mal hidden size-4 shrink-0 group-data-[estado=down]:block" />
      <div class="issues-list flex flex-1 flex-col gap-2"></div>
    </div>

    <dialog class="diff-dialog {dialogo}">
      <div class="flex flex-col gap-4">
        <h2 class="font-medio">Guardar <span class="diff-file"></span></h2>
        <p class="text-muted-foreground text-chico">Antes de escribir se validó con docker compose config. Si la carpeta es un repo de git, se hace un commit solo de este archivo.</p>
        <div class="diff-warnings {problemas}" hidden>
          <TriangleAlert class="text-aviso size-4 shrink-0 group-data-[estado=down]:hidden" />
          <CircleAlert class="text-mal hidden size-4 shrink-0 group-data-[estado=down]:block" />
          <div class="issues-list flex flex-1 flex-col gap-2"></div>
        </div>
        <pre class="diff bg-muted overflow-auto rounded-caja p-3 text-chico"></pre>
        <div class="flex justify-end gap-2">
          <Button variant="outline" data-cancel>Cancelar</Button>
          <Button data-confirm><Save />Guardar</Button>
        </div>
      </div>
    </dialog>

    <dialog class="down-dialog {dialogo}">
      <div class="flex flex-col gap-4">
        <h2 class="font-medio">¿Bajar el stack {st.Project}?</h2>
        <p>docker compose down detiene y borra los contenedores{(st.Services?.length ?? 0) > 1 ? " de los " + st.Services?.length + " servicios" : ""}. Los volúmenes y los datos quedan. Se vuelve a levantar con Up.</p>
        <div class="flex justify-end gap-2">
          <Button variant="outline" data-cancel>Cancelar</Button>
          <Button variant="destructive" data-confirm><Square />Down</Button>
        </div>
      </div>
    </dialog>
  </section>
{/if}
