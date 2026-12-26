<!--
  Ajustes (/settings): lo que se toca de vez en cuando, una fila por cosa.
  El idioma vale para la interfaz, los avisos y el informe; cambiarlo
  recarga la página, y si maestro.yaml lo fija con language: queda
  deshabilitado.
-->
<script lang="ts">
  import Bot from "@lucide/svelte/icons/bot";
  import Download from "@lucide/svelte/icons/download";
  import Languages from "@lucide/svelte/icons/languages";
  import * as Item from "$lib/components/ui/item/index.ts";
  import * as ToggleGroup from "$lib/components/ui/toggle-group/index.ts";
  import { Button } from "$lib/components/ui/button/index.ts";
  import { lang, tr } from "$lib/i18n.ts";
  import type { PageData } from "$lib/api.gen.ts";
  import { post } from "$lib/api.ts";
  import { cargar } from "$lib/cargar.svelte.ts";
  import Marco from "./Marco.svelte";
  import Aviso from "./Aviso.svelte";

  let { demo = false }: { demo?: boolean } = $props();

  const pagina = cargar<Pick<PageData, "mcp">>("/settings");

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

<Marco titulo={tr("Settings", "Ajustes")} activo={tr("Settings", "Ajustes")} {demo}>
  <Aviso texto={error} />
  <Item.Group class="max-w-pagina gap-2">
    <Item.Root variant="outline">
      <Item.Media variant="icon"><Languages /></Item.Media>
      <Item.Content>
        <Item.Title>{tr("Language", "Idioma")}</Item.Title>
        <Item.Description>{fijo ? tr("Set in maestro.yaml", "Viene de maestro.yaml") : tr("Interface and alerts.", "Interfaz y avisos.")}</Item.Description>
      </Item.Content>
      <Item.Actions>
        <ToggleGroup.Root type="single" size="sm" aria-label={tr("Language", "Idioma")} value={lang} disabled={fijo} onValueChange={elegir}>
          {#each idiomas as [v, nombre] (v)}<ToggleGroup.Item value={v}>{nombre}</ToggleGroup.Item>{/each}
        </ToggleGroup.Root>
      </Item.Actions>
    </Item.Root>
    <Item.Root variant="outline">
      <Item.Media variant="icon"><Download /></Item.Media>
      <Item.Content>
        <Item.Title>{tr("Export maestro.yaml", "Exportar maestro.yaml")}</Item.Title>
        <Item.Description>{tr("What you configured in the interface.", "Lo configurado desde la interfaz.")}</Item.Description>
      </Item.Content>
      <Item.Actions>
        <Button variant="outline" size="sm" href="/export">{tr("Open", "Abrir")}</Button>
      </Item.Actions>
    </Item.Root>
    <Item.Root variant="outline">
      <Item.Media variant="icon"><Bot /></Item.Media>
      <Item.Content>
        <Item.Title>{tr("AI agents (MCP)", "Agentes de IA (MCP)")}</Item.Title>
        <Item.Description>{pagina.data?.mcp === false ? tr("Off: it needs mcp_token in maestro.yaml.", "Apagado: hace falta mcp_token en maestro.yaml.") : tr("They read reports and propose fixes that you approve.", "Leen informes y proponen arreglos que aprobás vos.")}</Item.Description>
      </Item.Content>
      <Item.Actions>
        <Button variant="outline" size="sm" href="/proposals">{tr("Proposals", "Propuestas")}</Button>
      </Item.Actions>
    </Item.Root>
  </Item.Group>
</Marco>
