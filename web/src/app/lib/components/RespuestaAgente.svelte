<!--
  Lo que dijo el agente cuando terminó sin mandar una propuesta (le falta un
  dato, o no pudo correr). Lo escribió un modelo que leyó logs: va como texto y
  con su autor dicho.
-->
<script lang="ts">
  import { tr } from "$lib/i18n.ts";
  import type { HelperView } from "$lib/api.gen.ts";

  let { helper }: { helper: HelperView } = $props();
</script>

{#if (helper.state === "done" || helper.state === "failed") && helper.answer}
  <div class="bg-card ring-border flex max-w-lectura flex-col gap-2 rounded-caja p-3 ring-1" role="status">
    <h3 class="text-muted-foreground text-rotulo uppercase tracking-rotulo">{helper.state === "done" ? tr("The agent answered without a proposal", "El agente respondió sin propuesta") : tr("The agent could not run", "El agente no pudo correr")}</h3>
    <p class="max-h-svh overflow-auto font-prosa break-words whitespace-pre-wrap">{helper.answer}</p>
  </div>
{/if}
