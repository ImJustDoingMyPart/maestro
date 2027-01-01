# ![Maestro](docs/banner.svg)

**English** · [Español](README.es.md)

A single panel for a small server run by one person. The home page shows the state of every service, discovered straight from Docker (plus the ones you declare by hand), and each of them has its live logs, its metrics and its `compose.yml`, ready to edit and bring back up. If Immich stops answering, you get a Telegram message, and the service page has a Markdown report, with secrets redacted, to paste into an AI agent.

It is a single Go binary with two modes:

- `maestro serve`: the **hub**. Web, login and a SQLite database. It never touches the Docker socket; it asks the agents for the data.
- `maestro agent`: one per **host**. It reads Docker (if there is one), `/proc`, `/sys` and systemd, edits and runs compose stacks, and answers only to the hub, with a token.

Every host with an agent also shows its hardware (CPU, RAM, network, disks, temperatures and SMART) with history, and its systemd units and timers, plus Proxmox LXCs and VMs, arrive in the Discovered tray. The interface comes in English and Spanish (see "Language").

## Screenshots and video

Click an image to watch the tour. Domain names and IP addresses are replaced with example values.

| Desktop | Phone |
|---|---|
| [![Desktop](docs/media/maestro-desktop.jpg)](https://cdn.jsdelivr.net/gh/ImJustDoingMyPart/maestro@22f3f9f/docs/media/maestro-desktop.mp4) | [![Phone](docs/media/maestro-phone.jpg)](https://cdn.jsdelivr.net/gh/ImJustDoingMyPart/maestro@22f3f9f/docs/media/maestro-phone.mp4) |

## Development

Requires Go 1.27. Node is needed only to rebuild the interface (`go generate ./web`); `go build` does not use it. Code comments and test messages are written in Spanish.

```sh
go vet ./... && go test -race ./...
go build -o maestro ./cmd/maestro
```

### Interface

The interface is a [Svelte](https://svelte.dev/) 5 application in `web/src/app/`, plus the modules in `web/src/` that it uses (the log viewer, the Compose editor with [CodeMirror 6](https://codemirror.net/), the charts with [uPlot](https://github.com/leeoniya/uPlot)). [Vite](https://vite.dev/) builds it (`web/vite.config.ts`) into `web/static/gen/app/`, which is committed, so `go build` is enough and Node is only needed to work on the interface. After touching `web/src/`:

```sh
go generate ./web    # npm ci && npm run build
```

The output is ES modules with code splitting. `main.js` is the application, and the editor and the charts are separate chunks that the browser downloads only when you open Compose or a chart.

Every page of the application lives at one URL in two forms. By default it is the shell (`web/templates/app.html`, which mounts the application); with `Accept: application/json`, it is the page data. Following an internal link changes the URL with `pushState`, fetches that data and draws the new page without reloading. Only the login is a separate page.

To work on the interface, start a local hub with `--dev` (session cookie without `Secure`, since Vite serves over HTTP) and run `npm run dev` in `web/`. Vite listens on `http://127.0.0.1:5173`, swaps the component you edit without losing what is on screen, and passes everything else (pages, events, login, API) to the hub. Pick the hub with `MAESTRO_HUB` (by default `http://127.0.0.1:8090`, the one of `maestro serve`).

```sh
cd web && npm run dev
```

npm package versions are pinned, each with its sha512, in `web/package-lock.json`, and `web/.npmrc` sets `ignore-scripts=true`, so no package runs code on install.

Some tests in `web` need Node and the npm packages, and are skipped without them. One fails if the committed bundle does not come from `web/src/` as it is, another runs `svelte-check` over the interface. The pure logic of the viewer (levels, buffer) has its own tests: `node --test web/src/`.

### Demo home page

No agents and no login, with made-up services:

```sh
./maestro serve --demo --listen 127.0.0.1:8090
```

### Agent against a remote server

The Docker SDK for Go does not understand `DOCKER_HOST=ssh://`, so bring the remote socket over with an SSH tunnel:

```sh
ssh -nNT -o StreamLocalBindUnlink=yes \
    -L "$XDG_RUNTIME_DIR/maestro-docker.sock:/var/run/docker.sock" <server> &

export DOCKER_HOST="unix://$XDG_RUNTIME_DIR/maestro-docker.sock"
export MAESTRO_AGENT_TOKEN="$(openssl rand -hex 32)"   # at least 32 characters
./maestro agent --listen 127.0.0.1:9101 --stacks-dir ~/docker
```

With `--stacks-dir`, the Compose tab writes into that folder and `up`/`down` act on the Docker behind `DOCKER_HOST`, so against a real server you are writing to it. For testing, use a toy stack on your local Docker with its own folder.

The remote user has to be in the `docker` group. Talking to the Docker socket is equivalent to being root on that host.

### Hub

```sh
./maestro passwd --db maestro.db --user <user>   # asks for the password twice
export MAESTRO_TOKEN_VM="$MAESTRO_AGENT_TOKEN"
./maestro serve --dev --config maestro.yaml --db maestro.db
```

`--dev` leaves the session cookie without `Secure` so you can log in over `http://`. Without it, the hub expects to sit behind an HTTPS proxy.

## Home page

Cards by group. Groups follow the order you gave them (by dragging, or with `groups:` in the file) and then go by name, ignoring case, with "Other" (cards without a group) always last. Cards follow the order you dragged them into and then go by name. The page refreshes every 15 seconds.

- **All cards have the same shape.** On top, the logo, the name and a second line (the reason if something is wrong, otherwise the description); below, the state and four buttons always in the same place: services in the stack, Metrics, Compose and Open. A button that does not apply to a card is greyed out in its spot. Name and second line are cut with "…" (hover to read them in full), so content never changes the size of a card.
- **One stack, one card.** A compose project with more than one service is a single card (Immich, not its five containers). If only one of its services has a link, the card takes its name, group, logo and link; otherwise, the project name and the first group declared by any of its services. Its status light is the worst of its services, with that service's reason or, if several are failing, how many ("3 of 4 services down"). The arrow unfolds the services, the failing ones first, each with its own light, its reason and a link to its page. The home page remembers which cards are unfolded for as long as the browser tab lives. A card of a single service leads to its page.
- **Taking a service out of its stack.** A service moves from its stack's card to one of its own with "Take out of the stack" in its menu, with `maestro.separate: "true"` or with `separate: true` in the file; "Back to the stack" returns it.
- **Three-dot menu** at the top right of each card, and on each service inside a stack: **Rename**, **Move to group** (a group that does not exist is created; empty goes to Other; "Original group" returns to the one from the labels), **Take out of the stack** or **Back to the stack**, **Edit** (only external services created from the interface) and **Hide**. While a menu or a dialog is open, the home page does not refresh.
- **Hiding** only takes a card off the home page. Its state is still computed and the service page still exists. `/hidden` lists what is hidden, with a button to show it again. `maestro.ignore` is different, because it removes the service from the catalog.
- **Edit mode** (the "Edit" switch at the top): cards can be dragged within their group and across groups, and groups by their handle; on a phone, after holding for a moment. Each group has buttons to rename it (if a group with the new name already exists, the two merge) and delete it (its cards go to Other), and you can also create a new group or an external service. While editing, the page does not refresh and links do not navigate.
- **External services** (`/externals/new`): whatever cannot be discovered (the router, a website), with an HTTP or TCP check validated as in the file. The push check stays in the file only, because its token is a secret. URLs with a user and password are rejected too.
- **Discovered** (`/discovered`): systemd units and timers and Proxmox LXCs and VMs found by the agents do not go to the home page on their own; "Show" puts them there. See "Discovered" below.
- **Export** (`/export`, or `/export.yaml` to download): what you configured from the interface as `maestro.yaml` sections, so you can version it and rebuild the hub without losing it. It carries no hosts or tokens, since the interface stores no secrets. The order of cards within each group is not exported.

Everything configured from the interface is stored in the hub's database and overrides labels, but not the file. If `maestro.yaml` fixes a name, a group, `separate`, `hidden` or the order of the groups, the matching control is disabled (and the hub answers 409 if asked anyway).

### Logos

Each card carries the logo of its application, from [dashboard-icons](https://github.com/homarr-labs/dashboard-icons) (the ones Homepage uses, about 3800) and, for what it lacks, from [selfh.st/icons](https://github.com/selfhst/icons) (about 3000, CC BY 4.0). The browser never asks a third party for anything. It requests `/icons/…` from the hub, which downloads each logo the first time (from jsDelivr or, if jsDelivr does not serve it, from GitHub) and keeps it in `icons/`, next to the database. The indexes of both collections are kept there too and renewed once a week; with no Internet, the hub uses what it has and cards without a logo get a generic icon.

- **With nothing configured**, the hub looks for the logo by service name, compose service and project, image (`ghcr.io/immich-app/immich-server` gives `immich`; repackagers such as `linuxserver` or `jlesage` do not count) and systemd unit (`AdGuardHome.service` gives `adguard-home`). It ignores case, hyphens and filler words at the end (`-server`, `-app`, `-web`) and, as a last resort, tries the first word (`restic-backup.timer` gives `restic`).
- **Chosen from the interface**: "Change icon" in a card's three-dot menu, in Discovered and, in Hardware's edit mode, on each LXC or VM. It searches both collections as you type; "Automatic" goes back to the guessed one. It wins over labels, not over the file.
- **Declared** with `maestro.icon`, `homepage.icon` or `icon:` in the file, in Homepage's format: `immich` or `immich.png` (dashboard-icons, falling back to selfh.st), `sh-aiostreams` (selfh.st), `mdi-dumbbell` ([Material Design Icons](https://pictogrammers.com/library/mdi/)), `si-github` ([Simple Icons](https://simpleicons.org)) or a URL. A [Material Symbols](https://fonts.google.com/icons) name (`shield`, `router`) is drawn with its [Lucide](https://lucide.dev) equivalent if it is in the table of `web/src/app/lib/simbolos.ts` (about 80, the common ones on a home server); one that is not there leaves the first two letters of the name.
- Logos with light and dark variants follow the system theme. The hub tells which is which by measuring the colors of each SVG, because dashboard-icons does not name its variants consistently.
- **Optical centering**: every logo comes with its own margin inside the file. The browser draws it on a canvas, finds its visible pixels and shifts and scales it so the drawing is centered and they all take the same space; the result is stored per URL (`web/src/app/lib/logos.ts`).

## Service page

Tapping a card leads to `/services/<id>` (for instance `/services/media-stack/jellyfin`). It shows where the service comes from, its host and its containers, and the Activity tab with live logs. For a systemd unit, the logs are its journal (a timer also brings the one of its service). The agent reads it with `journalctl`, the one in PATH or, in a container, the host's one mounted at `--hostfs` (the agent needs the host's `systemd-journal` group), and the hub asks for new lines every 3 seconds.

### Logs

- On opening you get the last 1000 lines and then the new ones, over Server-Sent Events (`GET /logs/<id>`). If the service has replicas, their lines are interleaved by time and each one says which container it comes from; a selector shows just one.
- If the connection drops, the browser reconnects on its own and the stream resumes from the last line received, with no repeats or gaps. When the container stops, the viewer says so and the connection stays open: state changes keep arriving and, when the container starts again (the same one or a recreated one), logs continue from the last line. If reading fails with an error, the viewer offers to retry.
- A container writing more than 2000 lines per second does not choke the browser; the excess is skipped and counted.
- The viewer keeps the last 10,000 lines and draws only the visible ones. It detects the level of each line (`ERROR`, `level=warn`, `"level":"error"`, `[error]`, pino's numeric levels) to filter by warnings or errors, searches ignoring case and strips ANSI color codes.
- Scrolling up pauses auto-scroll (meanwhile it keeps up to 50,000 lines so what you are reading is not dropped); the side button returns to the end. Tapping a line shows it whole, with the full date and indented JSON.

## Hardware and metrics

The agent takes a sample every 15 seconds and the hub stores each one (only once, even if asked for twice) as time series in its database.

- **Hardware** (`/hardware`): one host at a time, with a tab per host (`/hardware?host=pve`). At the top, current CPU, RAM, swap, load (over the number of threads) and highest temperature, each with its bar; charts of CPU, memory, network (per interface), disks (reads and writes per whole disk) and hwmon temperatures, with one chart per sensor group (processor, graphics card, memory, disks and motherboard; up to eight lines each, the hottest ones if there are more); space on each file system; disk SMART; on a Proxmox host, its LXCs and VMs with their CPU and RAM; and the containers using the most memory, linked to their service.
- **Hardware edit mode** (the "Edit" switch): tiles and charts are reordered by dragging, and any tile, chart or section (Storage, LXCs and VMs, Containers) can be hidden with the eye. It applies per host and is stored in the hub's database; hidden items look dimmed while editing, so you can bring them back. "Show first" pins the entry host, which goes first in the tabs and opens with `/hardware`.
- Tiles, file systems, disks and LXCs/VMs are the same card: icon, title and state on top (the state as on the home page), a big number, a bar (empty if it does not apply) and a line of detail. Tiles left alone on their row are centered; storage and LXC/VM cards and charts left alone take the full width.
- A chart has at most eight lines, one per color of a fixed palette validated for color blindness (with its own shades for the dark theme). The legend shows the last value of each line and, on hover, the value at that moment.
- **Metrics** (tab on a Docker service page, `/metrics/<id>`): CPU, memory, network and disk per container, one line per replica. The numbers are those of `docker stats`: CPU as a percentage of one core (200 % is two full cores) and memory without the inactive file cache.
- Charts are [uPlot](https://github.com/leeoniya/uPlot); the range (1 h to 1 year) is picked at the top, applies to the whole page and is remembered by the browser. They refresh every minute. A gap in the data (agent down) breaks the line instead of joining the ends. `GET /data/metrics?range=24h&key=…` returns the data, with a session.
- Samples are gathered in memory and written once a minute, at three resolutions: 1 minute (kept 26 hours), 10 minutes (15 days) and 1 hour (400 days; 90 for containers, which are many more series). Up to 24 h is drawn per minute, 7 days every 10 minutes and longer ranges per hour; each point is the average of the interval (the maximum is stored too).
- The network interfaces Docker and Proxmox create for each container or guest (`veth`, `tap`, `fwbr`, `docker0`, `br-…`) are not shown, since they come and go and their traffic already crosses the physical interface or the main bridge. File systems are the on-disk ones (ext4, xfs, btrfs, zfs…), one per device. Two sensors with the same chip and name (two identical RAM modules) get " (2)".
- **Proxmox storage** (`--proxmox`): the shared spaces (LVM-thin, ZFS) show their size, what is really used and what is assigned to VMs and LXCs; each physical disk shows its capacity and, if it was passed through whole, to which VM. Inside that VM, a disk that really is virtual is marked as such (the VM is recognized by its name).
- **SMART** (`--smart`, as root): `smartctl -n standby` every 10 minutes, so a sleeping disk is not woken up to be read. It shows the self-assessment, temperature, power-on hours and reallocated, pending and uncorrectable sectors (on NVMe, media errors); a disk with bad sectors shows as degraded even if the self-assessment passes. A VM cannot see the SMART of physical disks; the agent on the Proxmox host reads it.
- **Installed RAM**: it goes under the CPU model in the host's header, on one line with the size, brand, type, speed, latency and slots in use (`2 × 16 GB Kingston DDR4-2666 CL16 · 2 of 4 slots`). A module that runs slower than its rated speed also says the speed it runs at. The motherboard declares this data (SMBIOS) and the agent reads it from udev, without root. The latency is the one in the part number (`C16`), and it is left out when the part number does not carry it. A VM or an LXC of a Proxmox host that is also in Maestro shows where it runs instead (`VM 100 on pve`, linked to that tab), because the CPU and the RAM belong to the physical host. It is matched by name: the guest's name in Proxmox has to be its hostname or its name in `maestro.yaml`. Without a match, the header keeps the CPU model.

## Discovered

The agent reads loaded systemd services and timers over D-Bus (the system bus, which allows reading without root) and, with `--proxmox` on a Proxmox host, LXCs and VMs with `pvesh` every 30 seconds. Everything goes to the tray (`/discovered`), by host, with failures first and a filter.

- **State**: stopping is not failing. An `active` service is up; `failed` is down with the reason (`failed (exit 1)`); `inactive` is **stopped** (hollow grey dot), not down, since many system units run once and stay that way; starting or stopping is no data. A timer is judged by how the last run of the service it triggers ended (`last run failed (exit 1)`) and is stopped if the timer itself is not active. A running LXC or VM is up, a powered-off one is stopped and a paused one degraded. A script with a timer (Restic) is watched this way; a push check on the same unit declared in the file also tells you if it stops running.
- **Show** turns it into one more service on the home page: you can rename, move and sort it like any card, its state changes are stored and it has its own page (`/services/found:<host>/<type>/<name>`, for instance `found:vm/timer/restic-backup.timer` or `found:pve/lxc/102`; LXCs and VMs are named by VMID, which does not change). "Back to the tray" (or "Hide") takes it off.
- **A failing unit alerts even if it is not on the home page**: a counter at the top of the home page links to the tray. Stopped ones do not alert.
- A unit declared in the file (`unit` and `host` under `services`) takes its state from the same place; if the agent answers and does not have it, it shows as down ("does not exist on the host"). It is not duplicated: the card is the one from the file (with its checks, for instance a push), and its row in the tray leads to it and says "In the file" instead of "Show". If it had already been shown from the tray, the history of that card stays on its old page.

## Checks and state

Checks run in the hub, each in its own goroutine. A service has at most one of each kind:

- **HTTP**: a `GET` to the URL. Any 2xx passes, or the `expect` code. It follows up to 10 redirects unless `redirects: false` (then the 3xx is the answer). It opens a new connection every time and ignores the environment's proxy. Over HTTPS it records the certificate's expiry date.
- **TCP**: connects to `host:port` and closes.
- **DNS**: asks the server in `resolver` (`host` or `host:port`, 53 by default; without `resolver`, the hub's own) for the name in `dns`, and passes if it returns at least one address. It is Uptime Kuma's DNS monitor: it sees that the server answers, not just that the process runs or the port accepts connections. File only, no label.
- **Push**: a script calls it when it finishes fine, with `curl https://<maestro>/push/<token>` (GET or POST, no login). If it does not arrive within `interval` plus 10 %, it fails, and keeps failing once per interval while it is missing. It understands the parameters of an Uptime Kuma push: with `?status=down&msg=<reason>` the script says it ran and failed, and the service goes down with that reason (one line, up to 200 characters); any other `status` means success, and `ping` is ignored. A script that reported to Kuma moves to Maestro by changing only the URL. After a hub restart, the deadline counts from the last stored push. The route answers `ok` whether the token exists or not, so it cannot be used as an oracle; unknown tokens are logged.

By default, every 60 s with a 10 s timeout. The timeout never exceeds the interval. Checks leave from the hub's container; in the example deployment it is on `caddy_net`, so `http://jellyfin:8096` resolves through Docker's DNS if the service is on that network (as with Uptime Kuma).

The state of a service:

| State | When |
|---|---|
| Down | a container is not running; an HTTP, TCP or DNS check failed 3 times in a row (like Uptime Kuma with 3 retries); a push did not arrive or reported a failure |
| Degraded | a container is `unhealthy` or restarted less than 10 minutes ago; a check failed fewer than 3 times; a certificate expires in less than 14 days |
| No data | the agent of its host does not answer and there are no check results; a container is `starting`; a service of your own whose checks have not run yet |
| Stopped | a systemd unit, an LXC or a VM that is off; a stack that is down; a container that can be off (see below) |
| Up | none of the above |

**Services that can be off.** Some containers are switched on and off by a script or by hand, such as a game server, a local AI model or a recorder that only runs while its camera is plugged in. With "Can be off" in the menu of a service, or of a stack to mark all of its services, `maestro.on_demand: "true"` or `on_demand: true` in the file, stopping it leaves it as Stopped, without an alert, and its checks wait until it is back. It still goes Down if it crashes, cannot start or does not answer while running. Maestro tells the two apart by whether someone asked for the stop and by the restart policy: with `restart: unless-stopped` or `always`, Docker brings back a container that crashed, so one that stays stopped was stopped on purpose. With any other policy, an unseen stop counts as intended if the exit code is 0, 130 or 143. If a script does the switching, leave the option off in its own container, so you know when it goes down.

Every state change is stored with its reason (`check http failing: timeout (10s)`, `jellyfin stopped (exit 137)`, `responding again`). Lacking data is not a change: if the agent stops answering and comes back with everything the same, nothing is recorded. A restart is a new start time on a container that was running; if it was stopped, bringing it up again is a start and does not count. Docker clears the exit code on start, so the agent listens to Docker's `die` events and sends the last exit code of each container, which is how the reason says `restarted (exit 137)`. When the hub starts, a container that ended and started again within a minute counts as restarted even if the hub did not see it.

Results are kept for 7 days; after that, hourly summaries (count, successes and average latency) for a year. Compaction runs every hour. The database is created with `600` permissions, and one with looser permissions is tightened when opened.

On the service page, each check shows its last result, latency, certificate, availability over the last 24 hours and one bar per half hour. It refreshes every minute; the status light, containers and reasons every 15 seconds. The availability of a push is measured by time: each call covers its interval plus the grace period, and what counts is the part of the day that was covered. The Activity tab interleaves state changes with log lines; a service without logs (external) shows the list. Times are shown in the browser's time zone.

## Notifications and alarms

The bell in the sidebar (Alerts, on a phone) gathers what is wrong now (active alarms, services that are down and proposals waiting) and, below it, what happened in the last 30 days: resolved alarms, past outages and answered proposals. The alerts switch of a service is only for Telegram; a hidden service without it stays out of the bell. The badge counts what you have not read, and opening it marks it as read.

Alarms come from the agents' samples. A **warning** stays in the bell; a **critical** one also goes to Telegram, once when it opens and again when it clears.

| Signal | Warning | Critical | Clears below |
|---|---|---|---|
| CPU or board temperature (hottest sensor) | 80 °C, 5 min | 90 °C, 2 min | 75 °C |
| Disk temperature (SMART, every 10 min) | 60 °C, two readings in a row | 70 °C, two readings in a row | 55 °C |
| Memory | 90 %, 10 min | 95 %, 10 min | 85 % |
| Space on a file system | 90 % | 95 % | 88 % |
| SMART self-assessment | | failed | when it passes again |
| Agent not answering | | 3 min | when it answers |

Bad sectors alert when the counter goes up, not by its value: reallocated ones give a warning, pending or uncorrectable ones a critical alarm. With an agent not answering, the other alarms of that host stay as they were until there is data, marked as last known data. The same happens when the agent answers but its samples stop advancing for over a minute, and Hardware then shows the host with "Stale data".

### Personal computers

A host with `personal: true` is a computer that gets switched off, suspended and pushed hard on purpose. It differs from a server in this:

- When it does not answer there is no alarm and the home page reports no problem. Hardware shows it as "Off or offline", with the time of its last data, or as "On, agent not responding" if the machine rejects the connection.
- While it is off, the alarms it left open are listed in gray and do not color the bell.
- There is no memory alarm.
- Each temperature sensor is measured against the critical limit it declares (`tempN_crit`), with a warning 10 °C below it for 10 minutes and a critical alarm on reaching it for 2. A sensor that publishes none gets 105 °C.
- An NVMe disk that publishes its limit follows that rule instead of the disk temperature one.
- The alarms of its temperature sensors (CPU, graphics card, memory, board and NVMe) stay in the bell and do not go to Telegram.

Disk space, SMART, bad sectors and the temperature of other disks alert as on a server, removable drives included: a full USB stick goes to Telegram, and unplugging it closes the alarm. The limits come from the agent, so it has to be as recent as the hub; an older one makes every sensor use 105 °C.

## Telegram alerts

With `telegram:` in `maestro.yaml`, the hub tells you when a service goes **Down** and when it leaves Down, like Uptime Kuma. A container that Docker could not start, for example because its port is taken, counts as Down and the alert says why. Degraded (a failed check, a restart) does not alert, and neither does running out of data: if an agent stops answering, its services move to No data without an alert (the checks, which run in the hub, cover that).

```
🔴 Immich stopped responding
🕗 14:32 · 💬 check http failing: timeout (10s)
🔗 Open in Maestro
```

The message is Telegram HTML (with outside content escaped), saying "went down" or "stopped responding" depending on the reason, the time of the change in the process's zone (`TZ` in the hub's compose; without it, UTC) and a link to the service page if `public_url` is set. A service in a stack is named with its project: `immich-server (immich)`. If Telegram rejects the HTML, the same text goes unformatted. If the network, a 429 or a 5xx get in the way, it retries after 10 s, 30 s, 1, 5, 10 and 30 min (or whatever Telegram asks); a wrong token or chat is not retried and is logged, without the token or the chat.

Who gets to alert, from highest to lowest priority: `alert` in `maestro.yaml`; "Alert via Telegram" / "Stop alerting" in a card's three-dot menu (on a stack's card it changes all its services except the ones fixed by the file); the `maestro.alert` label; and by default, services with checks, systemd units declared in the file and discovered items shown on the home page. A hidden service still alerts; an ignored one does not exist.

```sh
# Sends a test message to every chat:
docker compose run --rm hub telegram-test --config /config/maestro.yaml
```

## Compose tab

`/stacks/<host>/<project>`, linked from the page of every compose service. It is named by stack rather than by service because after a `down` the stack has no containers or services, and you must be able to bring it up again; the agent still finds it at `<stacks-dir>/<project>/compose.yml`.

**Stacks that are down**: the agent lists the stacks in `--stacks-dir` with their services (`docker compose config`, cached until the file changes), and the ones with no containers stay on the home page, in their group, as Stopped with the reason "stack is down" and a Start button (`up -d`) instead of Open. They do not alert, unless a check in `maestro.yaml` fails, in which case they go down and alert like any other.

- **Editor** with YAML and `.env` highlighting, indentation, folding and find and replace (`Ctrl+F`). `Ctrl+S` saves. Leaving the page or the browser with unsaved changes asks first.
- **While you edit**, after a second without typing, the file is checked with the same validation (nothing is written). Problems are underlined on their line, with a dot in the margin, and listed below the editor with a plain explanation and compose's original message. They are errors (red: compose rejects the file) or warnings (amber: compose accepts it, but something will not work as it looks, such as a variable missing from `.env` that ends up empty, or a `$` inside a password, which compose reads as a variable and must be written `$$`). Indentation tabs in pasted text are turned into spaces.
- **Saving** first validates with `docker compose config` on a temporary copy next to the file (so relative paths resolve the same way). If it fails, nothing is written and the errors stay marked in the editor. If it passes, you see the diff, with warnings if any, and confirm.
- The write is atomic (a temporary file in the same folder and a `rename`) and keeps permissions and owner; a new `.env` is created with `0600`. If the file changed on disk since the page was opened, it is not overwritten and you are told.
- After writing, if the folder belongs to a git repository and the file is not ignored, **only that file** is committed (never a `.env`, ignored or not), with the author from `--git-author`. No push. Without a repository, or with the file in `.gitignore` (the usual case for `.env`), it is saved anyway and you are told.
- **Actions**: `up` (`up -d`), `down` (asks for confirmation), `restart` and `pull`, on the whole stack. The output streams live into the same viewer as the logs. There is one operation per stack at a time; another action or a save in the meantime is rejected.
- An action is not cut off if the page is closed, since a half-done `up` leaves the stack broken. The hub keeps reading the output and stores it for an hour; coming back to the page within the next 10 minutes shows it.
- `docker compose` runs with the agent's environment minus the `MAESTRO_*` variables, so the token is out of reach of interpolation.

## AI report

A Markdown summary of a service, to paste into an AI agent or for an agent to request on its own: what it is and where it lives, its state with reasons, each container (image, state, health, exit code, start and restarts), the checks of the last 24 hours (last result, availability, certificate expiry and last 10 failures), state changes, the last 200 log lines of each container with errors (`E`) and warnings (`W`) marked, and the `compose.yml` and `.env`.

- On the service page, **Copy report** copies it to the clipboard. If the browser does not allow it (no clipboard without HTTPS), it shows it in a dialog to copy by hand.
- `GET /api/services/<id>/report` returns the same text. It needs a session or the API token (`api_token` in `maestro.yaml`, at least 32 characters, from a variable); without either it answers 401:

```sh
curl -H "Authorization: Bearer $MAESTRO_API_TOKEN" https://<maestro>/api/services/media-stack/jellyfin/report
```

**Secrets are always redacted** (there is no unredacted mode, since the report is meant to leave the server; the real value is visible in the Compose tab, with a session). They are replaced with `[redacted]`:

- in `.env`, the value of every variable whose name looks like a secret: it contains `password`, `passwd`, `passphrase`, `secret`, `token`, `credential`, `private` or `apikey`, or has a word `pass`, `pwd`, `pw`, `key`, `auth` or `salt` (`DB_PASS`, `homepage.widget.key`, `apiKey`). Those ending in `_FILE` are paths and stay. `true`, `false`, `yes`, `no`, `0` and `1` stay too (`WEBUI_AUTH=true` hides nothing);
- in compose, the same for `KEY: value` and `- KEY=value` (a whole `|` block), unless the value is only a reference (`${VAR}`, `${VAR:?message}`), which reveals nothing; and the default in `${VAR:-default}` if the variable looks secret or is redacted in `.env`;
- across the whole report (compose, logs, reasons, check URLs): every redacted value of `.env` and compose (4 characters or more; a common word that also shows up elsewhere in the compose file, such as the name of the service, stays) wherever it shows up, the password in `scheme://user:password@` and the user in `scheme://token@`, query parameters with secret names, `Bearer` and `Basic` tokens, `password=…` and `"token":"…"` assignments, arguments (`--password …`, on one line or as list items), cookies and any JWT.

Redaction errs on the side of covering: `cache key: users:42` or `10-vnc-password.sh: executing` get redacted too. It was tested against the compose files, `.env` files and last 200 log lines of every stack on a real server, with no value slipping through.

## AI agents (MCP)

An AI agent such as Claude Code can connect to Maestro, read the report of a failing service and propose the fix. You get an alert, read the change as a diff and approve or reject it. If you approve, Maestro applies it, checks that the service recovers and, if it does not, offers to go back.

To turn it on, set `mcp_token` in `maestro.yaml` with a variable (at least 32 characters, different from `api_token`) and connect the agent:

```sh
claude mcp add --transport http maestro https://<maestro>/mcp --header "Authorization: Bearer $MAESTRO_MCP_TOKEN"
```

Without `mcp_token`, `/mcp` does not exist.

Maestro calls no model on its own. When a service is down or degraded, its page has **Ask for a fix** instead of **Copy report**. Without a helper, it copies a request that names the service and how the last attempt ended, and you paste it into your agent, where you can change it before sending it. After a rejection or a fix that did not work, the page of the proposal has the same button.

### Helper: one click

`maestro helper` runs your agent for you. It knows Claude Code, Codex and Antigravity (`agy`), and you choose which one in Settings among those installed. Install it on the machine where the agent is installed and signed in (it can be the server itself), with the same binary and the same token:

```sh
MAESTRO_MCP_TOKEN=… maestro helper -url https://<maestro> -install
loginctl enable-linger
```

It becomes a systemd user service that connects to the hub and waits, so it opens no port. **Ask for a fix** then runs the agent once, and the proposal shows up to be approved; if the agent sends none, the page shows what it answered. The run gets the Maestro tools and no way to use your shell or files, and approving still takes you and your password. It uses your own sign-in and counts against your plan; Maestro never sees those credentials.

| Agent | How the run is limited | Tried on |
|---|---|---|
| Claude Code | no built-in tools, no other MCP servers, none of your settings or hooks | 2.1.358 |
| Codex | shell, web and apps turned off, read-only sandbox, your config ignored | 0.178.0 |
| Antigravity | its own temporary home with commands, files and URLs denied | 1.6.4, signed in through the system keyring |

`-model` picks the Claude Code model (`sonnet` by default), `-language es` translates its messages, and `maestro helper -uninstall` removes it. Another agent can take the place of these with `-- command args…`: it gets the request on stdin and the MCP address and token in `MAESTRO_MCP_URL` and `MAESTRO_MCP_TOKEN`, and limiting what it can do is then up to you.

For instructions that apply to every request, `maestro.yaml` takes an optional `mcp_instructions`, which the agent receives when it connects:

```yaml
mcp_instructions: |
  Never change published ports.
  Explain the cause in one short paragraph.
```

| Tool | What it does |
| --- | --- |
| `list_services` | services with their state and reason |
| `get_service_report` | the AI report of one service, with the secrets redacted; `log_lines` and `log_search` read further back in the logs |
| `propose_change` | text replacements in the `compose.yml` of a stack |
| `propose_action` | `up` or `restart` on a stack |
| `get_proposal` | what happened to a proposal |

- **The agent cannot apply anything.** Its token only opens `/mcp`. Approving and undoing need your session and, 15 minutes after you last typed it, your password.
- **It cannot touch secrets.** A line with a redacted value cannot be edited, nor can the `.env`. If the fix is there, the agent says so and you make it by hand. `include`, `env_file`, `label_file` and `extends` from another file cannot be added or changed, because validating them would read files of the host.
- **The report fits in one answer.** Repeated log lines are grouped, very long ones are cut and the oldest are left out past 40,000 characters; the `compose.yml` is always whole. It includes the error Docker gave if a container could not start, the output of the last command if it failed, and the last five proposals of the stack, so the agent does not repeat one.
- **The proposal shows the risk**: containers with access to the host or to a GPU, new mounts, ports, images, commands, volumes and networks from outside the stack, secrets used in a new place, health checks and `maestro.*` labels, and protections that are removed (`user`, `read_only`, `cap_drop`, `healthcheck`). Any other key that is not on a short list of harmless ones is shown with its value. The reason and the evidence are the agent's own words and are labeled as such, since a log can carry text meant to mislead it. Maestro looks for each line of the evidence in the reports of the stack and shows the ones it did not find.
- **Rejecting** takes an optional reason, which the agent reads before proposing again.
- **Applying** follows the path of the Compose tab: validation, atomic write, commit and `up -d`, with the output live. If the `compose.yml` or the `.env` changed after the proposal, the proposal expires. If the hub restarts halfway, it picks up where it was, except for a `restart`, which is marked as failed because there is no way to know if it ran; after 35 minutes it stops and says so.
- **Checking** waits until the service, and those of its stack that were up, stay healthy for 45 seconds, with check results from after the change. The checks run as soon as the containers are up, without waiting for their turn. After 5 minutes it is marked as not recovered.
- **Undo** puts the previous `compose.yml` back and runs `up -d`. It does not recover data: if the new version migrated a database, restore the backup.
- The stack where Maestro itself runs takes no proposals.
- There is one open proposal per stack, 20 in total, and 30 attempts per hour. One that nobody answers expires after 3 days, and finished ones are kept for 90 days.

Proposals are in "Settings", in the alerts and on the page of the service. With Telegram on, the message carries the service and the link, without the agent's text.

`dev/banco-mcp/banco.py` runs an agent against a set of stacks broken on purpose and counts how many it fixes.

## Language

Maestro starts in English. The language option in "Settings" (at the bottom of the sidebar; under "More" on a phone) switches the interface, Telegram alerts, the AI report and the agents' messages, and the choice is stored in the hub. You can also fix it in `maestro.yaml`, which disables the choice:

```yaml
language: es # en (default) or es
```

History and alerts already stored keep the language they were written in. The program's logs and the command-line help are in English.

## Configuration

What can be discovered is not configured: every container shows up on its own. The usual settings are made from the interface (see "Home page"); a service can also be tuned with labels in its `compose.yml` or with the hub's `maestro.yaml`. Priority, from highest to lowest: `maestro.yaml`, the interface, `maestro.*` labels, `homepage.*` labels and compose names. Existing Homepage labels are used without migrating anything.

### Identity of a service

A compose service is identified as `<project>/<service>`, for instance `media-stack/jellyfin` or `immich/database`. Replicas of one compose service are a single service. A container without compose is identified by its name.

### Labels

| Label | What it does | Homepage equivalent | If missing |
|---|---|---|---|
| `maestro.name` | visible name | `homepage.name` | compose service |
| `maestro.group` | home page group | `homepage.group` | compose project |
| `maestro.icon` | icon | `homepage.icon` | generic |
| `maestro.url` | "Open" link | `homepage.href` | no link |
| `maestro.description` | text under the name | `homepage.description` | container image |
| `maestro.check.http` | URL of an HTTP check | | no check |
| `maestro.check.http.expect` | expected HTTP code | | any 2xx |
| `maestro.check.http.redirects` | `false`: do not follow redirects | | follows them |
| `maestro.check.tcp` | `host:port` of a TCP check | | no check |
| `maestro.check.interval` | how often, Go duration (`30s`, `5m`) | | `60s` |
| `maestro.check.timeout` | how long to wait for the answer | | `10s` |
| `maestro.alert` | `true`/`false`: alert by Telegram (see "Telegram alerts") | | `true` if it has checks |
| `maestro.ignore` | `true`: neither show nor watch it | | shown |
| `maestro.on_demand` | `true`: it can be off without counting as down | | stopped is down |
| `maestro.separate` | `true`: its own card, outside its stack's | | in the stack's card |

An unknown `maestro.*` key or an invalid value is ignored and logged once. The push check has no label, since its token is a secret and goes in `maestro.yaml`.

### `maestro.yaml`

See [`maestro.example.yaml`](maestro.example.yaml). It has these keys and sections:

- `language`: optional, `en` or `es` (see "Language").
- `api_token`: optional, the token to call the API without a session (see "AI report").
- `mcp_token`: optional, turns on the MCP server at `/mcp` (see "AI agents (MCP)").
- `mcp_instructions`: optional, your own instructions for that agent, up to 2000 characters. No secrets: the agent reads them.
- `telegram`: optional, the alerts bot: `token` (the one from BotFather), `chat` (one or more `chat_id` separated by spaces or commas, like the `TELEGRAM_CHATID` of a `notify.sh`; negative in groups and channels) and `api` (optional, your own Bot API server). Token and chat go in `${...}` variables.
- `public_url`: optional, the address of the hub from outside (`https://maestro.example.org`), for the links in alerts.
- `hosts`: each host with an agent, with `agent` (URL) and `token`, and optionally `cert_sha256`, the fingerprint of the agent's certificate (see "HTTPS between hub and agent"), and `personal: true` for an everyday computer (see "Personal computers").
- `services`: a `<project>/<service>` key overrides values of a discovered service; a key without `/` declares one of your own, which is a systemd unit if it has `unit` (and then needs `host`) or an external service if not.
- `stacks`: with a `<host>/<project>` key, `name`, `group` and `hidden` of a stack's card. The host has to be in `hosts`.
- `groups`: list with the order of the home page groups. "Other" is left out, since it always goes last.

| Key of a service | Type | Where it applies |
|---|---|---|
| `name`, `group`, `icon`, `url`, `description` | text | all |
| `check` | `{http, expect, redirects, tcp, dns, resolver, push, interval, timeout}` (see below) | all |
| `alert`, `ignore` | `true`/`false` | all |
| `separate` | `true`/`false` | compose services |
| `on_demand` | `true`/`false` | compose services |
| `hidden` | `true`: not shown on the home page; `false`: cannot be hidden from the interface | all |
| `host` | name of a host in `hosts` | your own only |
| `unit` | systemd unit | your own only |

`check` takes at least one of `http` (URL), `tcp` (`host:port`), `dns` (a name, with an optional `resolver`) or `push` (token, at least 16 characters and different in each service), and optionally `expect` and `redirects` (for `http`) and `interval` and `timeout` (Go durations, for all of the service's checks). For a push, `interval` is how often the call has to arrive. A `check` in the file replaces the ones from labels.

An unknown key is a startup error, and so is a `${VAR}` variable that is not in the environment. Secrets always go in variables, never written in the file. Inside a brace map (`{ ... }`), the variable goes in quotes: `token: "${MAESTRO_TOKEN_VM}"`.

## Deployment

`deploy/compose.yml` is an example with both containers on the same host:

- `hub` on the proxy's network (for instance `caddy_net`), without the Docker socket.
- `agent` with `network_mode: host`, the socket mounted and the host's `docker` group through `group_add`, the system D-Bus socket (for systemd), the host root at `/hostfs` read-only (for disk space) and the stacks folder mounted **at the same path as on the host**, because compose labels give the host path and `docker compose` hands bind mount paths to the daemon as they are. It runs with the uid and gid of the folder's owner (`user:`), so what it writes and commits belongs to them.

They are two images from one `Dockerfile`: the hub (the default, `distroless/static`) and the agent (`--target agent`, Alpine with the Docker CLI, the compose plugin and git). Both run as an unprivileged user, with a read-only file system and no capabilities.

While there is no user, the login screen offers to create the first one (name, a password of 12 characters or more, twice) and signs you in; once it exists, that screen disappears and `/setup` refuses. Creation is atomic, so of two simultaneous requests one wins, and it is logged with the IP. Until then, anyone who reaches the page can do it, so create it right after the first deployment. You can also create it, or change the password, from the terminal:

```sh
docker compose run --rm hub passwd --db /data/maestro.db --user <user>
```

### Agent on a host without Docker (LXC, Proxmox)

The binary is static: copy it to the host and run it as a systemd service, without Docker. [`deploy/maestro-agent.service`](deploy/maestro-agent.service) is the unit, with instructions at the top. The agent's options:

| Option | Default | What it does |
|---|---|---|
| `--listen` | `127.0.0.1:9101` | where it listens |
| `--tls-cert`, `--tls-key` | | certificate and private key (PEM) to serve over HTTPS |
| `--docker` | `true` | reads Docker (containers, logs, stats and stacks); `false` on a host without Docker |
| `--stacks-dir`, `--git-author` | | compose stacks (needs Docker) |
| `--systemd` | `true` | services and timers over the system bus; in a container, mount `/run/dbus/system_bus_socket` |
| `--proxmox` | `false` | LXCs and VMs with `pvesh` (on the Proxmox host, as root) |
| `--smart` | `false` | SMART with `smartctl` (as root) |
| `--vigilar`, `--vigilar-ip` | | hub URL to watch every minute from this host; alerts over Telegram (`MAESTRO_TELEGRAM_TOKEN` and `MAESTRO_TELEGRAM_CHAT`) if it stops answering and when it returns. `--vigilar-ip` connects to an `ip:port` other than the DNS one |
| `--hostfs` | | in a container, where the host root is mounted (`/:/hostfs:ro`): file systems are looked up there |
| `--proc`, `--sys` | `/proc`, `/sys` | where the host is read from. In a container with `network_mode: host`, its own `/proc` already gives the host's CPU, memory, disks and network |

In an LXC, the agent detects it and leaves out load, temperatures and disk reads and writes, because an LXC shares the Proxmox kernel and those numbers are the host's (lxcfs separates CPU, memory and uptime, but not load unless it runs with `-l`). CPU, RAM, swap, network and the LXC's space remain. A VM has its own kernel and sends everything of its own, except temperatures and SMART, which belong to the hardware and show up on the Proxmox.

If the hub's machine goes down, the hub goes with it and alerts nothing. That is what `--vigilar` on another machine's agent is for (in my case, the Proxmox host running the hub's VM): it requests the URL every minute and, after three failures in a row (or a 5xx, which is Caddy saying the hub is not there), sends a Telegram message, and another one when it answers again. It does not cover the Proxmox itself going down.

The token always goes in `MAESTRO_AGENT_TOKEN` (not in a flag, which would show in `ps`). On the hub, each host is an entry under `hosts:` with the URL and the token.

### HTTPS between hub and agent

Over `http://`, the token crosses the network in the clear. On the hub's own machine, have the agent listen on the gateway of the proxy's Docker network (`docker network inspect caddy_net`), so nothing goes out to the LAN. On another host, give the agent a self-signed certificate:

```sh
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 3650 \
  -subj /CN=maestro-agent -keyout /etc/maestro/agent.key -out /etc/maestro/agent.crt
openssl x509 -in /etc/maestro/agent.crt -noout -fingerprint -sha256
```

Start it with `--tls-cert` and `--tls-key`, and in `maestro.yaml` use an `https://` URL and that fingerprint as `cert_sha256`. The hub accepts that certificate and no other, without looking at its name or expiry.

## Security

- Login since the first version, with a limit of 10 failed attempts every 15 minutes per IP, simultaneous ones included (the connection's, or the last one in `X-Forwarded-For` if the request comes from a proxy named with `--trusted-proxy`).
- `Content-Security-Policy`: JavaScript comes only from `/static`, with nothing inline and no `eval`. Passwords are stored as argon2id hashes. The session is a random token in an `HttpOnly`, `Secure`, `SameSite=Lax` cookie, and the database keeps only its hash. It lasts 30 days, or 7 without use.
- Saving a file of a stack or running an action asks for the password again if it was not typed in the last 15 minutes, so a stolen cookie is not enough to run something on the host.
- Cross-origin POSTs are rejected with `http.CrossOriginProtection`.
- The agent is not published and requires a Bearer token. The token is compared in constant time and never shown in logs.
- Mounting the socket `:ro` does not make the Docker API read-only. The agent brings stacks up and down and edits their compose files, so whoever controls the agent (or the hub, which holds its token) has the equivalent of root on that host. Hence the login, the unpublished agent and access only behind the proxy.
- The agent only reads and writes a project's `compose.yml` and `.env`, and only inside `--stacks-dir`: a path that resolves outside it after following symlinks is rejected.
- A containerized agent mounts the host root read-only to measure disk space. It reads what its user can read, nothing more, and with the Docker socket it could already do much more.
- The agent on a Proxmox host runs as root (`pvesh` and `smartctl` require it) and only reads; without Docker it edits and starts nothing.
- The `.env` travels from the agent to the browser to be edited; it holds secrets, so that page exists only with a session.
- The AI report is always redacted. With the API token it can be requested without a session; the token is compared in constant time and a wrong one is logged with the IP.
- Log lines are inserted as text, never as HTML, so a container cannot put markup into the page.
- `/push/<token>` asks for no login, since the token is the credential. It is compared in constant time against every token, without stopping at the first, and the answer is the same whether it exists or not. The token travels in the URL, so it ends up in the proxy's access log if that is enabled. In Caddy, `format filter { request>uri regexp /push/[^?]+ /push/REDACTED }` inside `log` keeps it out.

## License

MIT (`LICENSE`). Embedded third-party material, with its licenses, is listed in `THIRD_PARTY.md`.
