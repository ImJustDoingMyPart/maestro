<!--
  Un diff para leer: verde lo que entra, rojo lo que sale. Las líneas largas
  bajan de renglón, porque algo que hay que aprobar no puede quedar fuera de
  la pantalla. El de la pestaña Compose lo arma compose.ts.
-->
<script lang="ts">
  import { cn } from "$lib/utils.ts";

  let { texto }: { texto: string } = $props();
  const lineas = $derived(texto.replace(/\n$/, "").split("\n").filter((l) => !/^(diff --git|index |--- |\+\+\+ |new file mode)/.test(l)));
  const color = (l: string) => (l.startsWith("+") ? "text-bien" : l.startsWith("-") ? "text-mal" : /^[@\\]/.test(l) ? "text-muted-foreground" : "");
</script>

<pre class="bg-muted rounded-caja p-3 text-chico break-words whitespace-pre-wrap">{#each lineas as l, i (i)}<span class={cn("block", color(l))}>{l || " "}</span>{/each}</pre>
