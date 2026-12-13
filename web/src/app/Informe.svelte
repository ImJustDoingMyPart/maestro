<!--
  Botón "Copiar informe": pide el informe del servicio (Markdown con estado,
  checks, logs y compose, con los secretos censurados) y lo copia. Si el
  navegador no da el portapapeles (sin HTTPS), lo muestra en un diálogo
  para copiarlo a mano.
-->
<script lang="ts">
  import { tr } from "$lib/i18n.ts";
  import Check from "@lucide/svelte/icons/check";
  import ClipboardCopy from "@lucide/svelte/icons/clipboard-copy";
  import { Button } from "$lib/components/ui/button/index.ts";
  import * as Dialog from "$lib/components/ui/dialog/index.ts";
  import { Textarea } from "$lib/components/ui/textarea/index.ts";

  let { url }: { url: string } = $props();
  let ocupado = $state(false);
  let copiado = $state(false);
  let error = $state("");
  let texto = $state<string | null>(null);

  async function pedir(): Promise<string> {
    const r = await fetch(url, { credentials: "same-origin" });
    if (!r.ok) throw new Error(tr("the hub answered ", "el hub respondió ") + r.status);
    return r.text();
  }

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
      setTimeout(() => (copiado = false), 2000);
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

<Button size="sm" variant="outline" disabled={ocupado} title={error || tr("Copies a Markdown summary (state, checks, logs and compose, with secrets redacted) to paste into an AI agent", "Copia un resumen en Markdown (estado, checks, logs y compose, con los secretos censurados) para pegarlo en un agente de IA")} {onclick}>
  {#if copiado}<Check />{tr("Copied", "Copiado")}{:else}<ClipboardCopy />{error ? tr("Failed", "No se pudo") : tr("Copy report", "Copiar informe")}{/if}
</Button>

<Dialog.Root open={texto !== null} onOpenChange={(o) => !o && (texto = null)}>
  <Dialog.Content>
    <Dialog.Header>
      <Dialog.Title>{tr("AI report", "Informe para IA")}</Dialog.Title>
      <Dialog.Description>{tr("The browser would not copy it on its own (no clipboard without HTTPS). Copy it with Ctrl+C: it is already selected.", "El navegador no dejó copiarlo solo (sin HTTPS no da el portapapeles). Copialo con Ctrl+C: ya está seleccionado.")}</Dialog.Description>
    </Dialog.Header>
    <Textarea readonly aria-label={tr("Report", "Informe")} value={texto ?? ""} rows={12} class="font-interfaz text-chico" {@attach (n) => { n.focus(); (n as HTMLTextAreaElement).select(); }} />
    <Dialog.Footer>
      <Button variant="outline" href={url} target="_blank" rel="noopener">{tr("Open as text", "Abrir como texto")}</Button>
      <Button onclick={() => (texto = null)}>{tr("Close", "Cerrar")}</Button>
    </Dialog.Footer>
  </Dialog.Content>
</Dialog.Root>
