<!-- Exportar: lo configurado desde la interfaz como YAML para maestro.yaml. -->
<script>
  import PageHead from "../lib/PageHead.svelte";
  let { data } = $props();
</script>

<PageHead title="Exportar a maestro.yaml" back="/" actions={download} />
{#snippet download()}<a class="btn filled collapse" href="/export.yaml" download title="Bajar" aria-label="Bajar"><i>download</i><span>Bajar</span></a>{/snippet}
<p class="page-lead">Lo configurado desde la interfaz (grupos, nombres, ocultos, stacks y servicios externos) como secciones de <code>maestro.yaml</code>, para versionarlo y rearmar el hub sin perderlo.</p>
<pre class="export-yaml small-round surface-container-low">{data?.Export ?? ""}</pre>
