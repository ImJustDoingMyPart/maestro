<!--
  El diálogo que pide la contraseña de nuevo antes de editar o ejecutar un
  stack (lib/confirmar.ts dice cuándo). Hay uno solo, montado en App.svelte.
-->
<script lang="ts">
  import { onMount } from "svelte";
  import { tr } from "$lib/i18n.ts";
  import { submit } from "$lib/api.ts";
  import { alPedirClave } from "$lib/confirmar.ts";
  import { Button } from "$lib/components/ui/button/index.ts";
  import * as Dialog from "$lib/components/ui/dialog/index.ts";
  import { Input } from "$lib/components/ui/input/index.ts";
  import { Label } from "$lib/components/ui/label/index.ts";

  let abierto = $state(false);
  let enviando = $state(false);
  let error = $state("");
  // Quienes esperan la respuesta: dos pedidos a la vez comparten el diálogo.
  let esperan: ((ok: boolean) => void)[] = [];

  function cerrar(ok: boolean) {
    abierto = false;
    for (const f of esperan.splice(0)) f(ok);
  }
  onMount(() => {
    const soltar = alPedirClave(
      () =>
        new Promise((resolve) => {
          esperan.push(resolve);
          error = "";
          abierto = true;
        }),
    );
    return () => {
      soltar();
      cerrar(false);
    };
  });

  async function enviar(e: SubmitEvent) {
    e.preventDefault();
    const form = e.currentTarget as HTMLFormElement;
    enviando = true;
    const r = await submit("/confirm", { password: new FormData(form).get("password") as string });
    enviando = false;
    if (r.ok) return cerrar(true);
    error = r.error ?? "";
    form.reset();
  }
</script>

<Dialog.Root open={abierto} onOpenChange={(o) => !o && cerrar(false)}>
  <Dialog.Content>
    <form class="grid gap-4" onsubmit={enviar}>
      <Dialog.Header>
        <Dialog.Title>{tr("Confirm your password", "Confirmá tu contraseña")}</Dialog.Title>
        <Dialog.Description>{tr("Editing or running a stack asks for it if you have not typed it in the last 15 minutes.", "Editar o ejecutar un stack la pide si no la escribiste en los últimos 15 minutos.")}</Dialog.Description>
      </Dialog.Header>
      <div class="grid gap-2">
        <Label for="d-clave">{tr("Password", "Contraseña")}</Label>
        <Input id="d-clave" name="password" type="password" autocomplete="current-password" required />
      </div>
      {#if error}<p class="text-mal text-chico" role="alert">{error}</p>{/if}
      <Dialog.Footer>
        <Button variant="outline" onclick={() => cerrar(false)}>{tr("Cancel", "Cancelar")}</Button>
        <Button type="submit" disabled={enviando}>{tr("Confirm", "Confirmar")}</Button>
      </Dialog.Footer>
    </form>
  </Dialog.Content>
</Dialog.Root>
