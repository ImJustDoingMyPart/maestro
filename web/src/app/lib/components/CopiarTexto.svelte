<!--
  Un botón que copia un texto para pegarlo en un agente: el informe
  (Informe.svelte) o el pedido de arreglo (PedirArreglo.svelte). Si el
  navegador no da el portapapeles (sin HTTPS), lo muestra en un diálogo para
  copiarlo a mano.
-->
<script lang="ts">
  import { tr } from "$lib/i18n.ts";
  import type { Component } from "svelte";
  import Check from "@lucide/svelte/icons/check";
  import { Button } from "$lib/components/ui/button/index.ts";
  import * as Dialog from "$lib/components/ui/dialog/index.ts";
  import { Textarea } from "$lib/components/ui/textarea/index.ts";

  let {
    rotulo,
    copiado: hecho = tr("Copied", "Copiado"),
    ayuda,
    titulo,
    icono: Icono,
    pedir,
    url = "",
    soloIcono = false,
  }: {
    rotulo: string;
    copiado?: string; // lo que dice el botón después de copiar
    ayuda: string;
    titulo: string; // el del diálogo
    icono: Component;
    pedir: () => Promise<string>;
    url?: string; // dónde abrirlo como texto
    soloIcono?: boolean; // el rótulo queda como nombre del botón
  } = $props();
  let ocupado = $state(false);
  let copiado = $state(false);
  let error = $state("");
  let texto = $state<string | null>(null);

  // El pedido al portapapeles sale dentro del clic (Safari lo exige): el
  // texto va como promesa dentro del ClipboardItem.
  function copiar(t: Promise<string>): Promise<void> {
    if (!window.isSecureContext || !navigator.clipboard) return Promise.reject(new Error(tr("no clipboard", "sin portapapeles")));
    if (window.ClipboardItem && navigator.clipboard.write) {
      return navigator.clipboard.write([new ClipboardItem({ "text/plain": t.then((x) => new Blob([x], { type: "text/plain" })) })]);
    }
    return t.then((x) => navigator.clipboard.writeText(x));
  }
  // Un permiso del portapapeles colgado no puede dejar el botón apagado.
  const dentroDe = <T,>(p: Promise<T>, ms: number) =>
    Promise.race([p, new Promise<never>((_, rej) => setTimeout(() => rej(new Error(tr("the clipboard did not respond", "el portapapeles no respondió"))), ms))]);

  async function onclick() {
    ocupado = true;
    error = "";
    const t = pedir();
    try {
      await dentroDe(copiar(t), 3000);
      copiado = true;
      setTimeout(() => (copiado = false), 4000);
    } catch {
      try {
        texto = await t;
      } catch (e) {
        error = tr("Failed: ", "No se pudo: ") + (e instanceof Error ? e.message : String(e));
      }
    } finally {
      ocupado = false;
    }
  }
</script>

<Button size={soloIcono ? "icon-sm" : "sm"} variant="outline" disabled={ocupado} title={error || ayuda} aria-label={soloIcono ? rotulo : undefined} {onclick}>
  {#if soloIcono}{#if copiado}<Check />{:else}<Icono />{/if}{:else if copiado}<Check />{hecho}{:else}<Icono />{error ? tr("Failed", "No se pudo") : rotulo}{/if}
</Button>

<Dialog.Root open={texto !== null} onOpenChange={(o) => !o && (texto = null)}>
  <Dialog.Content>
    <Dialog.Header>
      <Dialog.Title>{titulo}</Dialog.Title>
      <Dialog.Description>{tr("The browser would not copy it on its own (no clipboard without HTTPS). Copy it with Ctrl+C: it is already selected.", "El navegador no dejó copiarlo solo (sin HTTPS no da el portapapeles). Copialo con Ctrl+C: ya está seleccionado.")}</Dialog.Description>
    </Dialog.Header>
    <Textarea readonly aria-label={titulo} value={texto ?? ""} rows={12} class="font-interfaz text-chico" {@attach (n) => { n.focus(); (n as HTMLTextAreaElement).select(); }} />
    <Dialog.Footer>
      {#if url}<Button variant="outline" href={url} target="_blank" rel="noopener">{tr("Open as text", "Abrir como texto")}</Button>{/if}
      <Button onclick={() => (texto = null)}>{tr("Close", "Cerrar")}</Button>
    </Dialog.Footer>
  </Dialog.Content>
</Dialog.Root>
