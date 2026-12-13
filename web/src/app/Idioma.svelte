<!--
  El idioma de Maestro (interfaz, avisos e informe): el selector segmentado,
  en el lateral y en "Más". Cambiarlo recarga la página. Si maestro.yaml lo
  fija (language:), queda deshabilitado.
-->
<script lang="ts">
  import * as ToggleGroup from "$lib/components/ui/toggle-group/index.ts";
  import { lang, tr } from "$lib/i18n.ts";
  import { post } from "$lib/api.ts";

  // Cada idioma se nombra en su propia lengua.
  const idiomas = [
    ["en", "EN", "English"],
    ["es", "ES", "Español"],
  ];
  const fijo = document.documentElement.hasAttribute("data-lang-locked");
  let error = $state("");

  async function elegir(v: string) {
    if (!v || v === lang) return;
    error = await post("/language", { lang: v });
    if (!error) location.reload();
  }
</script>

<div class="flex items-center justify-between gap-2 px-2 py-1" title={fijo ? tr("Set in maestro.yaml", "Viene de maestro.yaml") : undefined}>
  <span class="text-muted-foreground text-rotulo uppercase tracking-rotulo">{tr("Language", "Idioma")}</span>
  <ToggleGroup.Root type="single" size="sm" aria-label={tr("Language", "Idioma")} value={lang} disabled={fijo} onValueChange={elegir}>
    {#each idiomas as [v, corto, largo] (v)}<ToggleGroup.Item value={v} title={largo} aria-label={largo}>{corto}</ToggleGroup.Item>{/each}
  </ToggleGroup.Root>
</div>
{#if error}<p class="text-mal px-2 text-chico">{error}</p>{/if}
