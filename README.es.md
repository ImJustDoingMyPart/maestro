# ![Maestro](docs/banner.svg)

[English](README.md) · **Español**

Panel único para un servidor chico administrado por una persona. La portada muestra el estado de cada servicio, descubierto solo desde Docker (más los que se declaran a mano), y cada uno tiene sus logs en vivo, sus métricas y su `compose.yml` para editar y volver a levantar. Si Immich deja de responder, llega un aviso a Telegram y la página del servicio tiene un informe en Markdown, con los secretos censurados, para pegarlo en un agente de IA.

Es un solo binario de Go con dos modos:

- `maestro serve`: el **hub**. Web, login y base SQLite. No toca el socket de Docker: le pide los datos a los agents.
- `maestro agent`: uno por **host**. Lee Docker (si hay), `/proc`, `/sys` y systemd, edita y levanta los stacks de compose, y responde solo al hub, con un token.

Cada host con agent muestra además su hardware (CPU, RAM, red, discos, temperaturas y SMART) con historial, y las unidades y timers de systemd y las LXC y VMs de Proxmox llegan a la bandeja de Descubiertos. La interfaz está en inglés y en castellano (ver "Idioma").

## Capturas y video

Tocando una imagen se abre el recorrido. Los dominios y las IPs están reemplazados por valores de ejemplo.

| Escritorio | Celular |
|---|---|
| [![Escritorio](docs/media/maestro-desktop.jpg)](https://cdn.jsdelivr.net/gh/ImJustDoingMyPart/maestro@22f3f9f/docs/media/maestro-desktop.mp4) | [![Celular](docs/media/maestro-phone.jpg)](https://cdn.jsdelivr.net/gh/ImJustDoingMyPart/maestro@22f3f9f/docs/media/maestro-phone.mp4) |

## Desarrollo

Requiere Go 1.27. Node hace falta solo para regenerar la interfaz (`go generate ./web`); `go build` no lo usa.

```sh
go vet ./... && go test -race ./...
go build -o maestro ./cmd/maestro
```

### Interfaz

La interfaz es una aplicación de [Svelte](https://svelte.dev/) 5 en `web/src/app/`, más los módulos de `web/src/` que usa (el visor de logs, el editor de Compose con [CodeMirror 6](https://codemirror.net/), los gráficos con [uPlot](https://github.com/leeoniya/uPlot)). La arma [Vite](https://vite.dev/) (`web/vite.config.ts`) y la salida va a `web/static/gen/app/`, que se commitea: `go build` alcanza y Node solo hace falta para tocar la interfaz. Después de tocar `web/src/`:

```sh
go generate ./web    # npm ci && npm run build
```

Sale en módulos ES con code splitting: `main.js` es la aplicación y el editor y los gráficos son chunks aparte que el navegador baja solo al entrar a Compose o a un gráfico.

Cada página de la aplicación está en la misma URL de dos formas: sin más, el shell (`web/templates/app.html`, que monta la aplicación); con `Accept: application/json`, los datos de la página. Al tocar un link propio la aplicación cambia la URL con `pushState`, pide esos datos y dibuja la página nueva, sin recargar. Solo el login es una página aparte.

Para desarrollar la interfaz, con un hub corriendo en local con `--dev` (la cookie de sesión sin `Secure`, porque Vite sirve por HTTP), `npm run dev` en `web/` levanta Vite en `http://127.0.0.1:5173`: cambia en vivo el componente que se edita sin perder lo que hay en pantalla y le pasa al hub todo lo demás (páginas, eventos, login, API). El hub se elige con `MAESTRO_HUB` (por defecto `http://127.0.0.1:8090`, el de `maestro serve`).

```sh
cd web && npm run dev
```

Las versiones de los paquetes de npm quedan fijas, con el sha512 de cada uno, en `web/package-lock.json`, y `web/.npmrc` lleva `ignore-scripts=true`: ningún paquete ejecuta código al instalarse.

Dos tests de `web` necesitan Node y los paquetes de npm (sin ellos se saltean): uno falla si el bundle commiteado no sale de `web/src/` tal como está y el otro corre `svelte-check` sobre la interfaz. La lógica pura del visor (niveles, buffer) tiene tests aparte: `node --test web/src/`.

### Portada de prueba

Sin agents ni login, con servicios inventados:

```sh
./maestro serve --demo --listen 127.0.0.1:8090
```

### Agent contra un server remoto

El SDK de Docker para Go no entiende `DOCKER_HOST=ssh://`, así que el socket remoto se trae con un túnel de SSH:

```sh
ssh -nNT -o StreamLocalBindUnlink=yes \
    -L "$XDG_RUNTIME_DIR/maestro-docker.sock:/var/run/docker.sock" <server> &

export DOCKER_HOST="unix://$XDG_RUNTIME_DIR/maestro-docker.sock"
export MAESTRO_AGENT_TOKEN="$(openssl rand -hex 32)"   # mínimo 32 caracteres
./maestro agent --listen 127.0.0.1:9101 --stacks-dir ~/docker
```

Con `--stacks-dir`, la pestaña Compose escribe en esa carpeta y `up`/`down` actúan sobre el Docker de `DOCKER_HOST`: contra el server real, eso es escribir en él. Para probar, mejor un stack de juguete en el Docker local con su propia carpeta.

El usuario remoto tiene que estar en el grupo `docker`. Hablar con el socket de Docker equivale a ser root en ese host.

### Hub

```sh
./maestro passwd --db maestro.db --user <usuario>   # pide la contraseña dos veces
export MAESTRO_TOKEN_VM="$MAESTRO_AGENT_TOKEN"
./maestro serve --dev --config maestro.yaml --db maestro.db
```

`--dev` deja la cookie de sesión sin `Secure` para poder entrar por `http://`. Sin `--dev`, el hub espera estar detrás de un proxy con HTTPS.

## Portada

Tarjetas por grupo. Los grupos van en el orden que se les dio (arrastrando o con `groups:` en el archivo) y después por nombre, sin distinguir mayúsculas, con "Otros" (las tarjetas sin grupo) siempre al final; las tarjetas, en el orden en que se las arrastró y después por nombre. Se refresca cada 15 segundos.

- **Todas las tarjetas tienen la misma forma.** Arriba el logo, el nombre y una segunda línea (el motivo si algo anda mal, si no la descripción); abajo el estado y cuatro botones siempre en el mismo lugar: servicios del stack, Métricas, Compose y Abrir. El que no aplica a esa tarjeta queda apagado en su lugar, así dos tarjetas no se ven distintas por tener distintas cosas. Nombre y segunda línea se cortan con "…" (el texto entero queda al pasar el mouse): el contenido no cambia el tamaño de la tarjeta.
- **Un stack, una tarjeta.** Un proyecto de compose con más de un servicio es una sola tarjeta (Immich, no sus cinco contenedores). Si uno solo de sus servicios tiene link, la tarjeta toma su nombre, grupo, logo y link; si no, el nombre del proyecto y el primer grupo que declare alguno de sus servicios. Su semáforo es el peor de sus servicios, con el motivo de ese servicio o, si fallan varios, cuántos ("3 de 4 servicios caídos"). La flecha despliega los servicios, primero los que fallan, cada uno con su semáforo, su motivo y el link a su página. La portada recuerda qué tarjetas están desplegadas mientras dure la pestaña del navegador. Una tarjeta de un servicio suelto lleva a su página.
- **Sacar del stack.** Un servicio sale de la tarjeta de su stack a una propia con "Sacar del stack" en su menú, con `maestro.separate: "true"` o con `separate: true` en el archivo; "Volver al stack" lo devuelve.
- **Menú de tres puntos** arriba a la derecha de cada tarjeta, y en cada servicio dentro de un stack: **Cambiar nombre**, **Mover a grupo** (uno que no existe se crea; vacío va a Otros; "Grupo original" vuelve al de los labels), **Sacar del stack** o **Volver al stack**, **Editar** (solo los servicios externos creados desde la interfaz) y **Ocultar**. Mientras un menú o un diálogo están abiertos, la portada no se refresca.
- **Ocultar.** Ocultar solo la saca de la portada: el estado se sigue calculando y la página del servicio sigue existiendo. `/hidden` lista lo oculto, con un botón para mostrarlo de nuevo. Es distinto de `maestro.ignore`, que saca al servicio del catálogo.
- **Modo edición** (botón "Editar" arriba): las tarjetas se arrastran dentro de su grupo y de un grupo a otro, y los grupos por su manija; en el celular, manteniendo apretado un momento. Cada grupo tiene botones para cambiarle el nombre (si ya existe uno con el nombre nuevo, los dos quedan en uno) y borrarlo (sus tarjetas pasan a Otros), y abajo están "Nuevo grupo" (aparece vacío al final), "Servicio externo", "Descubiertos", "Ocultos" y "Exportar a maestro.yaml". Mientras dura, la portada no se refresca ni los links navegan.
- **Servicios externos** (`/externals/new`): lo que no se descubre (el router, un sitio web), con un check HTTP o TCP validado igual que en el archivo. El check push queda solo en el archivo: su token es un secreto. Tampoco se aceptan URLs con usuario y contraseña.
- **Descubiertos** (`/discovered`): las unidades y timers de systemd y las LXC y VMs de Proxmox que encuentran los agents no van solos a la portada; "Mostrar" las pasa. Ver "Descubiertos" abajo.
- **Exportar** (`/export`, o `/export.yaml` para bajarlo): lo configurado desde la interfaz como secciones de `maestro.yaml`, para versionarlo y rearmar el hub sin perderlo. No trae hosts ni tokens: la interfaz no guarda secretos. El orden de las tarjetas dentro de cada grupo no se exporta.

Todo lo que se configura desde la interfaz se guarda en la base del hub y pisa a los labels, pero no al archivo: si `maestro.yaml` fija un nombre, un grupo, `separate`, `hidden` o el orden de los grupos, el control correspondiente queda deshabilitado (y el hub responde 409 si se lo pide igual).

### Logos

Cada tarjeta lleva el logo de su aplicación, de [dashboard-icons](https://github.com/homarr-labs/dashboard-icons) (los mismos que usa Homepage, unos 3800) y, para lo que no tiene, de [selfh.st/icons](https://github.com/selfhst/icons) (unos 3000, CC BY 4.0). El navegador nunca le pide nada a un tercero: pide `/icons/…` al hub, que baja cada logo la primera vez (de jsDelivr o, si jsDelivr no lo sirve, de GitHub) y lo guarda en `icons/`, al lado de la base. Los índices de las dos colecciones también quedan ahí y se renuevan una vez por semana; sin Internet, el hub usa lo que ya tiene y las tarjetas sin logo llevan un ícono genérico.

- **Sin configurar nada.** El hub busca el logo por el nombre del servicio, el servicio y el proyecto de compose, la imagen (`ghcr.io/immich-app/immich-server` da `immich`; los que reempaquetan, como `linuxserver` o `jlesage`, no cuentan) y la unidad de systemd (`AdGuardHome.service` da `adguard-home`). Ignora mayúsculas, guiones y palabras de relleno al final (`-server`, `-app`, `-web`) y, como último recurso, prueba con la primera palabra (`restic-backup.timer` da `restic`).
- **Elegido desde la interfaz**: "Cambiar ícono" en el menú de tres puntos de una tarjeta, en Descubiertos y, en el modo edición de Hardware, en cada LXC o VM. Busca en las dos colecciones mientras se escribe; "Automático" vuelve al que se adivina. Gana a los labels, no al archivo.
- **Declarado** con `maestro.icon`, `homepage.icon` o `icon:` en el archivo, en el formato de Homepage: `immich` o `immich.png` (dashboard-icons, y si no está, selfh.st), `sh-aiostreams` (selfh.st), `mdi-dumbbell` ([Material Design Icons](https://pictogrammers.com/library/mdi/)), `si-github` ([Simple Icons](https://simpleicons.org)) o una URL. Un nombre de [Material Symbols](https://fonts.google.com/icons) (`shield`, `router`) se dibuja con su equivalente de [Lucide](https://lucide.dev) si está en la tabla de `web/src/app/lib/simbolos.ts` (unos 80, los comunes en un servidor casero); uno que no está deja las dos primeras letras del nombre.
- Los logos con variante clara y oscura siguen el tema del sistema. Cuál es cuál lo decide el hub midiendo los colores de cada SVG, porque dashboard-icons no nombra siempre igual sus variantes.
- **Centrado óptico**: cada logo trae su propio margen dentro del archivo. El navegador lo dibuja en un canvas, busca dónde están sus píxeles visibles y lo corre y escala para que el dibujo quede centrado y todos ocupen lo mismo; el resultado se guarda por URL (`web/src/app/lib/logos.ts`).

## Página de un servicio

Tocar una tarjeta de la portada lleva a `/services/<id>` (por ejemplo `/services/media-stack/jellyfin`). Muestra de dónde sale el servicio, su host y sus contenedores, y la pestaña Actividad con los logs en vivo. En una unidad de systemd, los logs son su journal (un timer trae también el de su servicio): el agent lo lee con `journalctl`, el del PATH o, en un contenedor, el del host montado en `--hostfs` (el agent necesita el grupo `systemd-journal` del host), y el hub pide las líneas nuevas cada 3 segundos.

### Logs

- Al abrir llegan las últimas 1000 líneas y después las nuevas, por Server-Sent Events (`GET /logs/<id>`). Si el servicio tiene réplicas, sus líneas van intercaladas por hora y cada una dice de qué contenedor es; un selector deja ver una sola.
- Si la conexión se corta, el navegador reconecta solo y el stream sigue desde la última línea recibida, sin repetir ni perder. Cuando el contenedor se detiene, el visor lo avisa y la conexión sigue abierta: llegan los cambios de estado y, cuando el contenedor vuelve a arrancar (el mismo o uno recreado), los logs siguen desde la última línea. Si la lectura se corta por un error, el visor ofrece reintentar.
- Un contenedor que escribe más de 2000 líneas por segundo no ahoga al navegador: las de más se omiten y se avisa cuántas.
- El visor guarda las últimas 10 000 líneas y dibuja solo las que se ven. Detecta el nivel de cada línea (`ERROR`, `level=warn`, `"level":"error"`, `[error]`, los niveles numéricos de pino) para filtrar por avisos o errores, busca sin distinguir mayúsculas y saca los códigos de color ANSI.
- Al subir para leer se pausa el avance automático (mientras tanto guarda hasta 50 000 líneas para que lo que se lee no se borre); el botón del costado vuelve al final. Tocar una línea la muestra entera, con la fecha completa y el JSON indentado.

## Hardware y métricas

El agent toma una muestra cada 15 segundos y el hub guarda cada una (una sola vez, aunque la pida dos) como series de tiempo en su base.

- **Hardware** (`/hardware`): un host por vez, con una pestaña por host (`/hardware?host=pve`). Arriba, la CPU, la RAM, el swap, la carga (sobre la cantidad de hilos) y la temperatura más alta en el momento, cada una con su barra; gráficos de CPU, memoria, red (por interfaz), discos (lectura y escritura por disco entero) y temperaturas de hwmon, con un gráfico por grupo de sensores (procesador, placa de video, memoria, discos y placa madre; hasta ocho líneas cada uno, las más calientes si hay más); el espacio de cada sistema de archivos; el SMART de los discos; en un Proxmox, sus LXC y VMs con su CPU y RAM; y los contenedores que más memoria usan, con link a su servicio.
- **Modo edición de Hardware** (botón "Editar"): los mosaicos y los gráficos se ordenan arrastrando y cualquier mosaico, gráfico o sección (Almacenamiento, LXC y VMs, Contenedores) se oculta con el ojo. Vale por host y se guarda en la base del hub; lo oculto se ve apagado mientras se edita, para poder mostrarlo de nuevo. "Mostrar primero" fija el host de entrada: va primero en las pestañas y es el que se ve al abrir `/hardware`.
- Mosaicos, sistemas de archivos, discos y LXC/VMs son la misma tarjeta: ícono, título y estado arriba (el estado como en la portada), un número grande, una barra (vacía si no aplica) y una línea de detalle. Los mosaicos que quedan solos en su fila van centrados; las tarjetas de almacenamiento y de LXC/VMs y los gráficos que quedan solos ocupan el ancho entero.
- Un gráfico tiene como mucho ocho líneas, una por color de una paleta fija validada para daltonismo (con tonos propios para el tema oscuro). La leyenda muestra el último valor de cada línea y, con el mouse encima, el de ese momento.
- **Métricas** (pestaña de la página de un servicio de Docker, `/metrics/<id>`): CPU, memoria, red y disco de cada contenedor, una línea por réplica. Los números son los de `docker stats`: la CPU en porcentaje de un núcleo (200 % son dos núcleos llenos) y la memoria sin la caché de archivos inactiva.
- Los gráficos son de [uPlot](https://github.com/leeoniya/uPlot); el rango (1 h a 1 año) se elige arriba, vale para toda la página y el navegador lo recuerda. Se refrescan cada minuto. Un hueco en los datos (el agent caído) corta la línea en vez de unir los extremos. `GET /data/metrics?range=24h&key=…` da los datos, con sesión.
- Las muestras se juntan en memoria y se escriben una vez por minuto, en tres resoluciones: 1 minuto (se guarda 26 horas), 10 minutos (15 días) y 1 hora (400 días; 90 para los contenedores, que son muchas más series). Hasta 24 h se dibuja por minuto, 7 días cada 10 minutos y más, por hora; cada punto es el promedio del intervalo (también se guarda el máximo).
- Las interfaces de red que crean Docker y Proxmox para cada contenedor o invitado (`veth`, `tap`, `fwbr`, `docker0`, `br-…`) no se muestran: van y vienen, y su tráfico ya pasa por la interfaz física o el puente principal. Los sistemas de archivos son los de disco (ext4, xfs, btrfs, zfs…), uno por dispositivo. Dos sensores con el mismo chip y nombre (dos módulos de RAM iguales) llevan " (2)".
- **Almacenamiento de Proxmox** (`--proxmox`): los espacios comunes (LVM-thin, ZFS) muestran su tamaño, lo ocupado de verdad y lo asignado a VM y LXC; cada disco físico muestra su capacidad y, si se entregó entero, a qué VM. Dentro de esa VM, un disco que de verdad es virtual queda marcado (la VM se reconoce por su nombre).
- **SMART** (`--smart`, como root): `smartctl -n standby` cada 10 minutos, así un disco en reposo no se despierta para leerlo. Se muestra la autoevaluación, la temperatura, las horas encendido y los sectores reasignados, pendientes e incorregibles (en NVMe, los errores de medio); con sectores malos el disco sale degradado aunque la autoevaluación pase. Una VM no ve el SMART de los discos físicos: lo lee el agent del host de Proxmox.
- **RAM instalada**: va debajo del modelo de la CPU, en la cabecera del host, en una línea con el tamaño, la marca, el tipo, la velocidad, la latencia y las ranuras ocupadas (`2 × 16 GB Kingston DDR4-2666 CL16 · 2 de 4 ranuras`). Un módulo que corre más lento de lo que admite dice además a qué velocidad corre. La placa madre declara estos datos (SMBIOS) y el agent los lee de udev, sin ser root. La latencia es la que figura en el código del módulo (`C16`), y se omite si el código no la trae. Una VM o una LXC de un Proxmox que también está en Maestro muestra en cambio dónde corre (`VM 100 en pve`, con enlace a esa pestaña), porque la CPU y la RAM son del host físico. Se reconoce por el nombre: el que tiene en Proxmox tiene que ser su hostname o su nombre en `maestro.yaml`. Si no coincide, queda el modelo de la CPU.

## Descubiertos

El agent lee por D-Bus (el bus del sistema, que deja leer sin ser root) los servicios y timers de systemd cargados y, con `--proxmox` en un host de Proxmox, las LXC y VMs con `pvesh` cada 30 segundos. Todo va a la bandeja (`/discovered`), por host, con lo que falla primero y un filtro.

- **Estado**: parar no es fallar. Un servicio `active` está arriba; `failed` está caído con el motivo (`falló (exit 1)`); `inactive` está **detenido** (punto gris hueco), no caído: muchas unidades del sistema corren una vez y quedan así; arrancando o deteniéndose, sin datos. Un timer se juzga por cómo terminó la última corrida del servicio que dispara (`última corrida falló (exit 1)`) y está detenido si el timer mismo no está activo. Una LXC o VM prendida está arriba, apagada está detenida y pausada, degradada. Un script con timer (Restic) se vigila así; un push en la misma unidad declarada en el archivo avisa además si deja de correr.
- **Mostrar** la pasa a la portada como un servicio más: se renombra, se mueve y se ordena como cualquier tarjeta, sus cambios de estado se guardan y tiene su página (`/services/found:<host>/<tipo>/<nombre>`, por ejemplo `found:vm/timer/restic-backup.timer` o `found:pve/lxc/102`; las LXC y VMs se nombran por VMID, que no cambia). "Volver a la bandeja" (o "Ocultar") la saca.
- **Una unidad que falla avisa aunque no esté en la portada**: arriba de la portada aparece cuántas hay, con link a la bandeja. Las detenidas no avisan.
- Una unidad declarada en el archivo (`unit` y `host` en `services`) toma su estado del mismo lugar; si el agent responde y no la tiene, sale caída ("no existe en el host"). No se repite: la tarjeta es la del archivo (con sus checks, por ejemplo un push), y en la bandeja la fila lleva a ella y dice "En el archivo" en vez de "Mostrar". Si ya se mostraba desde la bandeja, el historial de esa tarjeta queda en su página vieja.

## Checks y estado

Los checks corren en el hub, cada uno en su goroutine. Un servicio tiene como mucho uno de cada tipo:

- **HTTP**: un `GET` a la URL. Vale cualquier 2xx, o el código de `expect`. Sigue hasta 10 redirecciones salvo `redirects: false` (entonces el 3xx es la respuesta). Cada vez abre una conexión nueva y no usa el proxy del entorno. En HTTPS guarda el vencimiento del certificado.
- **TCP**: conecta a `host:puerto` y cierra.
- **DNS**: le pregunta el nombre de `dns` al servidor de `resolver` (`host` o `host:puerto`, 53 por defecto; sin `resolver`, al del hub) y pasa si da al menos una dirección. Es el monitor DNS de Uptime Kuma: ve que el servidor responde, no solo que el proceso corre o que el puerto acepta conexiones. Va solo en el archivo, sin label.
- **Push**: lo hace un script al terminar bien, con `curl https://<maestro>/push/<token>` (GET o POST, sin login). Si no llega en `interval` más un 10 %, falla, y sigue fallando una vez por intervalo mientras no llegue. Entiende los parámetros de un push de Uptime Kuma: con `?status=down&msg=<motivo>` el script avisa que corrió pero falló, y el servicio cae con ese motivo (de una línea, hasta 200 caracteres); cualquier otro `status` es que salió bien, y `ping` se ignora. Así un script que le avisaba a Kuma pasa a Maestro cambiando solo la URL. Al reiniciar el hub, el plazo se cuenta desde el último push guardado. La ruta responde `ok` exista o no el token, para no servir de oráculo; los tokens desconocidos quedan en el log.

Por defecto, cada 60 s con 10 s de timeout. El timeout nunca pasa del intervalo. Los checks salen del contenedor del hub: en el despliegue de ejemplo está en `caddy_net`, así que `http://jellyfin:8096` resuelve por el DNS de Docker si el servicio está en esa red (igual que en Uptime Kuma).

El estado de un servicio:

| Estado | Cuándo |
|---|---|
| Caído | un contenedor no corre; un check HTTP, TCP o DNS falló 3 veces seguidas (como Uptime Kuma con 3 reintentos); un push no llegó o avisó una falla |
| Degradado | un contenedor está `unhealthy` o reinició hace menos de 10 minutos; un check falló menos de 3 veces; un certificado vence en menos de 14 días |
| Sin datos | el agent de su host no responde y no hay checks con resultados; un contenedor está arrancando (`starting`); un servicio propio cuyos checks todavía no corrieron |
| Detenido | una unidad de systemd, una LXC o una VM apagada; un stack bajado; un contenedor que puede estar apagado (ver abajo) |
| Arriba | ninguna de las anteriores |

**Servicios que pueden estar apagados.** A algunos contenedores los prende y los apaga un script o una persona, como un servidor de juegos, un modelo de IA local o un grabador que solo corre mientras su cámara está enchufada. Con "Puede estar apagado" en el menú de un servicio, o en el de un stack para marcar todos los suyos, `maestro.on_demand: "true"` u `on_demand: true` en el archivo, pararlo lo deja Detenido, sin aviso, y sus checks esperan a que vuelva. Sigue pasando a Caído si se cae solo, si no puede arrancar o si no contesta estando prendido. Maestro los distingue por si alguien pidió pararlo y por la política de reinicio: con `restart: unless-stopped` o `always`, Docker vuelve a levantar un contenedor que se cayó, así que uno que sigue detenido lo pararon a propósito. Con otra política, una parada que no se vio cuenta como pedida si el exit code es 0, 130 o 143. Si el que prende y apaga es un script, conviene dejar la opción sin marcar en su propio contenedor, para enterarte cuando se cae.

Cada cambio de estado se guarda con su motivo (`check http falla: timeout (10s)`, `jellyfin detenido (exit 137)`, `volvió a responder`). No tener datos no es un cambio: si el agent deja de responder y vuelve con todo igual, no queda nada. Un reinicio es una hora de arranque nueva en un contenedor que estaba corriendo; si estaba detenido, volver a levantarlo es un arranque y no cuenta. Docker borra el exit code al arrancar, así que el agent escucha los eventos `die` de Docker y manda el último exit code de cada contenedor: con eso el motivo dice `reiniciado (exit 137)`. Al arrancar el hub, un contenedor que terminó y volvió a arrancar en menos de un minuto cuenta como reiniciado aunque el hub no lo haya visto.

Los resultados se guardan 7 días; después quedan resúmenes por hora (cantidad, buenos y latencia media) durante un año. La compactación corre cada hora. La base se crea con permisos `600`, y una base con permisos más abiertos se cierra al abrirla.

En la página del servicio, cada check muestra su último resultado, la latencia, el certificado, la disponibilidad de las últimas 24 horas y una barra por media hora. Se refresca cada minuto; el semáforo, los contenedores y los motivos, cada 15 segundos. La disponibilidad de un push es por tiempo: cada llamada cubre su intervalo más la gracia, y cuenta la parte del día que estuvo cubierta. La pestaña Actividad intercala los cambios de estado con las líneas de log; un servicio sin logs (externo) muestra la lista. Las horas se ven en la zona del navegador.

## Notificaciones y alarmas

La campanita de la barra (Avisos, en el celular) junta lo que está mal ahora (alarmas activas, servicios caídos y propuestas que esperan) y, debajo, lo que pasó en los últimos 30 días: alarmas resueltas, caídas anteriores y propuestas contestadas. El interruptor de avisos de un servicio es solo para Telegram; un servicio oculto sin ese interruptor no aparece. La insignia cuenta lo que no se leyó y abrirla lo marca como leído.

Las alarmas salen de las muestras de los agents. Un **aviso** queda en la campanita; una **crítica** además va a Telegram, una vez al abrirse y otra al resolverse.

| Señal | Aviso | Crítica | Se cierra debajo de |
|---|---|---|---|
| Temperatura de CPU o placa (el sensor más caliente) | 80 °C, 5 min | 90 °C, 2 min | 75 °C |
| Temperatura de un disco (SMART, cada 10 min) | 60 °C, dos lecturas seguidas | 70 °C, dos lecturas seguidas | 55 °C |
| Memoria | 90 %, 10 min | 95 %, 10 min | 85 % |
| Espacio de un sistema de archivos | 90 % | 95 % | 88 % |
| Autoevaluación SMART | | falló | cuando vuelve a pasar |
| Agent sin responder | | 3 min | cuando responde |

Los sectores malos avisan cuando el contador sube, no por su valor: suben los reasignados (aviso), los pendientes o los incorregibles (crítica). Con un agent sin responder, las demás alarmas de ese host quedan como estaban hasta tener datos, marcadas como último dato conocido. Pasa lo mismo si el agent responde pero sus muestras no avanzan durante más de un minuto, y Hardware muestra entonces ese host con "Datos viejos".

### Computadoras personales

Un host con `personal: true` es una computadora que se apaga, se suspende y se exige a propósito. Se diferencia de un servidor en esto:

- Si no responde no hay alarma y la portada no marca ningún problema. Hardware la muestra como "Apagada o sin conexión", con la hora de su último dato, o como "Prendida, sin agent" si la máquina rechaza la conexión.
- Mientras está apagada, las alarmas que dejó abiertas se listan en gris y no pintan la campanita.
- No hay alarma de memoria.
- Cada sensor de temperatura se mide contra el límite crítico que declara (`tempN_crit`), con un aviso 10 °C antes durante 10 minutos y una crítica al alcanzarlo durante 2. Al que no publica ninguno se le toman 105 °C.
- Un disco NVMe que publica su límite sigue esa regla en lugar de la de temperatura de disco.
- Las alarmas de sus sensores de temperatura (CPU, placa de video, memoria, placa madre y NVMe) quedan en la campanita y no van a Telegram.

El espacio, SMART, los sectores malos y la temperatura de los demás discos avisan como en un servidor, también en las unidades extraíbles: un pendrive lleno va a Telegram, y sacarlo cierra la alarma. Los límites los manda el agent, así que tiene que ser tan nuevo como el hub; con uno anterior, todos los sensores usan 105 °C.

## Avisos a Telegram

Con `telegram:` en `maestro.yaml`, el hub avisa cuando un servicio pasa a **Caído** y cuando sale de Caído, como Uptime Kuma. Un contenedor que Docker no pudo arrancar, por ejemplo porque su puerto está ocupado, cuenta como Caído y el aviso dice por qué. Degradado (una falla de un check, un reinicio) no avisa, y tampoco quedarse sin datos: si un agent deja de responder, sus servicios pasan a Sin datos y no se avisa (lo cubren los checks, que corren en el hub).

```
🔴 Immich dejó de responder
🕗 14:32 · 💬 check http falla: timeout (10s)
🔗 Ver en Maestro
```

El mensaje va en el HTML de Telegram (lo de afuera, escapado), con "se cayó" o "dejó de responder" según el motivo, la hora del cambio en la zona del proceso (`TZ` en el compose del hub; sin ella, UTC) y un link a la página del servicio si está `public_url`. Un servicio de un stack se nombra con el proyecto: `immich-server (immich)`. Si Telegram rechaza el HTML, va el mismo texto sin formato. Si la red, un 429 o un 5xx lo impiden, reintenta a los 10 s, 30 s, 1, 5, 10 y 30 min (o lo que pida Telegram); un token o un chat mal puestos no se reintentan y quedan en el log, sin el token ni el chat.

Quién avisa, de mayor a menor prioridad: `alert` en `maestro.yaml`; "Avisar por Telegram" / "Dejar de avisar" en el menú de tres puntos de la tarjeta (en la de un stack, cambia todos sus servicios salvo los que fija el archivo); el label `maestro.alert`; y por defecto, los servicios con checks, las unidades de systemd declaradas en el archivo y lo descubierto que se muestra en la portada. Un servicio oculto sigue avisando; uno ignorado no existe.

```sh
# Manda un mensaje de prueba a cada chat:
docker compose run --rm hub telegram-test --config /config/maestro.yaml
```

## Pestaña Compose

`/stacks/<host>/<proyecto>`, enlazada desde la página de cada servicio de compose. Se nombra por stack y no por servicio porque después de un `down` el stack no tiene contenedores ni servicios, y hay que poder levantarlo de nuevo: el agent lo encuentra igual por `<stacks-dir>/<proyecto>/compose.yml`.

**Stacks bajados**: el agent lista los stacks de `--stacks-dir` con sus servicios (`docker compose config`, guardado hasta que cambie el archivo), y los que no tienen ningún contenedor siguen en la portada, en su grupo, como Detenidos con el motivo "stack bajado" y un botón Levantar (`up -d`) en lugar de Abrir. No avisan, salvo que tengan un check en `maestro.yaml` que falle: entonces caen y avisan como cualquier otro.

- **Editor** con resaltado de YAML y de `.env`, indentación, plegado y buscar y reemplazar (`Ctrl+F`). `Ctrl+S` guarda. Si hay cambios sin guardar, se avisa antes de salir (de la página o del navegador).
- **Mientras se edita**, después de un segundo sin teclear, el archivo se revisa con la misma validación (sin escribir nada). Los problemas quedan subrayados en su línea, con un punto en el margen, y listados debajo del editor con una explicación en castellano y el mensaje original de compose. Son errores (rojo: compose rechaza el archivo) o avisos (ámbar: compose lo acepta, pero algo no va a andar como parece, por ejemplo una variable que no está en el `.env` y queda vacía, o un `$` dentro de una contraseña, que compose lee como variable y hay que escribir `$$`). Lo que se pega en el compose llega con las tabulaciones de la sangría cambiadas por espacios.
- **Guardar** valida primero con `docker compose config` sobre una copia temporal al lado del archivo (las rutas relativas del compose se resuelven igual). Si falla, no se escribe nada y los errores quedan marcados en el editor. Si pasa, se muestra el diff, con los avisos si los hay, y se pide confirmar.
- La escritura es atómica (temporal en la misma carpeta y `rename`) y conserva permisos y dueño; un `.env` nuevo se crea con `0600`. Si el archivo cambió en el disco desde que se abrió la página, no se pisa: se avisa.
- Después de escribir, si la carpeta es parte de un repo de git y el archivo no está ignorado, se hace un commit **solo de ese archivo** (`<proyecto>: compose.yml editado desde Maestro`), nunca de un `.env`, esté ignorado o no, con el autor de `--git-author`. Sin push. Si no hay repo o el archivo está en el `.gitignore` (lo normal para el `.env`), se guarda igual y se avisa.
- **Acciones**: `up` (`up -d`), `down` (pide confirmación), `restart` y `pull`, sobre el stack entero. La salida llega en vivo al mismo visor de los logs. Hay una operación por stack a la vez: otra acción o un guardado en el medio se rechazan.
- Una acción no se corta si se cierra la página: un `up` a medias deja el stack roto. El hub sigue leyendo la salida y la guarda una hora; al volver a la página en los 10 minutos siguientes, se ve.
- `docker compose` corre con el entorno del agent menos las variables `MAESTRO_*` (el token no queda al alcance de la interpolación).

## Informe para IA

Un resumen en Markdown de un servicio, para pegarlo en un agente de IA o para que un agente lo pida solo: qué es y dónde vive, el estado con sus motivos, cada contenedor (imagen, estado, health, exit code, arranque y reinicios), los checks de las últimas 24 horas (último resultado, disponibilidad, vencimiento del certificado y las últimas 10 fallas), los cambios de estado, las últimas 200 líneas de log de cada contenedor con los errores (`E`) y los avisos (`W`) marcados, y el `compose.yml` y el `.env`.

- En la página del servicio, el botón **Copiar informe** lo copia al portapapeles. Si el navegador no lo deja (sin HTTPS no da el portapapeles), lo muestra en un diálogo para copiarlo a mano.
- `GET /api/services/<id>/report` da el mismo texto. Pide sesión o el token de la API (`api_token` en `maestro.yaml`, de al menos 32 caracteres, en una variable); sin ninguno de los dos responde 401:

```sh
curl -H "Authorization: Bearer $MAESTRO_API_TOKEN" https://<maestro>/api/services/media-stack/jellyfin/report
```

**Los secretos se censuran siempre** (no hay modo sin censura: el informe está hecho para salir del servidor; el valor real se ve en la pestaña Compose, con sesión). Se reemplazan por `[censurado]`:

- en el `.env`, el valor de toda variable cuyo nombre parece de secreto: contiene `password`, `passwd`, `passphrase`, `secret`, `token`, `credential`, `private` o `apikey`, o tiene una palabra `pass`, `pwd`, `pw`, `key`, `auth` o `salt` (`DB_PASS`, `homepage.widget.key`, `apiKey`). Los que terminan en `_FILE` son rutas y quedan. `true`, `false`, `yes`, `no`, `0` y `1` también quedan (`WEBUI_AUTH=true` no esconde nada);
- en el compose, lo mismo en `KEY: valor` y `- KEY=valor` (un bloque `|` entero), salvo que el valor sea solo una referencia (`${VAR}`, `${VAR:?mensaje}`), que no dice nada; y el valor por defecto de `${VAR:-defecto}` si la variable parece secreta o está censurada en el `.env`;
- en todo el informe (compose, logs, motivos, URLs de los checks): cada valor censurado del `.env` y del compose (de 4 caracteres o más; una palabra común que además está en otra parte del compose, como el nombre del servicio, queda) aparezca donde aparezca, la clave de `esquema://usuario:clave@` y el usuario de `esquema://token@`, los parámetros de query con nombre de secreto, los tokens de `Bearer` y `Basic`, las asignaciones `password=…` y `"token":"…"`, los argumentos (`--password …`, en una línea o como elementos de una lista), las cookies y cualquier JWT.

La censura se equivoca a favor de tapar: `cache key: users:42` o `10-vnc-password.sh: executing` también quedan censurados. Se probó con los compose, los `.env` y las últimas 200 líneas de log de todos los stacks de un server real, sin que se escapara ningún valor.

## Agentes de IA (MCP)

Un agente de IA como Claude Code se puede conectar a Maestro, leer el informe de un servicio que falla y proponer el arreglo. Te llega un aviso, leés el cambio como diff y lo aprobás o lo rechazás. Si lo aprobás, Maestro lo aplica, comprueba que el servicio se recupere y, si no, ofrece volver atrás.

Para prenderlo, se pone `mcp_token` en `maestro.yaml` con una variable (al menos 32 caracteres, distinto de `api_token`) y se conecta el agente:

```sh
claude mcp add --transport http maestro https://<maestro>/mcp --header "Authorization: Bearer $MAESTRO_MCP_TOKEN"
```

Sin `mcp_token`, `/mcp` no existe.

Maestro no llama a ningún modelo por su cuenta. Cuando un servicio está caído o degradado, su página tiene **Pedir arreglo** en lugar de **Copiar informe**. Sin un ayudante, copia un pedido que nombra el servicio y cómo terminó el último intento, y lo pegás en tu agente, donde lo podés cambiar antes de mandarlo. Después de un rechazo o de un arreglo que no sirvió, la página de la propuesta tiene el mismo botón.

### Ayudante: un solo clic

`maestro helper` corre tu agente por vos. Conoce Claude Code, Codex y Antigravity (`agy`), y en Ajustes elegís cuál entre los que estén instalados. Se instala en la máquina donde el agente está instalado y con la sesión iniciada (puede ser el mismo server), con el mismo binario y el mismo token:

```sh
MAESTRO_MCP_TOKEN=… maestro helper -url https://<maestro> -language es -install
loginctl enable-linger
```

Queda como servicio de usuario de systemd que se conecta al hub y espera, así que no abre ningún puerto. **Pedir arreglo** pasa a correr el agente una vez, y la propuesta aparece para aprobar; si el agente no manda ninguna, la página muestra lo que contestó. Esa corrida tiene las herramientas de Maestro y no puede usar tu terminal ni tus archivos, y aprobar sigue pidiendo tu intervención y tu contraseña. Usa tu propia sesión y gasta de tu plan; Maestro nunca ve esas credenciales.

| Agente | Cómo queda limitada la corrida | Probado en |
|---|---|---|
| Claude Code | sin herramientas propias, sin otros servidores MCP, sin tus configuraciones ni hooks | 2.1.358 |
| Codex | terminal, web y apps apagadas, sandbox de solo lectura, sin tu configuración | 0.178.0 |
| Antigravity | carpeta de usuario temporal con comandos, archivos y URL denegados | 1.6.4, con la sesión en el llavero del sistema |

`-model` elige el modelo de Claude Code (`sonnet` si no se dice), `-language es` pone sus mensajes en castellano y `maestro helper -uninstall` lo saca. Otro agente puede ocupar el lugar de estos con `-- comando argumentos…`: recibe el pedido por stdin, y la dirección del MCP y su token en `MAESTRO_MCP_URL` y `MAESTRO_MCP_TOKEN`, y limitar lo que puede hacer queda de tu lado.

Para indicaciones que valen en todos los pedidos, `maestro.yaml` acepta un `mcp_instructions` opcional, que el agente recibe al conectarse:

```yaml
mcp_instructions: |
  Nunca cambies los puertos publicados.
  Explicá la causa en un párrafo corto.
```

| Herramienta | Qué hace |
| --- | --- |
| `list_services` | los servicios con su estado y el motivo |
| `get_service_report` | el informe para IA de un servicio, con los secretos censurados; `log_lines` y `log_search` leen más atrás en los logs |
| `propose_change` | reemplazos de texto en el `compose.yml` de un stack |
| `propose_action` | `up` o `restart` sobre un stack |
| `get_proposal` | qué pasó con una propuesta |

- **El agente no puede aplicar nada.** Su token solo abre `/mcp`. Aprobar y volver atrás piden tu sesión y, a los 15 minutos de haberla escrito, tu contraseña.
- **No puede tocar secretos.** Una línea con un valor censurado no se edita, y el `.env` tampoco. Si el arreglo está ahí, el agente lo dice y lo hacés a mano. `include`, `env_file`, `label_file` y `extends` de otro archivo no se pueden agregar ni cambiar, porque validarlos leería archivos del host.
- **El informe entra en una respuesta.** Las líneas de log repetidas van juntas, las larguísimas se cortan y, pasados los 40.000 caracteres, las más viejas quedan afuera; el `compose.yml` va siempre entero. Trae el error de Docker si un contenedor no pudo arrancar, la salida del último comando si falló y las últimas cinco propuestas del stack, para que el agente no repita una.
- **La propuesta muestra el riesgo**: contenedores con acceso al host o a una GPU, montajes nuevos, puertos, imágenes, comandos, volúmenes y redes de afuera del stack, secretos usados en un lugar nuevo, comprobaciones de salud y labels `maestro.*`, y protecciones que se sacan (`user`, `read_only`, `cap_drop`, `healthcheck`). Cualquier otra clave que no esté en una lista corta de inocuas sale con su valor. El motivo y la evidencia son palabras del agente y están rotulados así, porque un log puede traer texto pensado para engañarlo. Maestro busca cada línea de la evidencia en los informes del stack y muestra las que no encontró.
- **Rechazar** acepta un motivo opcional, que el agente lee antes de volver a proponer.
- **Aplicar** sigue el camino de la pestaña Compose: validación, escritura atómica, commit y `up -d`, con la salida en vivo. Si el `compose.yml` o el `.env` cambió después de la propuesta, la propuesta vence. Si el hub se reinicia en el medio, sigue desde donde estaba, salvo un `restart`, que queda como fallido porque no hay forma de saber si llegó a correr; pasados 35 minutos frena y lo dice.
- **Comprobar** espera a que el servicio, y los de su stack que estaban arriba, queden sanos durante 45 segundos, con resultados de los checks posteriores al cambio. Los checks corren apenas los contenedores están arriba, sin esperar su turno. A los 5 minutos queda como no recuperado.
- **Volver atrás** pone el `compose.yml` anterior y corre `up -d`. No recupera datos: si la versión nueva migró una base, hay que restaurar el respaldo.
- El stack donde corre el propio Maestro no admite propuestas.
- Hay una propuesta abierta por stack, 20 en total y 30 intentos por hora. La que nadie responde vence a los 3 días, y las terminadas se guardan 90 días.

Las propuestas están en "Ajustes", en los avisos y en la página del servicio. Con Telegram, el mensaje lleva el servicio y el enlace, sin el texto del agente.

`dev/banco-mcp/banco.py` corre un agente contra un grupo de stacks rotos a propósito y cuenta cuántos arregla.

## Idioma

Maestro arranca en inglés. La opción de idioma de "Ajustes" (al pie del lateral; en el celular, en "Más") cambia la interfaz, los avisos de Telegram, el informe para IA y los mensajes de los agents, y la elección queda guardada en el hub. También se puede fijar en `maestro.yaml`, y entonces la opción queda deshabilitada:

```yaml
language: es # en (por defecto) o es
```

El historial y los avisos ya guardados quedan en el idioma en que se escribieron. Los logs del programa y la ayuda de la línea de comandos están en inglés.

## Configuración

Lo que se puede descubrir no se configura: todo contenedor aparece solo. Lo habitual se hace desde la interfaz (ver "Portada"); un servicio también se ajusta con labels en su `compose.yml` o con el archivo `maestro.yaml` del hub. Prioridad, de mayor a menor: `maestro.yaml`, la interfaz, labels `maestro.*`, labels `homepage.*` y nombres de compose. Los labels de Homepage ya existentes se aprovechan sin migrar nada.

### Identidad de un servicio

Un servicio de compose se identifica como `<proyecto>/<servicio>`, por ejemplo `media-stack/jellyfin` o `immich/database`. Las réplicas de un mismo servicio de compose son un solo servicio. Un contenedor sin compose se identifica por su nombre.

### Labels

| Label | Qué hace | Equivalente de Homepage | Si falta |
|---|---|---|---|
| `maestro.name` | nombre visible | `homepage.name` | servicio de compose |
| `maestro.group` | grupo de la portada | `homepage.group` | proyecto de compose |
| `maestro.icon` | ícono | `homepage.icon` | genérico |
| `maestro.url` | link "Abrir" | `homepage.href` | sin link |
| `maestro.description` | texto bajo el nombre | `homepage.description` | imagen del contenedor |
| `maestro.check.http` | URL de un check HTTP | | sin check |
| `maestro.check.http.expect` | código HTTP esperado | | cualquier 2xx |
| `maestro.check.http.redirects` | `false`: no seguir redirecciones | | las sigue |
| `maestro.check.tcp` | `host:puerto` de un check TCP | | sin check |
| `maestro.check.interval` | cada cuánto, duración de Go (`30s`, `5m`) | | `60s` |
| `maestro.check.timeout` | cuánto esperar la respuesta | | `10s` |
| `maestro.alert` | `true`/`false`: avisar por Telegram (ver "Avisos a Telegram") | | `true` si tiene checks |
| `maestro.ignore` | `true`: no mostrarlo ni vigilarlo | | se muestra |
| `maestro.on_demand` | `true`: puede estar apagado sin contar como caído | | detenido es caído |
| `maestro.separate` | `true`: tarjeta propia, fuera de la de su stack | | en la tarjeta del stack |

Una clave `maestro.*` desconocida o un valor inválido se ignora y queda en el log una vez. El check push no tiene label: su token es un secreto y va en `maestro.yaml`.

### `maestro.yaml`

Ver [`maestro.example.yaml`](maestro.example.yaml). Tiene estas claves y secciones:

- `language`: opcional, `en` o `es` (ver "Idioma").
- `api_token`: opcional, el token para pedir la API sin sesión (ver "Informe para IA").
- `mcp_token`: opcional, prende el servidor MCP en `/mcp` (ver "Agentes de IA (MCP)").
- `mcp_instructions`: opcional, indicaciones propias para ese agente, de hasta 2000 caracteres. Sin secretos, porque el agente las lee.
- `telegram`: opcional, el bot de los avisos: `token` (el de BotFather), `chat` (uno o más `chat_id` separados por espacios o comas, como el `TELEGRAM_CHATID` de un `notify.sh`; negativos en grupos y canales) y `api` (opcional, un servidor propio de la Bot API). Token y chat van en variables `${...}`.
- `public_url`: opcional, la dirección del hub desde afuera (`https://maestro.example.org`), para los links de los avisos.
- `hosts`: cada host con agent, con `agent` (URL) y `token`, y opcionalmente `cert_sha256`, la huella del certificado del agent (ver "HTTPS entre el hub y el agent"), y `personal: true` para una PC de uso diario (ver "Computadoras personales").
- `services`: con clave `<proyecto>/<servicio>` pisa valores de un servicio descubierto; con una clave sin `/` declara uno propio, que es una unidad systemd si tiene `unit` (y entonces necesita `host`) o un servicio externo si no.
- `stacks`: con clave `<host>/<proyecto>`, `name`, `group` y `hidden` de la tarjeta de un stack. El host tiene que estar en `hosts`.
- `groups`: lista con el orden de los grupos de la portada. "Otros" no va: siempre queda al final.

| Clave de un servicio | Tipo | Dónde vale |
|---|---|---|
| `name`, `group`, `icon`, `url`, `description` | texto | todos |
| `check` | `{http, expect, redirects, tcp, dns, resolver, push, interval, timeout}` (ver abajo) | todos |
| `alert`, `ignore` | `true`/`false` | todos |
| `separate` | `true`/`false` | servicios de compose |
| `on_demand` | `true`/`false` | servicios de compose |
| `hidden` | `true`: no se muestra en la portada; `false`: no se oculta desde la interfaz | todos |
| `host` | nombre de un host de `hosts` | solo propios |
| `unit` | unidad systemd | solo propios |

`check` lleva al menos uno de `http` (URL), `tcp` (`host:puerto`), `dns` (un nombre, con `resolver` opcional) o `push` (token, de al menos 16 caracteres y distinto en cada servicio), y opcionalmente `expect` y `redirects` (de `http`) e `interval` y `timeout` (duraciones de Go, para todos los del servicio). Para un push, `interval` es cada cuánto tiene que llegar la llamada. Un `check` en el archivo reemplaza a los de los labels.

Una clave desconocida es un error al arrancar, igual que una variable `${VAR}` que no existe en el entorno. Los secretos van siempre en variables, nunca escritos en el archivo. Dentro de un mapa entre llaves (`{ ... }`), la variable va entre comillas: `token: "${MAESTRO_TOKEN_VM}"`.

## Despliegue

`deploy/compose.yml` es un ejemplo con los dos contenedores en el mismo host:

- `hub` en la red del proxy (por ejemplo, `caddy_net`), sin socket de Docker.
- `agent` con `network_mode: host`, el socket montado y el grupo `docker` del host por `group_add`, el socket de D-Bus del sistema (para systemd), la raíz del host en `/hostfs` de solo lectura (para el espacio de los discos) y la carpeta de los stacks montada **en la misma ruta que en el host**: los labels de compose dan la ruta del host, y `docker compose` le pasa al daemon las rutas de los bind mounts tal cual. Corre con el uid y el gid del dueño de esa carpeta (`user:`), para que lo que escribe y los commits queden como suyos.

Son dos imágenes del mismo `Dockerfile`: el hub (por defecto, `distroless/static`) y el agent (`--target agent`, Alpine con el CLI de Docker, el plugin de compose y git). Los dos corren como usuario sin privilegios, con el sistema de archivos de solo lectura y sin capacidades. Mientras no hay ningún usuario, la pantalla de login ofrece crear el primero (usuario, contraseña de 12 caracteres o más y repetirla) y entra con él; apenas existe, esa pantalla desaparece y `/setup` se niega. La creación es atómica: de dos pedidos a la vez, gana uno. Queda en el log con la IP. Hasta crearlo, cualquiera que llegue a la página puede hacerlo: conviene crearlo enseguida después del primer despliegue. También se puede crear, o cambiar la contraseña, por la terminal:

```sh
docker compose run --rm hub passwd --db /data/maestro.db --user <usuario>
```

### Agent en un host sin Docker (LXC, Proxmox)

El binario es estático: se copia al host y corre como servicio de systemd, sin Docker. [`deploy/maestro-agent.service`](deploy/maestro-agent.service) es la unidad, con las instrucciones arriba. Las opciones del agent:

| Opción | Por defecto | Qué hace |
|---|---|---|
| `--listen` | `127.0.0.1:9101` | dónde escucha |
| `--tls-cert`, `--tls-key` | | certificado y clave privada (PEM) para servir por HTTPS |
| `--docker` | `true` | lee Docker (contenedores, logs, stats y stacks); `false` en un host sin Docker |
| `--stacks-dir`, `--git-author` | | stacks de compose (necesita Docker) |
| `--systemd` | `true` | servicios y timers por el bus del sistema; en un contenedor hay que montar `/run/dbus/system_bus_socket` |
| `--proxmox` | `false` | LXC y VMs con `pvesh` (en el host de Proxmox, como root) |
| `--smart` | `false` | SMART con `smartctl` (como root) |
| `--vigilar`, `--vigilar-ip` | | URL del hub a mirar cada minuto desde este host; avisa por Telegram (`MAESTRO_TELEGRAM_TOKEN` y `MAESTRO_TELEGRAM_CHAT`) si deja de responder y cuando vuelve. `--vigilar-ip` conecta a otro `ip:puerto` que el del DNS |
| `--hostfs` | | en un contenedor, dónde está montada la raíz del host (`/:/hostfs:ro`): los sistemas de archivos se buscan ahí |
| `--proc`, `--sys` | `/proc`, `/sys` | de dónde lee el host. En un contenedor con `network_mode: host`, el `/proc` propio ya da la CPU, la memoria, los discos y la red del host |

En una LXC, el agent lo detecta solo y no manda la carga, las temperaturas ni la lectura y escritura de los discos: la LXC comparte el kernel del Proxmox y esos números son los de él (lxcfs separa la CPU, la memoria y el uptime, pero no la carga si no corre con `-l`). Quedan la CPU, la RAM, el swap, la red y el espacio de la LXC. Una VM tiene kernel propio y manda todo lo suyo, salvo temperaturas y SMART, que son del hardware y salen en el Proxmox.

Si se cae la máquina del hub, el hub se cae con ella y no avisa nada. Para eso está `--vigilar` en el agent de otra máquina (en mi caso, el Proxmox que hospeda la VM del hub): pregunta por la URL cada minuto y, a las tres fallas seguidas (o un 5xx, que es Caddy diciendo que el hub no está), manda un mensaje a Telegram, y otro cuando vuelve a responder. No cubre que se caiga el Proxmox mismo.

El token va siempre en `MAESTRO_AGENT_TOKEN` (no en un flag: se vería en `ps`). En el hub, cada host es una entrada de `hosts:` con la URL y el token.

### HTTPS entre el hub y el agent

Por `http://`, el token cruza la red sin cifrar. En la misma máquina del hub, el agent puede escuchar en el gateway de la red de Docker del proxy (`docker network inspect caddy_net`), y así nada sale a la LAN. En otro host, el agent lleva un certificado autofirmado:

```sh
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 3650 \
  -subj /CN=maestro-agent -keyout /etc/maestro/agent.key -out /etc/maestro/agent.crt
openssl x509 -in /etc/maestro/agent.crt -noout -fingerprint -sha256
```

Se arranca con `--tls-cert` y `--tls-key`, y en `maestro.yaml` van una URL `https://` y esa huella como `cert_sha256`. El hub acepta ese certificado y ningún otro, sin mirar el nombre ni el vencimiento.

## Seguridad

- Login desde la primera versión, con un límite de 10 intentos fallidos cada 15 minutos por IP, incluidos los simultáneos (la de la conexión, o la última de `X-Forwarded-For` si el pedido viene de un proxy nombrado con `--trusted-proxy`).
- `Content-Security-Policy`: el JavaScript sale solo de `/static`, sin nada en línea ni `eval`. Las contraseñas se guardan como hashes argon2id. La sesión es un token aleatorio en una cookie `HttpOnly`, `Secure` y `SameSite=Lax`, y en la base solo queda su hash. Dura 30 días, o 7 sin usarse.
- Guardar un archivo de un stack o correr una acción pide la contraseña de nuevo si no se escribió en los últimos 15 minutos: una cookie robada no alcanza para ejecutar algo en el host.
- Los POST de otro origen se rechazan con `http.CrossOriginProtection`.
- El agent no se publica y exige un token Bearer. El token se compara en tiempo constante y no se muestra en los logs.
- Montar el socket con `:ro` no hace que la API de Docker sea de solo lectura. El agent levanta y baja stacks y edita sus compose: quien controle el agent (o el hub, que le habla con el token) tiene el equivalente a root en ese host. Por eso el login, el agent sin publicar y el acceso solo detrás del proxy.
- El agent solo lee y escribe el `compose.yml` y el `.env` de un proyecto, y solo dentro de `--stacks-dir`: una ruta que, resueltos los symlinks, cae afuera se rechaza.
- El agent de un contenedor monta la raíz del host de solo lectura, para medir el espacio de los discos: lee lo que su usuario puede leer, nada más. Con el socket de Docker ya podía mucho más.
- El agent de un host de Proxmox corre como root (lo piden `pvesh` y `smartctl`) y solo hace lecturas: sin Docker no edita ni levanta nada.
- El `.env` viaja del agent al navegador para editarlo: lleva secretos, y por eso esa página solo existe con sesión iniciada.
- El informe para IA sale censurado siempre. Con el token de la API se puede pedir sin sesión: el token se compara en tiempo constante y uno equivocado queda en el log con la IP.
- Las líneas de log se insertan como texto, nunca como HTML: un contenedor no puede meter marcado en la página.
- `/push/<token>` no pide login: el token es la credencial. Se compara en tiempo constante contra todos los tokens, sin cortar en el primero, y la respuesta es la misma exista o no. El token viaja en la URL, así que queda en el log de acceso del proxy si está activado. En Caddy, `format filter { request>uri regexp /push/[^?]+ /push/REDACTED }` dentro de `log` lo evita.

## Licencia

MIT (`LICENSE`). Lo de terceros que va embebido, con sus licencias, en `THIRD_PARTY.md`.
