<!--
  Muestrario (/muestrario): cada pieza de cada
  familia con datos inventados y los componentes reales, en claro y
  oscuro. Es donde se aprueba la estética de una vez (PLAN.md, "Coherencia
  visual"); si algo se sale de su familia, se ve acá.
-->
<script lang="ts">
  import type { Snippet } from "svelte";
  import EllipsisVertical from "@lucide/svelte/icons/ellipsis-vertical";
  import RotateCw from "@lucide/svelte/icons/rotate-cw";
  import ScrollText from "@lucide/svelte/icons/scroll-text";
  import Search from "@lucide/svelte/icons/search";
  import Inbox from "@lucide/svelte/icons/inbox";
  import ExternalLink from "@lucide/svelte/icons/external-link";
  import { Badge } from "$lib/components/ui/badge/index.ts";
  import { Button } from "$lib/components/ui/button/index.ts";
  import * as Card from "$lib/components/ui/card/index.ts";
  import { Checkbox } from "$lib/components/ui/checkbox/index.ts";
  import * as Dialog from "$lib/components/ui/dialog/index.ts";
  import * as DropdownMenu from "$lib/components/ui/dropdown-menu/index.ts";
  import * as Empty from "$lib/components/ui/empty/index.ts";
  import { Input } from "$lib/components/ui/input/index.ts";
  import * as InputGroup from "$lib/components/ui/input-group/index.ts";
  import * as Item from "$lib/components/ui/item/index.ts";
  import { Label } from "$lib/components/ui/label/index.ts";
  import { Progress } from "$lib/components/ui/progress/index.ts";
  import { Separator } from "$lib/components/ui/separator/index.ts";
  import * as Sheet from "$lib/components/ui/sheet/index.ts";
  import { Switch } from "$lib/components/ui/switch/index.ts";
  import * as Table from "$lib/components/ui/table/index.ts";
  import * as Tabs from "$lib/components/ui/tabs/index.ts";
  import { Textarea } from "$lib/components/ui/textarea/index.ts";
import type { ApiCard, ApiPortada, HwCard } from "$lib/api.gen.ts";
import type { ProposalDetail } from "$lib/api.gen.ts";
import CabezaHost from "./CabezaHost.svelte";
import TarjetaHw from "./TarjetaHw.svelte";
import Paleta from "./Paleta.svelte";
  import * as ToggleGroup from "$lib/components/ui/toggle-group/index.ts";
  import * as Tooltip from "$lib/components/ui/tooltip/index.ts";
  import Estado from "$lib/components/Estado.svelte";
  import FilaPropuesta from "$lib/components/FilaPropuesta.svelte";
  import Horas from "$lib/components/Horas.svelte";
  import Marca from "$lib/components/Marca.svelte";
  import MarcaPropuesta from "$lib/components/MarcaPropuesta.svelte";
  import PropuestaCuerpo from "$lib/components/PropuestaCuerpo.svelte";
  import ServiciosStack from "$lib/components/ServiciosStack.svelte";
  import Sigla from "$lib/components/Sigla.svelte";
  import { simbolos, delHub } from "$lib/simbolos.ts";
  import { cn } from "$lib/utils.ts";

  // demo llega como a todas las páginas; el muestrario es igual en los dos.
  let {}: { demo?: boolean } = $props();

  // Tema: el del sistema, o claro u oscuro a mano para comparar.
  let tema = $state("sistema");
  $effect(() => {
    const oscuro = tema === "oscuro" || (tema === "sistema" && matchMedia("(prefers-color-scheme: dark)").matches);
    document.documentElement.classList.toggle("dark", oscuro);
  });

  const estados = ["up", "degraded", "down", "stopped", ""];
  const arriba = Array<number>(24).fill(1);
  const conProblemas = arriba.map((v, i) => (i >= 18 ? [0.5, 0, 1, 0, 0, 0][i - 18] : v));
  const servicios = [
    { nombre: "Immich", desc: "Fotos", estado: "up", host: "debian-vm", cpu: "12,4 %", ram: "2,1 GB", horas: arriba },
    { nombre: "AIOStreams", desc: "check HTTP lento: 2,8 s", estado: "degraded", host: "debian-vm", cpu: "3,1 %", ram: "0,3 GB", horas: arriba.map((v, i) => (i >= 20 ? 0.5 : v)) },
    { nombre: "Frigate", desc: "exit 137, reinició 3 veces", estado: "down", host: "debian-vm", cpu: "—", ram: "—", horas: conProblemas },
    { nombre: "JDownloader", desc: "bajado a mano", estado: "stopped", host: "debian-vm", cpu: "—", ram: "—", horas: Array<number>(24).fill(-1) },
  ];
  const tipos = [
    ["pagina", "text-pagina", "Título de página"],
    ["titulo", "text-titulo", "Título de una caja"],
    ["cuerpo", "text-cuerpo", "Texto de siempre: nombres, datos, valores"],
    ["chico", "text-chico", "Segundas líneas, horas, unidades"],
    ["rotulo", "text-rotulo uppercase tracking-rotulo", "Rótulo de botones y columnas"],
    ["cifra", "text-cifra font-fuerte", "42 %"],
  ];
  const colores = [
    ["background", "bg-background"],
    ["card", "bg-card"],
    ["muted", "bg-muted"],
    ["primary", "bg-primary"],
    ["border", "bg-border"],
    ["input", "bg-input"],
    ["bien", "bg-bien"],
    ["aviso", "bg-aviso"],
    ["mal", "bg-mal"],
    ["quieto", "bg-quieto"],
    ["serie-1", "bg-serie-1"],
    ["serie-2", "bg-serie-2"],
    ["serie-3", "bg-serie-3"],
    ["serie-4", "bg-serie-4"],
    ["serie-5", "bg-serie-5"],
    ["serie-6", "bg-serie-6"],
    ["serie-7", "bg-serie-7"],
    ["serie-8", "bg-serie-8"],
  ];
  // La paleta con los servicios de arriba; elegir uno no sale del
  // muestrario.
  let paleta = $state(false);
  const portadaPaleta = {
    groups: [
      {
        name: "Archivos",
        cards: [
          { name: "Immich", host: "debian-vm", group: "Archivos", href: "", stackHref: "#", metricsHref: "#", members: ["immich-server", "database", "redis"].map((name, i) => ({ name, href: "#", state: i === 2 ? "degraded" : "up" })) },
          ...servicios.slice(1).map((s) => ({ name: s.nombre, host: s.host, group: "Media", href: "#", stackHref: "#", metricsHref: "#", members: [], state: s.estado })),
        ],
      },
    ],
  } as unknown as ApiPortada;
  // Las tarjetas de almacenamiento de Hardware, con datos inventados.
  const tarjeta = (c: Partial<HwCard>) => ({ id: "", hidden: false, icon: "", logo: null, title: "", aside: "", value: "", unit: "", hasBar: true, pct: 0, warn: false, sub: "", state: "", stateLabel: "", stateTitle: "", href: "", key: "", iconSet: "", ...c }) as HwCard;
  const almacenamiento = [
    tarjeta({ title: "/", value: "58", unit: "%", pct: 58, sub: "50 GB de 91 GB · virtual · /dev/sda1 · ext4" }),
    tarjeta({ title: "local-lvm", aside: "130 GB", value: "75", unit: "%", pct: 75, sub: "97 GB usados · 104 GB asignados" }),
    tarjeta({ title: "/dev/sda", aside: "224 GB", value: "34", unit: "°C", pct: 34, state: "up", stateLabel: "Sano", sub: "ADATA SU650NS38 · 2 años encendido" }),
    tarjeta({ title: "/dev/sdb", aside: "932 GB", value: "31", unit: "°C", pct: 31, state: "up", stateLabel: "Sano", sub: "entero a Debian-Server · ST1000DM010 · sin sectores malos" }),
  ];
  // Una propuesta de un agente esperando y otra que no arregló el servicio.
  const sinPedido = { text: "", ref: "", also: [], helper: { online: false, state: "", answer: "" } };
  const propuesta: ProposalDetail = {
    id: 12, href: "#", service: "Immich", stack: "debian-vm · immich", host: "debian-vm", project: "immich", services: ["database"], kind: "cambio en el compose", state: "pending", label: "Espera aprobación", level: "degraded", open: true,
    created: "2026-12-20T18:42:00Z", changed: "2026-12-20T18:42:00Z", detail: "", serviceHref: "#", stackHref: "#",
    reason: "La etiqueta de la imagen de la base no existe en el registro, así que el contenedor no se crea. La versión publicada es la 16.",
    evidence: "database: manifest for postgres:166 not found: manifest unknown\nEl registro publica postgres:16",
    unverified: ["El registro publica postgres:16"],
    diff: "@@ -12,5 +12,5 @@\n   database:\n-    image: postgres:166\n+    image: postgres:16\n     environment:\n       POSTGRES_PASSWORD: [censurado]",
    command: "docker compose up -d", risks: [{ text: "database: Imagen distinta", value: "postgres:16" }], warnings: [], run: "", output: "", commit: "", expires: "2026-12-23T18:42:00Z", canRevert: false, ask: sinPedido,
  };
  const sinRecuperar: ProposalDetail = {
    ...propuesta, id: 11, state: "unrecovered", label: "El servicio no se recuperó", level: "down", open: false, expires: "", commit: "abc1234", canRevert: true,
    ask: { text: "Usá el MCP de Maestro para arreglar immich/database (host debian-vm).", ref: "", also: [], helper: { online: true, state: "done", answer: "El log muestra que el disco está lleno. No es algo que se arregle en el compose: hay que liberar espacio en /var." } },
    detail: "immich/database: database: reiniciando (exit 1)", output: "Container immich-database Recreated\nContainer immich-database Started",
  };
  const nada = () => {};
  // Un stack con de todo, como se ve al desplegarlo.
  const stack = {
    key: "stack:muestra", members: [
      ["broker", "up", ""], ["camara", "stopped", "camara apagado"], ["webserver", "down", "check http falla: timeout (10s)"], ["redis", "degraded", "redis reiniciado (exit 137)"],
    ].map(([name, state, reason]) => ({ key: name, name, state, reason, href: "" })),
  } as unknown as ApiCard;
  let rango = $state("24h");
  let avisar = $state(true);
</script>

{#snippet familia(titulo: string, contenido: Snippet, nota?: string)}
  <section class="flex flex-col gap-3">
    <h2 class="text-muted-foreground text-rotulo uppercase tracking-rotulo">{titulo}</h2>
    {#if nota}<p class="nota text-muted-foreground text-chico">{nota}</p>{/if}
    {@render contenido()}
  </section>
{/snippet}

{#snippet escala()}
  <div class="flex flex-col gap-2">
    {#each tipos as [nombre, clase, ejemplo] (nombre)}
      <div class="flex items-baseline gap-4">
        <span class="text-muted-foreground w-16 shrink-0 text-chico">{nombre}</span><span class={clase}>{ejemplo}</span>
      </div>
    {/each}
  </div>
  <div class="flex flex-wrap gap-3">
    {#each colores as [nombre, clase] (nombre)}
      <div class="flex flex-col items-center gap-1">
        <span class={["ring-border size-10 rounded-caja ring-1", clase]}></span><span class="text-muted-foreground text-chico">{nombre}</span>
      </div>
    {/each}
  </div>
{/snippet}

{#snippet cabezas()}
  <CabezaHost nombre="pc" hostname="cachyos-x8664" datos={["AMD Ryzen 5 7600 6-Core Processor", "2 × 16 GB Patriot DDR5-6000 · 2 de 4 ranuras", "encendido hace 6 horas"]} />
  <CabezaHost nombre="vm" hostname="debian-server" invitado={{ que: "VM 100", host: "pve" }} datos={["encendido hace 5 días"]} />
  <CabezaHost nombre="taller" datos={["Intel(R) Core(TM) i7-8700 CPU @ 3.20GHz", "2 × 16 GB Kingston DDR4-3200 CL16 a 2666 MT/s + 8 GB Corsair DDR4-2666 · 3 de 4 ranuras", "último dato: 26/12 10:08"]} estado={{ estado: "stopped", texto: "Apagada o sin conexión" }} />
{/snippet}

{#snippet letra()}
  <span>Nombres, datos y controles: Immich · debian-vm · 2,1 GB</span>
  <p class="nota text-muted-foreground">Una ayuda se escribe en oraciones y explica qué pasa o qué conviene hacer.</p>
{/snippet}

{#snippet estado()}
  <div class="flex flex-wrap gap-3">
    {#each estados as e (e)}<Estado estado={e} />{/each}
    <!-- Hardware: una PC de uso diario que no responde. -->
    <Estado estado="stopped" texto="Apagada o sin conexión" />
    <Estado estado="degraded" texto="Prendida, sin agent" />
    <!-- Hardware: el agent responde, pero sus datos no avanzan. -->
    <Estado estado="degraded" texto="Datos viejos" />
  </div>
  <Horas horas={conProblemas} grande />
{/snippet}

{#snippet identidad()}
  <div class="flex items-end gap-3">
    {#each estados as e (e)}<Sigla nombre="Immich" estado={e} />{/each}
    <Sigla nombre="Immich" grande />
    <Sigla nombre="Router" icono="router" />
    <Sigla nombre="Router" icono="router" grande />
  </div>
{/snippet}

{#snippet iconos()}
  <div class="grid grid-cols-2 gap-x-6 gap-y-2 sm:grid-cols-3 lg:grid-cols-4">
    {#each Object.keys(simbolos) as n (n)}
      <div class="flex min-w-0 items-center gap-3">
        <Sigla nombre={n} icono={n} />
        <span class={cn("truncate text-chico", !delHub.includes(n) && "text-muted-foreground")}>{n}</span>
      </div>
    {/each}
  </div>
{/snippet}

{#snippet seleccion()}
  <Tabs.Root value="actividad">
    <Tabs.List>
      <Tabs.Trigger value="actividad">Actividad</Tabs.Trigger>
      <Tabs.Trigger value="metricas">Métricas</Tabs.Trigger>
      <Tabs.Trigger value="compose">Compose</Tabs.Trigger>
    </Tabs.List>
  </Tabs.Root>
  <ToggleGroup.Root type="single" bind:value={rango} size="sm">
    {#each ["1h", "6h", "24h", "7d", "30d"] as r (r)}<ToggleGroup.Item value={r}>{r}</ToggleGroup.Item>{/each}
  </ToggleGroup.Root>
{/snippet}

{#snippet controles()}
  <div class="flex flex-wrap items-center gap-2">
    <Button>Principal</Button>
    <Button variant="outline">Secundario</Button>
    <Button variant="ghost">Suelto</Button>
    <Button variant="destructive">Bajar</Button>
    <Button variant="outline" disabled>Apagado</Button>
    <Button variant="outline" size="icon" aria-label="Reiniciar"><RotateCw /></Button>
    <Button variant="link" href="#abrir">Abrir <ExternalLink /></Button>
  </div>
  <div class="flex flex-wrap items-center gap-2">
    <Button size="sm">Chico</Button>
    <Button size="sm" variant="outline">Chico</Button>
    <Button size="xs" variant="outline">Mínimo</Button>
    <Button size="lg">Grande</Button>
  </div>
  <div class="flex flex-wrap gap-2">
    <Badge>Insignia</Badge>
    <Badge variant="outline">compose · immich</Badge>
    <Badge variant="secondary">3 reinicios</Badge>
    <Badge variant="destructive">unhealthy</Badge>
  </div>
{/snippet}

{#snippet formularios()}
  <div class="max-w-acceso"><Marca /></div>
  <div class="grid max-w-angosto gap-4">
    <div class="grid gap-2"><Label for="m-nombre">Nombre</Label><Input id="m-nombre" placeholder="Immich" /></div>
    <div class="grid gap-2"><Label for="m-link">Link</Label><Input id="m-link" value="https://fotos" aria-invalid="true" /></div>
    <InputGroup.Root>
      <InputGroup.Addon><Search /></InputGroup.Addon>
      <InputGroup.Input placeholder="Buscar servicio" />
    </InputGroup.Root>
    <Textarea placeholder="Descripción" />
    <div class="flex items-center gap-2"><Switch id="m-avisar" bind:checked={avisar} /><Label for="m-avisar">Avisar por Telegram</Label></div>
    <div class="flex items-center gap-2"><Checkbox id="m-falla" checked /><Label for="m-falla">Solo lo que falla</Label></div>
  </div>
{/snippet}

{#snippet cajas()}
  <div class="medido">
    <div class="balanceado cols-2">
      <Card.Root>
        <Card.Header>
          <Card.Title>CPU</Card.Title>
          <Card.Description>debian-vm · 8 núcleos</Card.Description>
          <Card.Action><Button variant="ghost" size="icon-sm" aria-label="Más"><EllipsisVertical /></Button></Card.Action>
        </Card.Header>
        <Card.Content>
          <span class="text-cifra font-fuerte">42 %</span>
          <Progress value={42} />
        </Card.Content>
      </Card.Root>
      <Card.Root size="sm">
        <Card.Header><Card.Title>Disco /mnt/archivos</Card.Title><Card.Description>1,2 de 3,6 TB</Card.Description></Card.Header>
        <Card.Content><Progress value={33} /></Card.Content>
      </Card.Root>
    </div>
  </div>
{/snippet}

{#snippet discos()}
  <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
    {#each almacenamiento as c (c.title)}<TarjetaHw {c} />{/each}
  </div>
{/snippet}

{#snippet filas()}
  <Table.Root>
    <Table.Header>
      <Table.Row>
        <Table.Head>Servicio</Table.Head>
        <Table.Head>Estado</Table.Head>
        <Table.Head>Host</Table.Head>
        <Table.Head>CPU</Table.Head>
        <Table.Head>RAM</Table.Head>
        <Table.Head>Últimas 24h</Table.Head>
      </Table.Row>
    </Table.Header>
    <Table.Body>
      {#each servicios as s (s.nombre)}
        <Table.Row>
          <Table.Cell>
            <div class="flex items-center gap-3">
              <Sigla nombre={s.nombre} />
              <div class="flex flex-col"><span>{s.nombre}</span><span class="text-muted-foreground text-chico">{s.desc}</span></div>
            </div>
          </Table.Cell>
          <Table.Cell><Estado estado={s.estado} /></Table.Cell>
          <Table.Cell class="text-muted-foreground">{s.host}</Table.Cell>
          <Table.Cell>{s.cpu}</Table.Cell>
          <Table.Cell>{s.ram}</Table.Cell>
          <Table.Cell><Horas horas={s.horas} /></Table.Cell>
        </Table.Row>
      {/each}
    </Table.Body>
  </Table.Root>
  <Item.Group class="max-w-angosto">
    {#each servicios.slice(0, 2) as s (s.nombre)}
      <Item.Root variant="outline">
        <Item.Media><Sigla nombre={s.nombre} estado={s.estado} /></Item.Media>
        <Item.Content><Item.Title>{s.nombre}</Item.Title><Item.Description>{s.desc}</Item.Description></Item.Content>
        <Item.Actions><Button variant="outline" size="sm">Abrir</Button></Item.Actions>
      </Item.Root>
    {/each}
  </Item.Group>
{/snippet}

{#snippet serviciosDeStack()}
  <div class="ring-border max-w-angosto rounded-caja ring-1"><ServiciosStack card={stack} act={nada} /></div>
{/snippet}

{#snippet flotantes()}
  <div class="flex flex-wrap items-center gap-2">
    <DropdownMenu.Root>
      <DropdownMenu.Trigger>
        {#snippet child({ props })}<Button {...props} variant="outline">Menú</Button>{/snippet}
      </DropdownMenu.Trigger>
      <DropdownMenu.Content align="start">
        <DropdownMenu.Label>Immich</DropdownMenu.Label>
        <DropdownMenu.Item><RotateCw />Reiniciar</DropdownMenu.Item>
        <DropdownMenu.Item><ScrollText />Ver logs</DropdownMenu.Item>
        <DropdownMenu.Item disabled>Cambiar nombre</DropdownMenu.Item>
        <DropdownMenu.Separator />
        <DropdownMenu.Item variant="destructive">Ocultar</DropdownMenu.Item>
      </DropdownMenu.Content>
    </DropdownMenu.Root>
    <Dialog.Root>
      <Dialog.Trigger>
        {#snippet child({ props })}<Button {...props} variant="outline">Diálogo</Button>{/snippet}
      </Dialog.Trigger>
      <Dialog.Content>
        <Dialog.Header>
          <Dialog.Title>Bajar el stack</Dialog.Title>
          <Dialog.Description>Se detienen los cinco contenedores de immich. Los datos quedan; se levanta de nuevo con Up.</Dialog.Description>
        </Dialog.Header>
        <Dialog.Footer>
          <Dialog.Close>{#snippet child({ props })}<Button {...props} variant="outline">Cancelar</Button>{/snippet}</Dialog.Close>
          <Button variant="destructive">Bajar</Button>
        </Dialog.Footer>
      </Dialog.Content>
    </Dialog.Root>
    <Button variant="outline" onclick={() => (paleta = true)}>Paleta (Ctrl+K)</Button>
    <Paleta bind:abierta={paleta} datos={portadaPaleta} demo verAvisos={() => {}} />
    <Sheet.Root>
      <Sheet.Trigger>
        {#snippet child({ props })}<Button {...props} variant="outline">Hoja</Button>{/snippet}
      </Sheet.Trigger>
      <Sheet.Content>
        <Sheet.Header>
          <Sheet.Title>Immich</Sheet.Title>
          <Sheet.Description>Cinco servicios en debian-vm.</Sheet.Description>
        </Sheet.Header>
      </Sheet.Content>
    </Sheet.Root>
    <Tooltip.Provider>
      <Tooltip.Root>
        <Tooltip.Trigger>
          {#snippet child({ props })}<Button {...props} variant="ghost">Ayuda</Button>{/snippet}
        </Tooltip.Trigger>
        <Tooltip.Content>Último check hace 12 s</Tooltip.Content>
      </Tooltip.Root>
    </Tooltip.Provider>
  </div>
{/snippet}

{#snippet propuestas()}
  <div class="flex flex-wrap gap-2"><MarcaPropuesta fila={propuesta} /><MarcaPropuesta fila={{ ...propuesta, state: "verifying", label: "Comprobando el servicio", level: "unknown" }} /><MarcaPropuesta fila={sinRecuperar} /></div>
  <Item.Group class="gap-2"><FilaPropuesta fila={propuesta} /><FilaPropuesta fila={sinRecuperar} /></Item.Group>
  {#each [{ titulo: "Esperando", p: propuesta }, { titulo: "Aplicada, sin recuperar", p: sinRecuperar }] as { titulo, p } (p.id)}
    <div class="flex flex-col gap-2 pt-4">
      <h3 class="text-titulo font-medio">{titulo}</h3>
      <PropuestaCuerpo {p} aprobar={nada} rechazar={nada} revertir={nada} />
    </div>
  {/each}
{/snippet}

{#snippet vacio()}
  <Empty.Root class="border">
    <Empty.Header>
      <Empty.Media variant="icon"><Inbox /></Empty.Media>
      <Empty.Title>Nada oculto</Empty.Title>
      <Empty.Description>Lo que ocultes desde el menú de una tarjeta aparece acá, y desde acá se vuelve a mostrar.</Empty.Description>
    </Empty.Header>
  </Empty.Root>
{/snippet}

<main class="mx-auto flex w-full max-w-pagina flex-col gap-8 p-4 md:p-8">
  <header class="flex flex-wrap items-center justify-between gap-4">
    <h1 class="text-pagina font-fuerte">Muestrario</h1>
    <ToggleGroup.Root type="single" bind:value={tema} size="sm">
      <ToggleGroup.Item value="sistema">Sistema</ToggleGroup.Item>
      <ToggleGroup.Item value="claro">Claro</ToggleGroup.Item>
      <ToggleGroup.Item value="oscuro">Oscuro</ToggleGroup.Item>
    </ToggleGroup.Root>
  </header>
  {@render familia("Escala", escala, "Tipos por rol y colores por rol. El color queda para los estados; lo demás es blanco, negro y grises.")}
  <Separator />
  {@render familia("Letra", letra, "JetBrains Mono para lo que nombra, mide o se toca; Inter para las oraciones que explican.")}
  {@render familia("Estado", estado)}
  {@render familia("Identidad", identidad)}
  {@render familia("Íconos sin logo", iconos, "Los nombres de Material Symbols que entiende la interfaz, con su ícono de Lucide. En blanco, los que pone el hub; en gris, los comunes que se pueden declarar. Un nombre que no está deja las iniciales.")}
  {@render familia("Selección", seleccion, "Navegación y pestañas, invertidas. Rangos y opciones de un grupo, con la letra encendida y subrayada.")}
  {@render familia("Controles", controles)}
  {@render familia("Formularios", formularios)}
  {@render familia("Cajas", cajas)}
  {@render familia("Almacenamiento", discos, "Tarjetas de Hardware: sistema de archivos, espacio común del SSD y discos físicos.")}
  {@render familia("Cabecera de un host", cabezas, "Qué máquina es, en Hardware. El ícono queda fijo arriba aunque cambie la cantidad de líneas. Una VM o LXC dice en qué host corre, con enlace; en el último, dos módulos corren por debajo de lo que admiten.")}
  {@render familia("Filas", filas)}
  {@render familia("Servicios de un stack", serviciosDeStack, "Lo que se ve al desplegar un stack en la portada y en su hoja: primero lo que anda mal.")}
  {@render familia("Flotantes", flotantes)}
  {@render familia("Propuestas", propuestas, "Un arreglo que propone un agente de IA: la marca en la portada, en una lista, esperando y después de aplicado.")}
  {@render familia("Vacío", vacio)}
</main>
