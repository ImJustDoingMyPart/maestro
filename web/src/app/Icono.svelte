<!--
  Diálogo "Cambiar ícono": busca en las colecciones (dashboard-icons y
  selfh.st) mientras se escribe y guarda con POST /icons/set. objetivo es
  la pieza a cambiar (su clave, su nombre y el ícono elegido, si hay);
  null lo cierra. guardado avisa para que la pantalla vuelva a pedir sus
  datos.
-->
<script lang="ts" module>
  export interface ObjetivoIcono {
    key: string;
    name: string;
    icon: string;
  }
</script>

<script lang="ts">
  import { tr } from "$lib/i18n.ts";
  import Search from "@lucide/svelte/icons/search";
  import type { IconHit } from "$lib/api.gen.ts";
  import { getJSON, post } from "$lib/api.ts";
  import { cn } from "$lib/utils.ts";
  import { Button } from "$lib/components/ui/button/index.ts";
  import * as Dialog from "$lib/components/ui/dialog/index.ts";
  import * as InputGroup from "$lib/components/ui/input-group/index.ts";

  let { objetivo, cerrar, guardado }: { objetivo: ObjetivoIcono | null; cerrar: () => void; guardado: () => void } = $props();

  let valor = $state("");
  let hallados = $state<IconHit[]>([]);
  let buscado = $state(false);
  let error = $state("");
  let guardando = $state(false);
  let seq = 0;
  let timer = 0;

  // Al abrir: sin ícono elegido, busca por el nombre sin ".service" ni ".timer".
  $effect(() => {
    if (!objetivo) return;
    valor = objetivo.icon;
    error = "";
    hallados = [];
    buscado = false;
    buscar(objetivo.icon || objetivo.name.replace(/\.(service|timer)$/, ""));
  });

  async function buscar(q: string) {
    const mio = ++seq;
    if (!q.trim()) {
      hallados = [];
      buscado = false;
      return;
    }
    try {
      const res = await getJSON<IconHit[]>("/icons/search?q=" + encodeURIComponent(q));
      if (mio !== seq) return; // llegó una búsqueda más nueva
      hallados = res ?? [];
      buscado = true;
    } catch {
      // Sin conexión: quedan los de antes.
    }
  }
  function oninput() {
    clearTimeout(timer);
    timer = setTimeout(() => buscar(valor), 150);
  }

  async function guardar(icono: string) {
    if (!objetivo) return;
    guardando = true;
    error = await post("/icons/set", { key: objetivo.key, icon: icono, back: location.pathname });
    guardando = false;
    if (error) return;
    cerrar();
    guardado();
  }
</script>

<Dialog.Root open={objetivo !== null} onOpenChange={(o) => !o && cerrar()}>
  <Dialog.Content class="max-h-svh overflow-y-auto">
    <Dialog.Header>
      <Dialog.Title>{tr("Icon of", "Ícono de")} {objetivo?.name}</Dialog.Title>
      <Dialog.Description>{tr("From dashboard-icons and selfh.st. mdi-…, si-…, a Material Symbols icon or a URL also work.", "De dashboard-icons y selfh.st. También vale mdi-…, si-…, un ícono de Material Symbols o una URL.")}</Dialog.Description>
    </Dialog.Header>
    <form
      class="flex flex-col gap-4"
      onsubmit={(e) => {
        e.preventDefault();
        guardar(valor.trim());
      }}
    >
      <InputGroup.Root>
        <InputGroup.Input bind:value={valor} {oninput} maxlength={400} autocomplete="off" spellcheck="false" placeholder={tr("Search or type the name", "Buscar o escribir el nombre")} aria-label={tr("Search or type the name", "Buscar o escribir el nombre")} />
        <InputGroup.Addon><Search /></InputGroup.Addon>
      </InputGroup.Root>
      <div class="grid grid-cols-3 gap-2 sm:grid-cols-4">
        {#each hallados as h (h.spec)}
          <button type="button" title={h.title + " (" + h.spec + ")"} onclick={() => (valor = h.spec)} class={cn("flex flex-col items-center gap-2 rounded-caja p-2 text-chico ring-1", h.spec === valor.trim() ? "ring-foreground bg-muted" : "ring-border hover:bg-muted")}>
            <span class="bg-muted flex size-10 items-center justify-center rounded-caja">
              {#if h.srcDark}
                <img src={h.src} alt="" loading="lazy" class="size-6 object-contain dark:hidden" />
                <img src={h.srcDark} alt="" loading="lazy" class="hidden size-6 object-contain dark:block" />
              {:else}
                <img src={h.src} alt="" loading="lazy" class="size-6 object-contain" />
              {/if}
            </span>
            <span class="w-full truncate text-center">{h.title}</span>
          </button>
        {/each}
      </div>
      {#if buscado && !hallados.length}<p class="text-muted-foreground text-chico">{tr("Nothing by that name in the collections. It will be saved as typed anyway.", "Nada con ese nombre en las colecciones. Se guarda igual tal como está escrito.")}</p>{/if}
      {#if error}<p class="text-mal text-chico" role="alert">{error}</p>{/if}
      <Dialog.Footer>
        <Button variant="ghost" class="sm:me-auto" title={tr("Back to the icon the hub guesses", "Vuelve al ícono que adivina el hub")} disabled={guardando} onclick={() => guardar("")}>{tr("Automatic", "Automático")}</Button>
        <Button variant="outline" onclick={cerrar}>{tr("Cancel", "Cancelar")}</Button>
        <Button type="submit" disabled={guardando}>{tr("Save", "Guardar")}</Button>
      </Dialog.Footer>
    </form>
  </Dialog.Content>
</Dialog.Root>
