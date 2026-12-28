<!--
  Una propuesta entera, en una sola caja y siempre en el mismo orden: en qué
  está, qué problema hay (o qué pasó), qué ocurre si se aprueba, los detalles
  plegados y, al pie, lo que se puede hacer. Solo dibuja; los pedidos los hace
  Propuesta.svelte (así el muestrario usa esta misma pieza).

  El cambio va plegado, pero lo que tiene de riesgoso queda siempre a la
  vista. El motivo y la evidencia los escribió un modelo que leyó logs: van
  como texto y con su autor dicho.
-->
<script lang="ts">
  import { tr } from "$lib/i18n.ts";
  import Check from "@lucide/svelte/icons/check";
  import FilePen from "@lucide/svelte/icons/file-pen";
  import Terminal from "@lucide/svelte/icons/terminal";
  import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
  import Undo from "@lucide/svelte/icons/undo-2";
  import X from "@lucide/svelte/icons/x";
  import type { ProposalDetail } from "$lib/api.gen.ts";
  import { dateTime } from "$lib/format.ts";
  import { Button } from "$lib/components/ui/button/index.ts";
  import * as Card from "$lib/components/ui/card/index.ts";
  import * as Dialog from "$lib/components/ui/dialog/index.ts";
  import { Label } from "$lib/components/ui/label/index.ts";
  import { Textarea } from "$lib/components/ui/textarea/index.ts";
  import Desplegable from "$lib/components/Desplegable.svelte";
  import Diff from "$lib/components/Diff.svelte";
  import Estado from "$lib/components/Estado.svelte";
  import RespuestaAgente from "$lib/components/RespuestaAgente.svelte";
  import PedirArreglo from "$lib/components/PedirArreglo.svelte";
  import Logs from "$lib/components/Logs.svelte";

  let {
    p,
    ocupado = false,
    aprobar,
    rechazar,
    revertir,
    enviado = () => {},
  }: { p: ProposalDetail; ocupado?: boolean; aprobar: () => void; rechazar: (motivo: string) => void; revertir: () => void; enviado?: () => void } = $props();

  let pregunta = $state<"" | "rechazar" | "revertir">("");
  let motivo = $state("");
  const espera = $derived(p.state === "pending");
  const corriendo = $derived(p.state === "applying" || p.state === "reverting");
  const cambios = $derived.by(() => {
    const ls = p.diff.split("\n");
    return { entran: ls.filter((l) => l.startsWith("+")).length, salen: ls.filter((l) => l.startsWith("-")).length };
  });
  // Maestro busca las líneas sin el "(×N)" que agrega el informe (report.Missing).
  const sinRepeticion = (l: string) => l.replace(/ ?\(×\d+[^)]*\)/g, "").trim();
  const sinEncontrar = $derived(p.unverified ?? []);
  const resultado = $derived(
    {
      applying: tr("Writing the file and running the command.", "Escribiendo el archivo y corriendo el comando."),
      verifying: tr("The command finished. Waiting for the service to stay healthy, for up to a few minutes.", "El comando terminó. Se espera a que el servicio quede sano, por unos minutos como mucho."),
      reverting: tr("Putting the previous file back and running up.", "Poniendo el archivo anterior y corriendo up."),
      resolved: tr("It was applied and the service is healthy.", "Se aplicó y el servicio está sano."),
      unrecovered: tr("It was applied, but the service did not get healthy in time.", "Se aplicó, pero el servicio no quedó sano a tiempo."),
      reverted: tr("The previous file is back in place.", "Volvió el archivo anterior."),
      rejected: tr("It was rejected. Nothing was changed.", "Se rechazó. No se cambió nada."),
      expired: tr("It can no longer be applied. Nothing was changed.", "Ya no se puede aplicar. No se cambió nada."),
      failed: tr("Something failed on the way.", "Algo falló en el camino."),
    }[p.state] ?? "",
  );

  function responder() {
    const que = pregunta;
    pregunta = "";
    if (que === "rechazar") rechazar(motivo);
    else revertir();
  }
</script>

{#snippet rotulo(texto: string)}
  <h3 class="text-muted-foreground text-rotulo uppercase tracking-rotulo">{texto}</h3>
{/snippet}

{#snippet riesgos()}
  {#each p.risks ?? [] as r, i (i)}
    <li class="flex gap-2"><TriangleAlert class="text-aviso mt-0.5 size-4 shrink-0" /><span class="min-w-0 break-words">{r.text}{#if r.value}<span class="text-muted-foreground block text-chico">{r.value}</span>{/if}</span></li>
  {/each}
  {#each p.warnings ?? [] as w, i (i)}
    <li class="flex gap-2"><TriangleAlert class="text-aviso mt-0.5 size-4 shrink-0" /><span class="min-w-0 break-words">{w}</span></li>
  {/each}
{/snippet}

{#snippet cuantas()}<span class="text-bien">+{cambios.entran}</span> <span class="text-mal">−{cambios.salen}</span>{/snippet}

{#snippet evidencia()}
  <p class="text-muted-foreground text-chico">{tr("An AI agent wrote this from the logs. It can be wrong or be misled by them.", "Lo escribió un agente de IA a partir de los logs. Se puede equivocar o lo pueden engañar.")}</p>
  <pre class="bg-muted rounded-caja p-3 text-chico break-words whitespace-pre-wrap">{#each p.evidence.split("\n") as l, i (i)}<span class={["block", sinEncontrar.includes(sinRepeticion(l)) && "text-aviso"]}>{l || " "}</span>{/each}</pre>
  {#if sinEncontrar.length}
    <p class="text-muted-foreground text-chico">{tr("In yellow, what Maestro did not find in the reports of the stack.", "En amarillo, lo que Maestro no encontró en los informes del stack.")}</p>
  {/if}
{/snippet}

{#snippet faltan()}{#if sinEncontrar.length}<span class="text-aviso">{sinEncontrar.length} {tr("not found", "sin encontrar")}</span>{/if}{/snippet}

<Card.Root class="max-w-lectura gap-0 py-0">
  <Card.Header class="border-b py-4">
    <Card.Title class="flex items-center gap-2"><Estado estado={p.level} soloPunto texto={p.label} />{p.label}</Card.Title>
    <Card.Description class="text-chico"><a class="hover:underline" href={p.stackHref}>{p.stack}</a> · {p.expires ? tr("expires ", "vence ") + dateTime(p.expires) : dateTime(p.changed)}</Card.Description>
  </Card.Header>

  <Card.Content class="gap-6 py-4">
    {#if espera}
      <section class="flex flex-col gap-2">
        {@render rotulo(tr("The problem in ", "El problema en ") + p.service + tr(", according to the agent", ", según el agente"))}
        <p class="nota break-words whitespace-pre-wrap">{p.reason}</p>
      </section>
      <section class="flex flex-col gap-2">
        {@render rotulo(tr("If you approve", "Si aprobás"))}
        <ul class="flex flex-col gap-2">
          {#if p.diff}<li class="flex gap-2"><FilePen class="text-muted-foreground mt-0.5 size-4 shrink-0" /><span class="min-w-0 break-words">{tr("The compose file is changed", "Se cambia el compose")}{p.services?.length ? ": " + p.services.join(", ") : ""}</span></li>{/if}
          <li class="flex gap-2"><Terminal class="text-muted-foreground mt-0.5 size-4 shrink-0" /><span class="min-w-0 break-words">{tr("It runs ", "Corre ")}{p.command}{tr(" on the whole stack", " en todo el stack")}</span></li>
          {#if !p.diff && p.command.includes(" up")}<li class="flex gap-2"><TriangleAlert class="text-aviso mt-0.5 size-4 shrink-0" /><span class="min-w-0 break-words">{tr("It also applies any edit to the compose file or .env that was saved without running up", "También aplica lo que se haya guardado en el compose o en el .env sin correr up")}</span></li>{/if}
          {@render riesgos()}
        </ul>
      </section>
    {:else}
      <section class="flex flex-col gap-2" role="status">
        {@render rotulo(p.open ? tr("What is happening", "Qué está pasando") : tr("What happened", "Qué pasó"))}
        <p class="font-prosa">{resultado}</p>
        {#if p.detail}<p class="text-muted-foreground text-chico break-words">{p.state === "rejected" ? tr("Your answer to the agent: ", "Tu respuesta al agente: ") : ""}{p.detail}</p>{/if}
        <RespuestaAgente helper={p.ask.helper} />
        {#if p.state === "unrecovered" || p.state === "failed"}
          <p class="nota">
            {p.canRevert
              ? tr("The change is still in the compose file. You can undo it, or leave it and ask the agent for another fix: it will see this one and how it ended.", "El cambio sigue en el compose. Podés volver atrás, o dejarlo y pedirle otro arreglo al agente: va a ver este y cómo terminó.")
              : tr("The compose file is as it was before. You can ask the agent for another fix: it will see this one and how it ended.", "El compose está como antes. Podés pedirle otro arreglo al agente: va a ver este y cómo terminó.")}
          </p>
        {/if}
      </section>
      {#if corriendo && p.run}
        {#key p.run}<Logs stream={p.run} rotulo={tr("the output", "la salida")} fijo />{/key}
      {/if}
    {/if}
  </Card.Content>

  {#if p.output && !corriendo}
    <Desplegable titulo={tr("Output of the command", "Salida del comando")}>
      <pre class="bg-muted max-h-svh overflow-auto rounded-caja p-3 text-chico break-words whitespace-pre-wrap">{p.output}</pre>
    </Desplegable>
  {/if}
  {#if p.diff}
    <Desplegable titulo={tr("What changes", "Qué cambia")} nota={cuantas}>
      <Diff texto={p.diff} />
      {#if !espera && (p.risks?.length || p.warnings?.length)}<ul class="flex flex-col gap-2">{@render riesgos()}</ul>{/if}
      {#if p.commit}<p class="text-muted-foreground text-chico">commit {p.commit.slice(0, 7)}</p>{/if}
    </Desplegable>
  {/if}
  {#if espera}
    <Desplegable titulo={tr("Agent’s evidence", "Evidencia del agente")} nota={faltan}>{@render evidencia()}</Desplegable>
  {:else}
    <Desplegable titulo={tr("Why the agent proposed it", "Por qué lo propuso el agente")} nota={faltan}>
      <p class="nota break-words whitespace-pre-wrap">{p.reason}</p>
      {@render evidencia()}
    </Desplegable>
  {/if}

  {#if espera}
    <Card.Footer class="grid grid-cols-2 gap-2 border-t pb-4 sm:flex sm:justify-end">
      <Button variant="outline" onclick={() => (pregunta = "rechazar")}><X />{tr("Reject", "Rechazar")}</Button>
      <Button disabled={ocupado} onclick={aprobar}><Check />{tr("Approve", "Aprobar")}</Button>
    </Card.Footer>
  {:else if p.canRevert || p.ask.text}
    <Card.Footer class="flex flex-wrap justify-end gap-2 border-t pb-4">
      {#if p.canRevert}<Button variant="outline" onclick={() => (pregunta = "revertir")}><Undo />{tr("Undo", "Volver atrás")}</Button>{/if}
      {#if p.ask.text}<PedirArreglo ask={p.ask} otro {enviado} />{/if}
    </Card.Footer>
  {/if}
</Card.Root>

<Dialog.Root open={pregunta !== ""} onOpenChange={(o) => !o && (pregunta = "")}>
  <Dialog.Content>
    {#if pregunta === "rechazar"}
      <Dialog.Header>
        <Dialog.Title>{tr("Reject the proposal", "Rechazar la propuesta")}</Dialog.Title>
        <Dialog.Description>{tr("Nothing is changed.", "No se cambia nada.")}</Dialog.Description>
      </Dialog.Header>
      <div class="grid gap-2">
        <Label for="p-motivo">{tr("Why (optional, the agent will read it)", "Por qué (opcional, lo va a leer el agente)")}</Label>
        <Textarea id="p-motivo" bind:value={motivo} maxlength={500} />
      </div>
    {:else}
      <Dialog.Header>
        <Dialog.Title>{tr("Undo the change", "Volver atrás")}</Dialog.Title>
        <Dialog.Description>{tr("Puts the previous compose file back and runs up. It does not recover data: if the new version changed a database, restore the backup.", "Pone el compose anterior y corre up. No recupera datos: si la versión nueva modificó una base, hay que restaurar el respaldo.")}</Dialog.Description>
      </Dialog.Header>
    {/if}
    <Dialog.Footer>
      <Button variant="outline" onclick={() => (pregunta = "")}>{tr("Cancel", "Cancelar")}</Button>
      <Button disabled={ocupado} onclick={responder}>{pregunta === "rechazar" ? tr("Reject", "Rechazar") : tr("Undo", "Volver atrás")}</Button>
    </Dialog.Footer>
  </Dialog.Content>
</Dialog.Root>
