<!--
  Botón "Pedir arreglo". Con un ayudante conectado manda el pedido y el agente
  trabaja solo; al lado queda el de copiarlo, para cambiarlo antes. Sin
  ayudante, copia el pedido para pegarlo en un agente conectado al MCP.
-->
<script lang="ts">
  import { tr } from "$lib/i18n.ts";
  import Bot from "@lucide/svelte/icons/bot";
  import Copy from "@lucide/svelte/icons/copy";
  import type { AskBox } from "$lib/api.gen.ts";
  import { post } from "$lib/api.ts";
  import { Button } from "$lib/components/ui/button/index.ts";
  import CopiarTexto from "$lib/components/CopiarTexto.svelte";

  let { ask, otro = false, enviado = () => {} }: { ask: AskBox; otro?: boolean; enviado?: () => void } = $props();
  let ocupado = $state(false);
  let error = $state("");
  const corriendo = $derived(ask.helper.state === "queued" || ask.helper.state === "working");
  const rotulo = $derived(otro ? tr("Ask for another fix", "Pedir otro arreglo") : tr("Ask for a fix", "Pedir arreglo"));

  // Lo que falló ya no vale cuando el ayudante cambia de estado.
  $effect(() => {
    void ask.helper.state;
    error = "";
  });

  async function mandar() {
    ocupado = true;
    error = await post("/ask", { ref: ask.ref });
    enviado();
    ocupado = false;
  }
</script>

{#snippet copiar(soloIcono: boolean)}
  <CopiarTexto
    pedir={() => Promise.resolve(ask.text)}
    icono={soloIcono ? Copy : Bot}
    {soloIcono}
    rotulo={soloIcono ? tr("Copy the request", "Copiar el pedido") : rotulo}
    copiado={tr("Copied: paste it in your agent", "Copiado: pegalo en tu agente")}
    titulo={tr("Request for the agent", "Pedido para el agente")}
    ayuda={tr("Copies a request to paste into your AI agent, where you can change it before sending it", "Copia un pedido para pegar en tu agente de IA, donde lo podés cambiar antes de mandarlo")}
  />
{/snippet}

{#if ask.helper.online || corriendo}
  <div class="flex items-center gap-2">
    <Button size="sm" variant="outline" disabled={ocupado || corriendo} title={error || tr("Your agent reads the report and sends a proposal that you approve", "Tu agente lee el informe y manda una propuesta que aprobás vos")} onclick={mandar}>
      <Bot />{corriendo ? tr("The agent is working", "El agente está trabajando") : error ? tr("Failed", "No se pudo") : rotulo}
    </Button>
    {#if !corriendo}{@render copiar(true)}{/if}
  </div>
{:else}
  {@render copiar(false)}
{/if}
