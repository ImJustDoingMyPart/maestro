<!--
  El cuerpo de un visor de logs (web/src/viewer.ts lo maneja por sus clases
  log-*, que app.css dibuja dentro de [data-logs]): buscar, nivel, estado de
  la conexión, la superficie con scroll virtual, ir al final y el diálogo de
  una línea. Lo usan los logs del servicio y la salida de las acciones de
  Compose.
-->
<script lang="ts">
  import { tr } from "$lib/i18n.ts";
  import ArrowDown from "@lucide/svelte/icons/arrow-down";
  import Check from "@lucide/svelte/icons/check";
  import Copy from "@lucide/svelte/icons/copy";
  import Search from "@lucide/svelte/icons/search";
  import X from "@lucide/svelte/icons/x";
  import { Button } from "$lib/components/ui/button/index.ts";
  import * as InputGroup from "$lib/components/ui/input-group/index.ts";
  import * as ToggleGroup from "$lib/components/ui/toggle-group/index.ts";

  let { rotulo = tr("the logs", "los logs") }: { rotulo?: string } = $props();
  let nivel = $state("all");
</script>

  <div class="flex flex-wrap items-center gap-3">
    <InputGroup.Root class="log-search w-full sm:w-auto">
      <InputGroup.Input type="search" placeholder={tr("Search", "Buscar")} aria-label={tr("Search in ", "Buscar en ") + rotulo} autocomplete="off" />
      <InputGroup.Addon><Search /></InputGroup.Addon>
    </InputGroup.Root>
    <ToggleGroup.Root type="single" size="sm" class="log-levels" aria-label={tr("Level", "Nivel")} value={nivel} onValueChange={(v) => v && (nivel = v)}>
      <ToggleGroup.Item value="all" data-value="all">{tr("All", "Todo")}</ToggleGroup.Item>
      <ToggleGroup.Item value="warn" data-value="warn">{tr("Warnings", "Avisos")}</ToggleGroup.Item>
      <ToggleGroup.Item value="error" data-value="error">{tr("Errors", "Errores")}</ToggleGroup.Item>
    </ToggleGroup.Root>
    <span class="log-status text-muted-foreground ms-auto text-chico" role="status"><span class="dot"></span><span>{tr("Connecting…", "Conectando…")}</span></span>
  </div>
  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <div class="log-scroll" tabindex="0" aria-label={rotulo}>
    <div class="log-spacer"></div>
    <div class="log-window"></div>
  </div>
  <Button size="sm" class="log-bottom absolute end-4 bottom-4 z-10" hidden><ArrowDown /><span>{tr("Go to end", "Ir al final")}</span></Button>
  <dialog class="log-detail bg-popover text-foreground ring-border backdrop:bg-velo m-auto max-h-svh w-full max-w-dialogo overflow-auto rounded-flotante p-4 ring-1">
    <div class="flex items-center gap-2">
      <h2 class="flex-1 font-medio">{tr("Line", "Línea")}</h2>
      <Button variant="ghost" size="icon-sm" data-copy title={tr("Copy", "Copiar")} aria-label={tr("Copy", "Copiar")} class="group"><Copy class="group-data-copiado:hidden" /><Check class="hidden group-data-copiado:block" /></Button>
      <Button variant="ghost" size="icon-sm" data-close title={tr("Close", "Cerrar")} aria-label={tr("Close", "Cerrar")}><X /></Button>
    </div>
    <div class="log-detail-meta text-muted-foreground mt-2 text-chico"></div>
    <pre class="log-detail-text bg-muted mt-3 overflow-auto rounded-caja p-3 text-chico break-all whitespace-pre-wrap"></pre>
  </dialog>
