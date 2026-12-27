package hub

import (
	"cmp"
	"fmt"
	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
	"slices"
	"strings"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/catalog"
	"github.com/ImJustDoingMyPart/maestro/internal/config"
	"github.com/ImJustDoingMyPart/maestro/internal/status"
)

// Claves de lo que se puede ocultar: un servicio o un stack entero. Lo
// descubierto que se muestra usa su propia clave ("found:…"), que es
// también su ID.
func serviceKey(id string) string {
	if isFound(id) {
		return id
	}
	return "service:" + id
}
func stackKey(host, project string) string       { return "stack:" + host + "/" + project }
func stackHideLabel(host, project string) string { return project + " (" + host + ")" }

// memberRow es un servicio dentro de la tarjeta de un stack.
type memberRow struct {
	Href       string `json:"href"`
	Name       string `json:"name"`
	Key        string `json:"key"`        // para ocultarlo o cambiarle el nombre
	NameLocked bool   `json:"nameLocked"` // el nombre viene del archivo: no se cambia desde acá
	// SeparateLocked: separate viene del archivo, no se saca desde acá.
	SeparateLocked bool `json:"separateLocked"`
	HiddenLocked   bool `json:"hiddenLocked"` // hidden viene del archivo
	// Alert: avisa por Telegram. AlertLocked: eso viene del archivo.
	Alert       bool `json:"alert"`
	AlertLocked bool `json:"alertLocked"`
	// OnDemand: puede estar apagado. OnDemandLocked: eso viene del archivo.
	OnDemand       bool   `json:"onDemand"`
	OnDemandLocked bool   `json:"onDemandLocked"`
	State          State  `json:"state"`
	Reason         string `json:"reason"`
}

// stateRank ordena los estados de peor a mejor, para el semáforo de un
// stack: el peor de sus servicios.
func stateRank(s status.State) int {
	switch s {
	case status.Down:
		return 4
	case status.Degraded:
		return 3
	case status.Stopped:
		return 2
	case status.Unknown:
		return 1
	default:
		return 0
	}
}

// uiPrefs es la configuración de la portada hecha desde la interfaz. Las
// claves son las de ocultar: "service:<id>" o "stack:<host>/<proyecto>".
type uiPrefs struct {
	Hidden map[string]time.Time
	Names  map[string]string
	// Groups es el grupo de cada tarjeta ("" es "Otros"); una clave que no
	// está deja el de los labels.
	Groups map[string]string
	// GroupOrder son los grupos que conoce la interfaz, en orden. Pueden
	// estar vacíos.
	GroupOrder []string
	// CardOrder es la posición de las tarjetas ordenadas a mano dentro de
	// su grupo.
	CardOrder map[string]int
	// Separate saca (true) o devuelve (false) un servicio de la tarjeta de
	// su stack, salvo que el archivo diga otra cosa.
	Separate map[string]bool
	// Shown es lo descubierto que se pasó a la portada, por clave.
	Shown map[string]bool
	// Alerts prende (true) o apaga (false) los avisos de un servicio,
	// salvo que el archivo diga otra cosa.
	Alerts map[string]bool
	// OnDemand son los servicios que pueden estar apagados (true) o no
	// (false), salvo que el archivo diga otra cosa.
	OnDemand map[string]bool

	// FileStacks y FileGroups son las secciones stacks: y groups: de
	// maestro.yaml: ganan a lo de la interfaz.
	FileStacks map[string]config.Stack
	FileGroups []string
}

// groupOrder es el orden de los grupos: el del archivo si lo fija (con los
// de la interfaz que no nombra después) y si no, el de la interfaz.
func (p uiPrefs) groupOrder() []string {
	if len(p.FileGroups) == 0 {
		return p.GroupOrder
	}
	out := slices.Clone(p.FileGroups)
	for _, g := range p.GroupOrder {
		if !slices.Contains(out, g) {
			out = append(out, g)
		}
	}
	return out
}

// otros es el nombre del grupo de las tarjetas sin grupo.
func otros() string { return i18n.T("Other", "Otros") }

// buildGroups arma la portada: las tarjetas por grupo, sin las ocultas, y
// cuántas cosas que existen están ocultas.
//
// Un proyecto de compose con más de un servicio visible (y sin Separate)
// es una sola tarjeta. Toma nombre, grupo, descripción y link del servicio
// que tiene link, si hay uno solo; si no, el nombre del proyecto y el grupo
// de stackGroup. Su semáforo es el peor de sus servicios, con el motivo de
// ese servicio.
//
// El grupo de una tarjeta es el de la interfaz (p.Groups) salvo que venga
// del archivo. Los grupos van primero en el orden de p.GroupOrder, después
// los demás en orden alfabético y "Otros" (sin grupo) al final; los de
// p.GroupOrder sin tarjetas salen vacíos (Empty), para el modo edición. Las
// tarjetas van primero en el orden de p.CardOrder y después por nombre.
// Los órdenes alfabéticos no distinguen mayúsculas.
//
// Los nombres de servicios de p.Names ya vienen aplicados (applyNames);
// acá se usan los de los stacks.
//
// Lo descubierto que se muestra llega como un servicio más (ver found.go).
func buildGroups(services []catalog.Service, statusOf func(id string) status.Status, p uiPrefs) (groups []group, hiddenCount int) {
	// isHidden: fromFile es el hidden del archivo (nil si no lo declara),
	// que gana al de la interfaz.
	isHidden := func(key string, fromFile *bool) bool {
		_, ok := p.Hidden[key]
		if fromFile != nil {
			ok = *fromFile
		}
		if ok {
			hiddenCount++
		}
		return ok
	}

	type stackBucket struct {
		host, project string
		members       []catalog.Service
	}
	var (
		cards   []serviceCard
		buckets []*stackBucket
		byKey   = map[string]*stackBucket{}
	)
	for _, svc := range services {
		if isHidden(serviceKey(svc.ID), svc.Hidden) {
			continue
		}
		if v, ok := p.Separate[serviceKey(svc.ID)]; ok && !svc.SeparateFromFile {
			svc.Separate = v
		}
		svc.Alert = alertOn(svc, p.Alerts)
		svc.OnDemand = onDemandOn(svc, p.OnDemand)
		if svc.Source != catalog.SourceCompose || svc.Separate {
			c := singleCard(svc, statusOf(svc.ID))
			c.Separated = svc.Source == catalog.SourceCompose
			cards = append(cards, c)
			continue
		}
		k := stackKey(svc.Host, svc.Project)
		b := byKey[k]
		if b == nil {
			b = &stackBucket{host: svc.Host, project: svc.Project}
			byKey[k] = b
			buckets = append(buckets, b)
		}
		b.members = append(b.members, svc)
	}
	for _, b := range buckets {
		fs := p.FileStacks[b.host+"/"+b.project]
		if isHidden(stackKey(b.host, b.project), fs.Hidden) {
			continue
		}
		if len(b.members) == 1 {
			cards = append(cards, singleCard(b.members[0], statusOf(b.members[0].ID)))
			continue
		}
		c := stackCard(b.host, b.project, b.members, statusOf)
		if n := p.Names[c.Key]; n != "" {
			c.Name = n
		}
		if fs.Name != "" {
			c.Name, c.NameLocked = fs.Name, true
		}
		if fs.Group != "" {
			c.Group, c.GroupLocked = fs.Group, true
		}
		c.HiddenLocked = fs.Hidden != nil
		cards = append(cards, c)
	}

	byGroup := map[string]*group{}
	for _, c := range cards {
		if g, ok := p.Groups[c.Key]; ok && !c.GroupLocked {
			c.Group = g
		}
		name := c.Group
		if name == "" || config.IsOtherGroup(name) {
			name = otros()
		}
		g := byGroup[name]
		if g == nil {
			g = &group{Name: name, Otros: name == otros()}
			byGroup[name] = g
		}
		g.Locked = g.Locked || c.GroupLocked
		g.Services = append(g.Services, c)
	}
	order := p.groupOrder()
	for _, name := range order {
		if byGroup[name] == nil && !config.IsOtherGroup(name) {
			byGroup[name] = &group{Name: name, Empty: true}
		}
	}

	pos := map[string]int{}
	for i, name := range order {
		if _, ok := pos[name]; !ok {
			pos[name] = i
		}
	}
	for _, g := range byGroup {
		slices.SortFunc(g.Services, func(a, b serviceCard) int {
			pa, oka := p.CardOrder[a.Key]
			pb, okb := p.CardOrder[b.Key]
			switch {
			case oka && okb && pa != pb:
				return cmp.Compare(pa, pb)
			case oka && !okb:
				return -1
			case okb && !oka:
				return 1
			}
			return cmp.Or(cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.Key, b.Key))
		})
		g.OrderLocked = len(p.FileGroups) > 0
		g.Locked = g.Locked || slices.Contains(p.FileGroups, g.Name)
		groups = append(groups, *g)
	}
	slices.SortFunc(groups, func(a, b group) int {
		if a.Otros != b.Otros {
			if a.Otros {
				return 1
			}
			return -1
		}
		pa, oka := pos[a.Name]
		pb, okb := pos[b.Name]
		switch {
		case oka && okb:
			return cmp.Compare(pa, pb)
		case oka:
			return -1
		case okb:
			return 1
		}
		return cmp.Or(cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.Name, b.Name))
	})
	return groups, hiddenCount
}

func singleCard(svc catalog.Service, st status.Status) serviceCard {
	c := serviceCard{
		Href:           servicePath(svc.ID),
		Name:           svc.Name,
		Description:    describe(svc),
		Icon:           sourceIcon(svc.Source),
		URL:            svc.URL,
		State:          State(st.State),
		Reason:         st.Reason(),
		Group:          svc.Group,
		Key:            serviceKey(svc.ID),
		NameLocked:     svc.NameFromFile,
		GroupLocked:    svc.GroupFromFile,
		SeparateLocked: svc.SeparateFromFile,
		EditHref:       editHref(svc),
		HiddenLocked:   svc.Hidden != nil,
		Alert:          svc.Alert,
		AlertLocked:    svc.AlertFromFile,
		CanBeOff:       svc.Source == catalog.SourceCompose || svc.Source == catalog.SourceContainer,
		OnDemand:       svc.OnDemand,
		OnDemandLocked: svc.OnDemandFromFile,
		icon:           serviceHint(svc),
		IconLocked:     svc.IconFromFile,
		Host:           svc.Host,
		ids:            []string{svc.ID},
		containers:     contenedores(svc),
	}
	if len(svc.Containers) > 0 {
		c.MetricsHref = metricsPath(svc.ID)
	}
	if svc.Source == catalog.SourceCompose && svc.Project != "" && svc.Host != "" {
		c.StackHref = composePath(svc.ID)
		// Con el compose roto, levantar fallaría: queda Compose para
		// arreglarlo.
		if svc.StackDown && svc.StackErr == "" {
			c.UpHref = stackPath(svc.Host, svc.Project) + "/actions/up"
		}
	}
	if _, kind, _, ok := parseFound(svc.ID); ok {
		c.Found, c.Icon = true, kindIcon(kind)
	}
	return c
}

// editHref es la página de edición de un externo creado desde la interfaz.
func editHref(svc catalog.Service) string {
	if svc.FromUI {
		return "/externals/" + svc.ID
	}
	return ""
}

// applyNames devuelve una copia de services con los nombres puestos desde
// la interfaz, salvo donde el nombre viene del archivo (archivo > interfaz
// > labels).
func applyNames(services []catalog.Service, names map[string]string) []catalog.Service {
	if len(names) == 0 {
		return services
	}
	out := slices.Clone(services)
	for i := range out {
		if n := names[serviceKey(out[i].ID)]; n != "" && !out[i].NameFromFile {
			out[i].Name = n
		}
	}
	return out
}

// stackGroup es el grupo de un stack sin servicio principal: el primero que
// declare alguno de sus servicios (por label o archivo, o sea distinto del
// nombre del proyecto, que es el grupo por defecto); si ninguno declara,
// el del proyecto. locked dice que sale del archivo.
func stackGroup(project string, members []catalog.Service) (group string, locked bool) {
	for _, m := range members {
		if m.Group != project {
			return m.Group, m.GroupFromFile
		}
	}
	return members[0].Group, members[0].GroupFromFile
}

func stackCard(host, project string, members []catalog.Service, statusOf func(string) status.Status) serviceCard {
	c := serviceCard{
		Name:        project,
		Description: fmt.Sprintf(i18n.T("%d services", "%d servicios"), len(members)),
		Icon:        sourceIcon(catalog.SourceCompose),
		Key:         stackKey(host, project),
		StackHref:   stackPath(host, project),
		State:       StateUp,
		Host:        host,
		containers:  contenedores(members...),
		icon:        iconHint{hints: []string{project}},
	}
	c.Group, c.GroupLocked = stackGroup(project, members)
	var main *catalog.Service
	for i := range members {
		if members[i].URL == "" {
			continue
		}
		if main != nil { // más de uno con link: ninguno representa al stack
			main = nil
			break
		}
		main = &members[i]
	}
	if main != nil {
		c.Name, c.URL, c.Group, c.GroupLocked = main.Name, main.URL, main.Group, main.GroupFromFile
		c.icon = serviceHint(*main)
		c.IconLocked = main.IconFromFile
		if len(main.Containers) > 0 {
			c.MetricsHref = metricsPath(main.ID)
		}
		if main.Description != "" {
			c.Description = fmt.Sprintf(i18n.T("%s · %d services", "%s · %d servicios"), main.Description, len(members))
		}
	}

	worst := -1
	c.AlertLocked = true
	// El stack puede estar apagado si todos los suyos pueden; los que fija el
	// archivo no cuentan, porque desde acá no se cambian.
	c.CanBeOff = true
	c.OnDemandLocked = !slices.ContainsFunc(members, func(m catalog.Service) bool { return !m.OnDemandFromFile })
	c.OnDemand = !slices.ContainsFunc(members, func(m catalog.Service) bool {
		return !m.OnDemand && (c.OnDemandLocked || !m.OnDemandFromFile)
	})
	for _, m := range members {
		c.Alert = c.Alert || m.Alert
		c.AlertLocked = c.AlertLocked && m.AlertFromFile
		c.ids = append(c.ids, m.ID)
		st := statusOf(m.ID)
		c.Members = append(c.Members, memberRow{
			Href: servicePath(m.ID), Name: m.Name, Key: serviceKey(m.ID), NameLocked: m.NameFromFile,
			SeparateLocked: m.SeparateFromFile, HiddenLocked: m.Hidden != nil,
			Alert: m.Alert, AlertLocked: m.AlertFromFile,
			OnDemand: m.OnDemand, OnDemandLocked: m.OnDemandFromFile,
			State: State(st.State), Reason: st.Reason(),
		})
		if r := stateRank(st.State); r > worst {
			worst = r
			c.State = State(st.State)
			c.Reason = ""
			if st.Reason() != "" {
				// El nombre va una sola vez: el motivo suele traer el del
				// contenedor, que muchas veces es el mismo.
				c.Reason = st.Reason()
				if !strings.HasPrefix(c.Reason, m.Name+" ") {
					c.Reason = m.Name + ": " + c.Reason
				}
			}
		}
	}
	if r := stackReason(c.Members); r != "" {
		c.Reason = r
	}
	slices.SortFunc(c.Members, func(a, b memberRow) int {
		return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	if !slices.ContainsFunc(members, func(m catalog.Service) bool { return !m.StackDown }) {
		// Bajado entero: el motivo es del stack, no de uno de sus
		// servicios.
		c.UpHref = stackPath(host, project) + "/actions/up"
		if c.State == StateStopped {
			c.Reason = i18n.T("stack is down", "stack bajado")
		}
	}
	return c
}

// stackReason resume un stack con más de un servicio mal, porque el motivo
// de uno solo escondería a los demás: "3 de 4 servicios caídos". Vacío si
// alcanza con el motivo del peor.
func stackReason(members []memberRow) string {
	var down, degraded, stopped int
	for _, m := range members {
		switch m.State {
		case StateDown:
			down++
		case StateDegraded:
			degraded++
		case StateStopped:
			stopped++
		}
	}
	n, text := down+degraded, i18n.T("%d of %d services with problems", "%d de %d servicios con problemas")
	switch {
	case n == 0:
		n, text = stopped, i18n.T("%d of %d services stopped", "%d de %d servicios detenidos")
	case degraded == 0:
		text = i18n.T("%d of %d services down", "%d de %d servicios caídos")
	}
	if n < 2 {
		return ""
	}
	return fmt.Sprintf(text, n, len(members))
}

// foundKindLabel y kindIcon describen lo descubierto según su tipo.
func foundKindLabel(kind string) string {
	switch kind {
	case "unit":
		return i18n.T("systemd unit", "unidad de systemd")
	case "timer":
		return i18n.T("systemd timer", "timer de systemd")
	case "lxc":
		return "LXC"
	case "vm":
		return "VM"
	}
	return kind
}

// guestIcon es el de una máquina virtual, sea LXC o VM; el de un equipo físico
// está en la interfaz (IconoHost).
const guestIcon = "web_asset"

func kindIcon(kind string) string {
	switch kind {
	case "timer":
		return "schedule"
	case "lxc", "vm":
		return guestIcon
	}
	return "settings"
}
