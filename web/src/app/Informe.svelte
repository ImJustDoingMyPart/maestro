<!--
  Botón "Copiar informe": copia el informe del servicio (Markdown con estado,
  checks, logs y compose, con los secretos censurados).
-->
<script lang="ts">
  import { tr } from "$lib/i18n.ts";
  import ClipboardCopy from "@lucide/svelte/icons/clipboard-copy";
  import CopiarTexto from "$lib/components/CopiarTexto.svelte";

  let { url }: { url: string } = $props();

  async function pedir(): Promise<string> {
    const r = await fetch(url, { credentials: "same-origin" });
    if (!r.ok) throw new Error(tr("the hub answered ", "el hub respondió ") + r.status);
    return r.text();
  }
</script>

<CopiarTexto
  {pedir}
  {url}
  icono={ClipboardCopy}
  rotulo={tr("Copy report", "Copiar informe")}
  titulo={tr("AI report", "Informe para IA")}
  ayuda={tr("Copies a Markdown summary (state, checks, logs and compose, with secrets redacted) to paste into an AI agent", "Copia un resumen en Markdown (estado, checks, logs y compose, con los secretos censurados) para pegarlo en un agente de IA")}
/>
