<!--
  Una propuesta de un agente de IA (/proposals/<id>): se lee, se aprueba o se
  rechaza, y se ve cómo se aplica. Mientras corre se refresca cada 2
  segundos; esperando, cada 15.
-->
<script lang="ts">
  import { tr } from "$lib/i18n.ts";
  import { onMount } from "svelte";
  import type { PageData, ProposalDetail } from "$lib/api.gen.ts";
  import { getPage, post } from "$lib/api.ts";
  import { cargar } from "$lib/cargar.svelte.ts";
  import { Button } from "$lib/components/ui/button/index.ts";
  import * as Empty from "$lib/components/ui/empty/index.ts";
  import PropuestaCuerpo from "$lib/components/PropuestaCuerpo.svelte";
  import Marco from "./Marco.svelte";
  import Aviso from "./Aviso.svelte";

  let { demo = false }: { demo?: boolean } = $props();
  type Datos = Pick<PageData, "proposal">;
  const url = location.pathname;
  const pagina = cargar<Datos>(url);

  let p = $state<ProposalDetail | null>(null);
  let error = $state("");
  let ocupado = $state(false);
  $effect(() => {
    if (pagina.data) p = pagina.data.proposal;
  });

  async function refrescar() {
    try {
      const { data } = await getPage<Datos>(url + "?shell=1");
      if (data.proposal) p = data.proposal;
    } catch {
      // Un refresco que falla deja lo que había.
    }
  }
  async function hacer(accion: string, campos: Record<string, string> = {}) {
    ocupado = true;
    error = await post(url + "/" + accion, campos);
    await refrescar();
    ocupado = false;
  }
  onMount(() => {
    let n = 0;
    const t = setInterval(() => {
      n++;
      const pidiendo = p?.ask.helper.state === "queued" || p?.ask.helper.state === "working";
      if (document.hidden || ocupado || !(p?.open || pidiendo)) return;
      if ((p?.open && p.state !== "pending") || n % 8 === 0) refrescar();
    }, 2000);
    return () => clearInterval(t);
  });
</script>

{#snippet acciones()}
  {#if p?.serviceHref}<Button size="sm" variant="outline" href={p.serviceHref}>{tr("See the service", "Ver el servicio")}</Button>{/if}
{/snippet}

<Marco titulo={p ? p.project + tr(": proposed fix", ": arreglo propuesto") : tr("Proposal", "Propuesta")} activo={tr("Services", "Servicios")} sub={p?.kind ?? ""} {acciones} {demo}>
  <Aviso texto={error || pagina.error} />
  {#if p}
    <PropuestaCuerpo {p} ocupado={ocupado || demo} aprobar={() => hacer("approve")} rechazar={(motivo) => hacer("reject", { reason: motivo })} revertir={() => hacer("revert")} enviado={refrescar} />
  {:else if pagina.data}
    <Empty.Root class="border">
      <Empty.Header>
        <Empty.Title>{tr("That proposal does not exist", "Esa propuesta no existe")}</Empty.Title>
        <Empty.Description>{tr("Finished ones are deleted after 90 days.", "Las terminadas se borran a los 90 días.")}</Empty.Description>
      </Empty.Header>
      <Button href="/proposals">{tr("See all", "Ver todas")}</Button>
    </Empty.Root>
  {/if}
</Marco>
