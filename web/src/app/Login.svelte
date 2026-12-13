<!--
  Entrar, o crear el primer usuario si todavía no hay ninguno. Es un
  formulario común (POST a /login o /setup): el hub responde con la
  portada o con esta misma página y el error. Los datos llegan en los
  atributos data-* del shell (templates/login.html).
-->
<script lang="ts">
  import { tr } from "$lib/i18n.ts";
  import Activity from "@lucide/svelte/icons/activity";
  import CircleAlert from "@lucide/svelte/icons/circle-alert";
  import LogIn from "@lucide/svelte/icons/log-in";
  import UserPlus from "@lucide/svelte/icons/user-plus";
  import { Button } from "$lib/components/ui/button/index.ts";
  import { Input } from "$lib/components/ui/input/index.ts";
  import { Label } from "$lib/components/ui/label/index.ts";

  let { setup, error, usuario }: { setup: boolean; error: string; usuario: string } = $props();
  $effect(() => {
    document.title = (setup ? tr("Create user", "Crear usuario") : tr("Sign in", "Entrar")) + " · Maestro";
  });
</script>

<main class="flex min-h-dvh items-center justify-center p-4">
  <div class="flex w-full max-w-angosto flex-col gap-6">
    <span class="flex items-center gap-2 text-titulo font-fuerte"><Activity class="size-4" />Maestro</span>
    <div class="bg-card ring-border flex flex-col gap-4 rounded-caja p-6 ring-1">
      {#if setup}<p class="nota text-muted-foreground">{tr("There are no users yet. Create yours: it is the panel account, and this screen disappears as soon as it exists.", "Todavía no hay usuarios. Creá el tuyo: es la cuenta del panel, y esta pantalla desaparece apenas exista.")}</p>{/if}
      {#if error}
        <div class="ring-mal flex items-start gap-3 rounded-caja p-3 ring-1" role="alert"><CircleAlert class="text-mal size-4 shrink-0" />{error}</div>
      {/if}
      <form method="post" action={setup ? "/setup" : "/login"} class="flex flex-col gap-4">
        <div class="grid gap-2">
          <Label for="username">{tr("Username", "Usuario")}</Label>
          <!-- svelte-ignore a11y_autofocus -->
          <Input id="username" name="username" autocomplete="username" required autofocus maxlength={setup ? 64 : undefined} value={usuario} />
        </div>
        <div class="grid gap-2">
          <Label for="password">{tr("Password", "Contraseña")}</Label>
          <Input id="password" name="password" type="password" autocomplete={setup ? "new-password" : "current-password"} required minlength={setup ? 12 : undefined} />
          {#if setup}<span class="text-muted-foreground text-chico">{tr("12 characters or more", "12 caracteres o más")}</span>{/if}
        </div>
        {#if setup}
          <div class="grid gap-2">
            <Label for="password2">{tr("Repeat it", "Repetila")}</Label>
            <Input id="password2" name="password2" type="password" autocomplete="new-password" required minlength={12} />
          </div>
          <Button type="submit"><UserPlus />{tr("Create and sign in", "Crear y entrar")}</Button>
        {:else}
          <Button type="submit"><LogIn />{tr("Sign in", "Entrar")}</Button>
        {/if}
      </form>
    </div>
  </div>
</main>
