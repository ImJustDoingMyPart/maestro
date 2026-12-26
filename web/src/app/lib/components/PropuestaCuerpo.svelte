<!--
  Una propuesta entera: qué cambia, con qué riesgos, qué dijo el agente y qué
  pasó después de aprobarla. Solo dibuja; los pedidos los hace
  Propuesta.svelte (así el muestrario usa esta misma pieza).

  El motivo y la evidencia los escribió un modelo que leyó logs: van como
  texto, debajo del cambio y con su autor dicho, porque lo que se aprueba es
  el cambio y no la explicación.
-->
<script lang="ts">
  import { tr } from "$lib/i18n.ts";
  import type { Snippet } from "svelte";
  import Check from "@lucide/svelte/icons/check";
  import CircleAlert from "@lucide/svelte/icons/circle-alert";
  import CircleCheck from "@lucide/svelte/icons/circle-check";
  import Server from "@lucide/svelte/icons/server";
  import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
  import Undo from "@lucide/svelte/icons/undo-2";
  import X from "@lucide/svelte/icons/x";
  import type { ProposalDetail } from "$lib/api.gen.ts";
  import { dateTime } from "$lib/format.ts";
  import { cn } from "$lib/utils.ts";
  import { Badge } from "$lib/components/ui/badge/index.ts";
  import { Button } from "$lib/components/ui/button/index.ts";
  import { Input } from "$lib/components/ui/input/index.ts";
  import { Label } from "$lib/components/ui/label/index.ts";
  import Diff from "$lib/components/Diff.svelte";
  import Estado from "$lib/components/Estado.svelte";
  import Logs from "$lib/components/Logs.svelte";

  let {
    p,
    ocupado = false,
    aprobar,
    rechazar,
    revertir,
  }: { p: ProposalDetail; ocupado?: boolean; aprobar: () => void; rechazar: (motivo: string) => void; revertir: () => void } = $props();

  let motivo = $state("");
  const corriendo = $derived(p.state === "applying" || p.state === "reverting");
  const resultado = $derived(
    {
      applying: tr("Writing the file and running the command.", "Escribiendo el archivo y corriendo el comando."),
      verifying: tr("The command finished. Waiting for the service to stay healthy, for up to a few minutes.", "El comando terminó. Se espera a que el servicio quede sano, por unos minutos como mucho."),
      reverting: tr("Putting the previous file back and running up.", "Poniendo el archivo anterior y corriendo up."),
      resolved: tr("It was applied and the service is healthy.", "Se aplicó y el servicio está sano."),
      unrecovered: tr("It was applied, but the service is still not healthy.", "Se aplicó, pero el servicio sigue sin estar sano."),
      reverted: tr("The previous file is back in place.", "Volvió el archivo anterior."),
      rejected: tr("It was rejected. Nothing was changed.", "Se rechazó. No se cambió nada."),
      expired: tr("It can no longer be applied. Nothing was changed.", "Ya no se puede aplicar. No se cambió nada."),
      failed: tr("Something failed on the way.", "Algo falló en el camino."),
    }[p.state] ?? "",
  );
  const borde = $derived({ up: "ring-bien", down: "ring-mal", degraded: "ring-aviso" }[p.level as string] ?? "ring-border");
</script>

{#snippet rotulo(texto: string)}
  <h2 class="text-muted-foreground text-rotulo uppercase tracking-rotulo">{texto}</h2>
{/snippet}

{#snippet seccion(titulo: string, contenido: Snippet)}
  <section class="flex flex-col gap-2">{@render rotulo(titulo)}{@render contenido()}</section>
{/snippet}

<div class="flex flex-wrap items-center gap-2">
  <Badge variant="outline"><Estado estado={p.level} soloPunto />{p.label}</Badge>
  <Badge variant="outline" href={p.stackHref}><Server />{p.stack}</Badge>
  {#if p.commit}<Badge variant="outline">commit {p.commit.slice(0, 7)}</Badge>{/if}
  <span class="text-muted-foreground text-chico tabular-nums">{dateTime(p.created)}{p.expires ? " · " + tr("expires ", "vence ") + dateTime(p.expires) : ""}</span>
</div>

{#if p.state !== "pending"}
  <div class={cn("flex items-start gap-3 rounded-caja p-3 ring-1", borde)} role="status">
    {#if p.level === "up"}<CircleCheck class="text-bien size-4 shrink-0" />{:else if p.level === "down"}<CircleAlert class="text-mal size-4 shrink-0" />{/if}
    <div class="flex min-w-0 flex-1 flex-col gap-2">
      <span>{resultado}</span>
      {#if p.detail}<span class="text-muted-foreground text-chico break-words">{p.detail}</span>{/if}
      {#if p.canRevert}
        <div class="flex flex-wrap items-center gap-3">
          <Button variant="outline" size="sm" disabled={ocupado} onclick={revertir}><Undo />{tr("Undo", "Volver atrás")}</Button>
          <span class="nota text-muted-foreground flex-1 text-chico">{tr("Puts the previous compose file back and runs up. It does not recover data: if the new version changed a database, restore the backup.", "Pone el compose anterior y corre up. No recupera datos: si la versión nueva modificó una base, hay que restaurar el respaldo.")}</span>
        </div>
      {/if}
    </div>
  </div>
{/if}

{#if corriendo && p.run}
  {#key p.run}<Logs stream={p.run} rotulo={tr("the output", "la salida")} fijo />{/key}
{:else if p.output}
  {#snippet salida()}<pre class="bg-muted max-h-svh overflow-auto rounded-caja p-3 text-chico break-words whitespace-pre-wrap">{p.output}</pre>{/snippet}
  {@render seccion(tr("End of the output", "Final de la salida"), salida)}
{/if}

{#if p.risks?.length || p.warnings?.length}
  <div class="ring-aviso flex items-start gap-3 rounded-caja p-3 ring-1" role="note">
    <TriangleAlert class="text-aviso size-4 shrink-0" />
    <ul class="flex min-w-0 flex-1 flex-col gap-2">
      {#each p.risks ?? [] as r, i (i)}
        <li class="flex flex-col"><span>{r.text}</span>{#if r.value}<span class="text-muted-foreground text-chico break-words">{r.value}</span>{/if}</li>
      {/each}
      {#each p.warnings ?? [] as w, i (i)}<li class="text-chico break-words">{w}</li>{/each}
    </ul>
  </div>
{/if}

{#snippet cambio()}
  {#if p.diff}<Diff texto={p.diff} />{/if}
  <p class="nota text-muted-foreground text-chico">{p.diff ? tr("Then it runs ", "Después corre ") : tr("Runs ", "Corre ")}<code class="text-foreground">{p.command}</code>{tr(" on the whole stack.", " en el stack entero.")}</p>
{/snippet}
{@render seccion(tr("What changes", "Qué cambia"), cambio)}

{#snippet dicho()}
  <div class="bg-card ring-border flex flex-col gap-3 rounded-caja p-4 ring-1">
    <p class="nota break-words whitespace-pre-wrap">{p.reason}</p>
    <pre class="text-muted-foreground border-t pt-3 text-chico break-words whitespace-pre-wrap">{p.evidence}</pre>
  </div>
  {#if p.unverified?.length}
    <div class="ring-aviso flex items-start gap-3 rounded-caja p-3 ring-1" role="note">
      <TriangleAlert class="text-aviso size-4 shrink-0" />
      <div class="flex min-w-0 flex-1 flex-col gap-2">
        <span>{tr("Maestro did not find these lines of the evidence in the reports of the stack:", "Maestro no encontró estas líneas de la evidencia en los informes del stack:")}</span>
        {#each p.unverified as l, i (i)}<span class="text-muted-foreground text-chico break-words">{l}</span>{/each}
      </div>
    </div>
  {/if}
  <p class="nota text-muted-foreground text-chico">{tr("Written by an AI agent. It can be wrong, or be misled by a log: decide by the change above.", "Lo escribió un agente de IA. Puede equivocarse, o un log lo puede haber engañado: decidí por el cambio de arriba.")}</p>
{/snippet}
{@render seccion(tr("What the agent says", "Qué dice el agente"), dicho)}

{#if p.state === "pending"}
  <div class="grid gap-2">
    <Label for="motivo-{p.id}">{tr("If you reject it, why (optional)", "Si la rechazás, por qué (opcional)")}</Label>
    <Input id="motivo-{p.id}" bind:value={motivo} maxlength={500} autocomplete="off" disabled={ocupado} placeholder={tr("The agent reads it before proposing again", "El agente lo lee antes de volver a proponer")} />
  </div>
  <div class="flex flex-wrap justify-end gap-2">
    <Button variant="outline" disabled={ocupado} onclick={() => rechazar(motivo)}><X />{tr("Reject", "Rechazar")}</Button>
    <Button disabled={ocupado} onclick={aprobar}><Check />{tr("Approve and apply", "Aprobar y aplicar")}</Button>
  </div>
{/if}
