<!--
  Botón "Pedir arreglo": copia el pedido que armó el hub (askFor) para pegarlo
  en un agente conectado al MCP. Se cambia ahí mismo, antes de mandarlo.
-->
<script lang="ts">
  import { tr } from "$lib/i18n.ts";
  import Bot from "@lucide/svelte/icons/bot";
  import CopiarTexto from "$lib/components/CopiarTexto.svelte";

  let { texto, otro = false }: { texto: string; otro?: boolean } = $props();
</script>

<CopiarTexto
  pedir={() => Promise.resolve(texto)}
  icono={Bot}
  rotulo={otro ? tr("Ask for another fix", "Pedir otro arreglo") : tr("Ask for a fix", "Pedir arreglo")}
  copiado={tr("Copied: paste it in your agent", "Copiado: pegalo en tu agente")}
  titulo={tr("Request for the agent", "Pedido para el agente")}
  ayuda={tr("Copies a request to paste into your AI agent, where you can change it before sending it", "Copia un pedido para pegar en tu agente de IA, donde lo podés cambiar antes de mandarlo")}
/>
