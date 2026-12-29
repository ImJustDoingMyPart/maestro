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
  import SquareTerminal from "@lucide/svelte/icons/square-terminal";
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

  const pagina = cargar<Pick<PageData, "mcp" | "agent">>("/settings");

  // Cada idioma se nombra en su propia lengua.
  const idiomas = [
    ["en", "English"],
    ["es", "Español"],
  ];
  const fijo = document.documentElement.hasAttribute("data-lang-locked");
  let error = $state("");

  // Los presets del ayudante (internal/helper).
  const agentes = [
    ["claude", "Claude Code"],
    ["codex", "Codex"],
    ["agy", "Antigravity"],
  ];
  const agente = $derived(pagina.data?.agent);
  const propio = $derived(agente?.have?.includes("custom") ?? false);
  const notaAgente = $derived(
    !agente?.online
      ? tr("No helper connected: “Ask for a fix” copies the request.", "Sin ayudante conectado: «Pedir arreglo» copia el pedido.")
      : propio
        ? tr("The helper runs your own command.", "El ayudante corre un comando propio.")
        : tr("The one that runs when you ask for a fix.", "El que corre cuando pedís un arreglo."),
  );

  async function elegirAgente(v: string) {
    if (!v || v === agente?.chosen) return;
    error = await post("/agent", { agent: v });
    if (!error && pagina.data?.agent) pagina.data.agent.chosen = v;
  }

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
    {#if agente}
      <Item.Root variant="outline">
        <Item.Media variant="icon"><SquareTerminal /></Item.Media>
        <Item.Content>
          <Item.Title>{tr("Agent", "Agente")}</Item.Title>
          <Item.Description>{notaAgente}</Item.Description>
        </Item.Content>
        {#if !propio}
          <Item.Actions>
            <ToggleGroup.Root type="single" size="sm" aria-label={tr("Agent", "Agente")} value={agente.chosen} disabled={!agente.online} onValueChange={elegirAgente}>
              {#each agentes as [v, nombre] (v)}
                <ToggleGroup.Item value={v} disabled={!agente.have?.includes(v)} title={agente.have?.includes(v) ? undefined : tr("Not installed on the helper’s machine", "No está instalado en la máquina del ayudante")}>{nombre}</ToggleGroup.Item>
              {/each}
            </ToggleGroup.Root>
          </Item.Actions>
        {/if}
      </Item.Root>
    {/if}
  </Item.Group>
</Marco>
