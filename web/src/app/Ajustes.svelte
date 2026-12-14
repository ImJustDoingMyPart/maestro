<!--
  Ajustes, al pie del lateral y en "Más": un menú con lo que se toca de vez
  en cuando. El idioma (interfaz, avisos e informe; cambiarlo recarga la
  página, y si maestro.yaml lo fija con language: queda deshabilitado) y la
  exportación de maestro.yaml.
-->
<script lang="ts">
  import Settings from "@lucide/svelte/icons/settings";
  import Download from "@lucide/svelte/icons/download";
  import * as DropdownMenu from "$lib/components/ui/dropdown-menu/index.ts";
  import { lang, tr } from "$lib/i18n.ts";
  import { post } from "$lib/api.ts";
  import { ir } from "$lib/ruta.svelte.ts";
  import { cn } from "$lib/utils.ts";

  let { activo = false }: { activo?: boolean } = $props();

  // Cada idioma se nombra en su propia lengua.
  const idiomas = [
    ["en", "English"],
    ["es", "Español"],
  ];
  const fijo = document.documentElement.hasAttribute("data-lang-locked");
  let error = $state("");

  async function elegir(v: string) {
    if (!v || v === lang) return;
    error = await post("/language", { lang: v });
    if (!error) location.reload();
  }
</script>

<DropdownMenu.Root>
  <DropdownMenu.Trigger>
    {#snippet child({ props })}
      <button {...props} class={cn("flex w-full items-center gap-2 rounded-control px-2 py-2 text-rotulo font-medio uppercase tracking-rotulo [&_svg]:size-4", activo ? "bg-primary text-primary-foreground" : "hover:bg-muted")}>
        <Settings />{tr("Settings", "Ajustes")}
      </button>
    {/snippet}
  </DropdownMenu.Trigger>
  <DropdownMenu.Content align="start" side="top">
    <DropdownMenu.Label>{tr("Language", "Idioma")}{#if fijo} · maestro.yaml{/if}</DropdownMenu.Label>
    <DropdownMenu.RadioGroup value={lang} onValueChange={elegir}>
      {#each idiomas as [v, nombre] (v)}<DropdownMenu.RadioItem value={v} disabled={fijo}>{nombre}</DropdownMenu.RadioItem>{/each}
    </DropdownMenu.RadioGroup>
    <DropdownMenu.Separator />
    <DropdownMenu.Item onSelect={() => ir("/export")}><Download />{tr("Export maestro.yaml", "Exportar maestro.yaml")}</DropdownMenu.Item>
  </DropdownMenu.Content>
</DropdownMenu.Root>
{#if error}<p class="text-mal px-2 text-chico">{error}</p>{/if}
