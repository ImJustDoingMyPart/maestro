package proposal

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
	"github.com/ImJustDoingMyPart/maestro/internal/redact"
)

// Risk es un aviso sobre lo que agrega un cambio, para quien lo aprueba.
type Risk struct {
	Kind    string `json:"kind"`
	Service string `json:"service"` // vacío: vale para el archivo entero
	Value   string `json:"value"`
}

// Clases de Risk.
const (
	RiskPrivileged = "privileged" // contenedor privilegiado
	RiskSocket     = "socket"     // socket de Docker, o la API por use_api_socket
	RiskNamespace  = "namespace"  // red, procesos u otro espacio del host o de otro contenedor
	RiskCapability = "capability" // capacidades, dispositivos u opciones de seguridad
	RiskMount      = "mount"      // carpeta o archivo del host
	RiskPort       = "port"       // puerto publicado
	RiskImage      = "image"      // imagen distinta
	RiskBuild      = "build"      // construye una imagen
	RiskRoot       = "root"       // corre como root
	RiskLoosened   = "loosened"   // saca una protección: user, read_only, cap_drop…
	RiskRun        = "run"        // comando que corre compose: hooks y proveedores
	RiskSecret     = "secret"     // usa en un lugar nuevo una variable secreta
	RiskService    = "service"    // servicio nuevo
	RiskRemoved    = "removed"    // servicio que se saca
	RiskExternal   = "external"   // volumen o red de afuera del stack
	RiskEnvFile    = "envfile"    // recibe las variables de un archivo
	RiskCommand    = "command"    // cambia lo que corre el contenedor
	RiskCheck      = "check"      // cambia qué comprueba o cómo trata Maestro al servicio
	RiskOther      = "other"      // cualquier otra clave que no se sabe inocua
)

// readsFiles son las claves con las que docker compose config abre otros
// archivos del host, o los baja de internet, solo para validar. Una propuesta
// se valida antes de que alguien la apruebe, así que no las puede agregar:
// apuntando env_file a cualquier archivo, el error de compose le devolvería
// al agente una línea de su contenido.
var readsFiles = []string{"include", "extends", "env_file", "label_file"}

// ErrReadsFiles sale de Precheck si el cambio agrega una de esas claves.
var ErrReadsFiles = i18n.NewError(
	"include, extends, env_file and label_file cannot be added or changed through a proposal, because validating it would already read that file. Explain it in the reason, and the person will do it by hand",
	"include, extends, env_file y label_file no se pueden agregar ni cambiar con una propuesta, porque validarla ya leería ese archivo. Explicalo en el motivo, y la persona lo hace a mano")

// Precheck mira el archivo resultante antes de mandarlo a validar: que sea un
// solo documento de YAML y que no haga que la validación lea archivos nuevos.
// Compose junta los documentos separados por ---, y mirar solo el primero
// dejaría pasar cualquier cosa en el segundo.
func Precheck(before, after string) error {
	a, err := parse(after)
	if err != nil {
		return err
	}
	// Un compose que hoy está roto no se puede leer: entonces no hay nada
	// permitido de antes.
	b, _ := parse(before)
	old, now := map[string]bool{}, map[string]bool{}
	fileRefs(b, old)
	fileRefs(a, now)
	for ref := range now {
		if !old[ref] {
			return ErrReadsFiles
		}
	}
	return nil
}

func parse(content string) (map[string]any, error) {
	var docs []any
	if err := yaml.Load([]byte(content), &docs, yaml.WithAllDocuments()); err != nil {
		return nil, fmt.Errorf(i18n.T("the resulting file is not valid YAML: %w", "el archivo resultante no es YAML válido: %w"), err)
	}
	if len(docs) != 1 {
		return nil, errors.New(i18n.T("the resulting file has to be a single YAML document", "el archivo resultante tiene que ser un solo documento de YAML"))
	}
	m := mapping(docs[0])
	if m == nil {
		return nil, errors.New(i18n.T("the resulting file is not a compose file", "el archivo resultante no es un compose"))
	}
	return m, nil
}

// mapping lee un mapa del YAML decodificado; nil si no lo es.
func mapping(v any) map[string]any {
	switch m := v.(type) {
	case map[string]any:
		return m
	case map[any]any:
		out := make(map[string]any, len(m))
		for k, v := range m {
			out[fmt.Sprint(k)] = v
		}
		return out
	}
	return nil
}

func list(v any) []any {
	switch l := v.(type) {
	case nil:
		return nil
	case []any:
		return l
	}
	return []any{v}
}

// fileRefs junta los archivos que nombran las claves de readsFiles, estén
// donde estén.
func fileRefs(v any, out map[string]bool) {
	if l, ok := v.([]any); ok {
		for _, e := range l {
			fileRefs(e, out)
		}
		return
	}
	for k, v := range mapping(v) {
		if !slices.Contains(readsFiles, k) {
			fileRefs(v, out)
			continue
		}
		for _, item := range list(v) {
			m := mapping(item)
			switch {
			case m == nil && k == "extends": // otro servicio del mismo archivo
			case m == nil:
				out[k+" "+fmt.Sprint(item)] = true
			case k == "extends":
				if f, ok := m["file"]; ok {
					out[k+" "+fmt.Sprint(f)] = true
				}
			case k == "include": // path, env_file y project_directory
				b, _ := json.Marshal(m)
				out[k+" "+string(b)] = true
			default:
				out[k+" "+fmt.Sprint(m["path"])] = true
			}
		}
	}
}

// Risks compara dos versiones de un compose que ya se validaron y dice qué
// agrega la nueva que conviene mirar antes de aprobarla. Se equivoca a favor
// de avisar: un valor con una variable (${…}) no se puede saber qué es, y una
// clave que no está entre las inocuas sale con su valor. secret dice si una
// variable es secreta (Redactor.Secret, que además del nombre mira el .env).
func Risks(before, after string, secret func(name string) bool) []Risk {
	b, _ := parse(before)
	a, _ := parse(after)
	var out []Risk

	oldSvcs, newSvcs := mapping(b["services"]), mapping(a["services"])
	for _, name := range slices.Sorted(maps.Keys(newSvcs)) {
		if _, ok := oldSvcs[name]; !ok {
			out = append(out, Risk{RiskService, name, ""})
		}
		was := append(serviceRisks(mapping(oldSvcs[name])), otherRisks(mapping(oldSvcs[name]))...)
		for _, r := range append(serviceRisks(mapping(newSvcs[name])), otherRisks(mapping(newSvcs[name]))...) {
			if _, old := oldSvcs[name]; !old && r == defaultNetwork {
				continue // lo normal en un servicio nuevo
			}
			if !slices.Contains(was, r) {
				out = append(out, Risk{r.Kind, name, r.Value})
			}
		}
		had := envSecrets(mapping(oldSvcs[name])["environment"], secret)
		for _, e := range envSecrets(mapping(newSvcs[name])["environment"], secret) {
			if r := (Risk{RiskSecret, name, e.secret}); !slices.Contains(had, e) && !slices.Contains(out, r) {
				out = append(out, r)
			}
		}
		still := protections(mapping(newSvcs[name]))
		for _, v := range protections(mapping(oldSvcs[name])) {
			if !slices.Contains(still, v) {
				out = append(out, Risk{RiskLoosened, name, v})
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(oldSvcs)) {
		if _, ok := newSvcs[name]; !ok {
			out = append(out, Risk{RiskRemoved, name, ""})
		}
	}

	// Un volumen con driver_opts, un secret o un config pueden ser una
	// carpeta o un archivo del host con otro nombre.
	was := topRisks(b)
	for _, r := range topRisks(a) {
		if !slices.Contains(was, r) {
			out = append(out, r)
		}
	}
	for _, v := range internalNetworks(b) {
		if !slices.Contains(internalNetworks(a), v) {
			out = append(out, Risk{RiskLoosened, "", v})
		}
	}
	was = secretRefs(before, secret)
	for _, r := range secretRefs(after, secret) {
		if !slices.Contains(was, r) {
			r.Value, _, _ = strings.Cut(r.Value, "\x00")
			// Ya dicho, con el servicio que la recibe.
			if !slices.ContainsFunc(out, func(o Risk) bool { return o.Kind == r.Kind && o.Value == r.Value }) {
				out = append(out, r)
			}
		}
	}
	return out
}

// Changed son los servicios que una versión del compose cambia respecto de
// otra, agrega o saca, ordenados.
func Changed(before, after string) []string {
	b, _ := parse(before)
	a, _ := parse(after)
	was, now := mapping(b["services"]), mapping(a["services"])
	var out []string
	for name, svc := range now {
		if old, ok := was[name]; !ok || !reflect.DeepEqual(old, svc) {
			out = append(out, name)
		}
	}
	for name := range was {
		if _, ok := now[name]; !ok {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// protections son las claves que limitan a un contenedor. Sacar user es la
// forma fácil de "arreglar" un problema de permisos, y en la mayoría de las
// imágenes quiere decir pasar a correr como root. Cambiar un usuario por otro
// no cuenta: si es root, lo dice RiskRoot.
func protections(svc map[string]any) []string {
	var out []string
	if u, _, _ := strings.Cut(text(svc["user"]), ":"); u != "" && u != "0" && u != "root" {
		out = append(out, "user")
	}
	if strings.EqualFold(text(svc["read_only"]), "true") {
		out = append(out, "read_only")
	}
	if text(svc["network_mode"]) == "none" {
		out = append(out, "network_mode: none")
	}
	for _, k := range []string{"cap_drop", "security_opt"} {
		for _, v := range list(svc[k]) {
			out = append(out, k+": "+text(v))
		}
	}
	// Sin healthcheck o sin sus checks, cualquier cambio se da por bueno.
	if h := mapping(svc["healthcheck"]); h != nil && !strings.EqualFold(text(h["disable"]), "true") && !strings.HasPrefix(text(h["test"]), `["NONE"`) {
		out = append(out, "healthcheck")
	}
	for _, name := range labelNames(svc["labels"]) {
		if strings.HasPrefix(name, "maestro.check.") {
			out = append(out, name)
		}
	}
	return out
}

// labelNames son los nombres de los labels, escritos como mapa o como lista.
func labelNames(v any) []string {
	if m := mapping(v); m != nil {
		return slices.Sorted(maps.Keys(m))
	}
	var out []string
	for _, l := range list(v) {
		name, _, _ := strings.Cut(text(l), "=")
		out = append(out, name)
	}
	return out
}

func serviceRisks(svc map[string]any) []Risk {
	var out []Risk
	add := func(kind, value string) { out = append(out, Risk{Kind: kind, Value: value}) }

	// off es que la clave no está o está apagada a la vista.
	off := func(k string) bool {
		v, ok := svc[k]
		return !ok || v == nil || strings.EqualFold(fmt.Sprint(v), "false")
	}
	if !off("privileged") {
		add(RiskPrivileged, "")
	}
	if !off("use_api_socket") {
		add(RiskSocket, "use_api_socket")
	}
	for _, k := range []string{"network_mode", "pid", "ipc", "uts", "cgroup", "userns_mode"} {
		switch v := text(svc[k]); v {
		case "", "none", "bridge", "private", "shareable":
		default:
			add(RiskNamespace, k+": "+v)
		}
	}
	for _, k := range []string{"cap_add", "devices", "device_cgroup_rules", "security_opt", "runtime", "cgroup_parent", "group_add"} {
		for _, v := range list(svc[k]) {
			add(RiskCapability, k+": "+text(v))
		}
	}
	if !off("gpus") {
		add(RiskCapability, "gpus: "+text(svc["gpus"]))
	}
	for _, v := range list(mapping(mapping(mapping(svc["deploy"])["resources"])["reservations"])["devices"]) {
		add(RiskCapability, "devices: "+text(v))
	}
	for _, k := range []string{"command", "entrypoint"} {
		if v := text(svc[k]); v != "" {
			add(RiskCommand, k+": "+v)
		}
	}
	// La comprobación corre adentro del contenedor, con sus variables, y de
	// ella depende que el arreglo se dé por bueno.
	if v := text(mapping(svc["healthcheck"])["test"]); v != "" {
		add(RiskCommand, "healthcheck: "+v)
	}
	env := environment(svc["environment"])
	for _, name := range slices.Sorted(maps.Keys(env)) {
		if slices.Contains(loadsCode, name) {
			add(RiskCommand, "environment: "+name+"="+text(env[name]))
		}
	}
	for _, v := range list(svc["env_file"]) {
		if m := mapping(v); m != nil {
			v = m["path"]
		}
		add(RiskEnvFile, text(v))
	}
	for _, k := range []string{"secrets", "configs"} {
		for _, v := range list(svc[k]) {
			if m := mapping(v); m != nil {
				v = m["source"]
			}
			add(RiskSecret, k+": "+text(v))
		}
	}
	for _, v := range list(svc["volumes"]) {
		switch src := hostSource(v); {
		case src == "":
		case strings.Contains(src, ".sock"):
			add(RiskSocket, src)
		default:
			add(RiskMount, src)
		}
	}
	for _, v := range list(svc["volumes_from"]) {
		add(RiskMount, "volumes_from: "+text(v))
	}
	for _, v := range list(svc["ports"]) {
		add(RiskPort, text(v))
	}
	if v := text(svc["image"]); v != "" {
		add(RiskImage, v)
	}
	if v, ok := svc["build"]; ok {
		add(RiskBuild, text(v))
	}
	if u, _, _ := strings.Cut(text(svc["user"]), ":"); u == "0" || u == "root" || strings.Contains(u, "$") {
		add(RiskRoot, text(svc["user"]))
	}
	for _, k := range []string{"post_start", "pre_stop", "provider"} {
		for _, v := range list(svc[k]) {
			add(RiskRun, k+": "+text(v))
		}
	}
	return out
}

// loadsCode son variables con las que un programa carga código o cambia cuál
// corre, sin tocar command. DOCKER_MODS es de las imágenes de LinuxServer.
var loadsCode = []string{
	"LD_PRELOAD", "LD_AUDIT", "LD_LIBRARY_PATH", "PATH", "ENV", "BASH_ENV", "PROMPT_COMMAND", "DOCKER_MODS", "DOCKER_HOST",
	"NODE_OPTIONS", "PYTHONPATH", "PYTHONSTARTUP", "PERL5OPT", "PERL5LIB", "RUBYOPT", "RUBYLIB", "PHP_INI_SCAN_DIR",
	"JAVA_TOOL_OPTIONS", "_JAVA_OPTIONS", "JDK_JAVA_OPTIONS", "DOTNET_STARTUP_HOOKS",
}

// quiet son las claves de un servicio que no hace falta avisar: las que miran
// serviceRisks, protections y envSecrets, y las que no dan acceso a nada.
var quiet = []string{
	"privileged", "use_api_socket", "network_mode", "pid", "ipc", "uts", "cgroup", "userns_mode",
	"cap_add", "cap_drop", "devices", "device_cgroup_rules", "security_opt", "runtime", "cgroup_parent", "group_add", "gpus",
	"command", "entrypoint", "healthcheck", "environment", "env_file", "secrets", "configs", "volumes_from", "ports",
	"image", "build", "user", "read_only", "post_start", "pre_stop", "provider",

	"restart", "depends_on", "container_name", "hostname", "expose", "profiles", "platform", "pull_policy", "scale",
	"init", "tty", "stdin_open", "stop_signal", "stop_grace_period", "tmpfs", "shm_size", "ulimits", "attach",
	"mem_limit", "mem_reservation", "memswap_limit", "mem_swappiness", "oom_kill_disable", "oom_score_adj", "pids_limit",
	"cpus", "cpu_count", "cpu_percent", "cpu_shares", "cpu_period", "cpu_quota", "cpuset",
}

// defaultNetwork es la red que recibe un servicio que no nombra ninguna.
var defaultNetwork = Risk{Kind: RiskOther, Value: "networks: default"}

// otherRisks son las claves que no están en quiet, con su valor. La lista
// cerrada es la de las inocuas: una clave que nadie previó se avisa.
func otherRisks(svc map[string]any) []Risk {
	var out []Risk
	add := func(kind, value string) { out = append(out, Risk{Kind: kind, Value: value}) }
	for _, k := range slices.Sorted(maps.Keys(svc)) {
		switch v := svc[k]; {
		case slices.Contains(quiet, k) || strings.HasPrefix(k, "x-"):
		case k == "labels":
			labels := environment(v)
			for _, name := range slices.Sorted(maps.Keys(labels)) {
				kind := RiskOther
				if strings.HasPrefix(name, "maestro.") {
					kind = RiskCheck
				}
				add(kind, "labels: "+name+"="+text(labels[name]))
			}
		case k == "volumes": // los del host los dice serviceRisks
			for _, item := range list(v) {
				if hostSource(item) == "" {
					add(RiskOther, "volumes: "+text(item))
				}
			}
		case k == "networks":
			if m := mapping(v); m != nil {
				for _, name := range slices.Sorted(maps.Keys(m)) {
					add(RiskOther, strings.TrimSuffix("networks: "+name+" "+text(m[name]), " "))
				}
				continue
			}
			for _, item := range list(v) {
				add(RiskOther, "networks: "+text(item))
			}
		case k == "deploy":
			m := mapping(v)
			for _, name := range slices.Sorted(maps.Keys(m)) {
				if !slices.Contains([]string{"resources", "replicas", "restart_policy", "update_config", "rollback_config"}, name) {
					add(RiskOther, "deploy."+name+": "+text(m[name]))
				}
			}
		case mapping(v) != nil:
			add(RiskOther, k+": "+text(v))
		default:
			for _, item := range list(v) {
				add(RiskOther, k+": "+text(item))
			}
		}
	}
	if svc != nil && len(mapping(svc["networks"])) == 0 && len(list(svc["networks"])) == 0 && text(svc["network_mode"]) == "" {
		out = append(out, defaultNetwork)
	}
	return out
}

// environment lee las variables de un servicio (o sus labels), escritas como
// mapa o como lista. Una sin valor, que compose completa con la del .env,
// queda en nil.
func environment(v any) map[string]any {
	if m := mapping(v); m != nil {
		return m
	}
	out := map[string]any{}
	for _, item := range list(v) {
		if name, value, ok := strings.Cut(text(item), "="); ok {
			out[name] = value
		} else {
			out[name] = nil
		}
	}
	return out
}

// envSecret es un secreto que recibe un servicio en una variable.
type envSecret struct{ name, value, secret string }

// envSecrets son los secretos que un servicio recibe por environment: los que
// su valor nombra y los que lo son por el nombre de la variable. Mira el
// YAML ya resuelto, así que también cuentan los que llegan por un ancla.
func envSecrets(v any, secret func(string) bool) []envSecret {
	var out []envSecret
	env := environment(v)
	for _, name := range slices.Sorted(maps.Keys(env)) {
		value := text(env[name])
		found := false
		for _, ref := range redact.References(value) {
			if secret(ref) {
				out, found = append(out, envSecret{name, value, ref}), true
			}
		}
		if !found && secret(name) {
			out = append(out, envSecret{name, value, name})
		}
	}
	return out
}

// internalNetworks son las redes sin salida afuera.
func internalNetworks(doc map[string]any) []string {
	var out []string
	nets := mapping(doc["networks"])
	for _, name := range slices.Sorted(maps.Keys(nets)) {
		if strings.EqualFold(text(mapping(nets[name])["internal"]), "true") {
			out = append(out, "networks."+name+": internal")
		}
	}
	return out
}

// hostSource es la ruta del host de un volumen; "" si es un volumen con
// nombre o anónimo.
func hostSource(v any) string {
	src := ""
	if m := mapping(v); m != nil {
		src = text(m["source"])
		if text(m["type"]) == "bind" {
			return src
		}
	} else {
		var ok bool
		if src, _, ok = strings.Cut(text(v), ":"); !ok {
			return "" // anónimo: solo la ruta de adentro
		}
		if strings.HasPrefix(text(v), "$") { // ${DATOS:-/srv}:/datos
			return text(v)
		}
	}
	if src != "" && strings.ContainsRune("/.~$", rune(src[0])) {
		return src
	}
	return ""
}

func topRisks(doc map[string]any) []Risk {
	var out []Risk
	for _, k := range []string{"volumes", "secrets", "configs"} {
		items := mapping(doc[k])
		for _, name := range slices.Sorted(maps.Keys(items)) {
			m := mapping(items[name])
			for _, opt := range []string{"driver_opts", "file"} {
				if v, ok := m[opt]; ok {
					out = append(out, Risk{Kind: RiskMount, Value: k + "." + name + ": " + text(v)})
				}
			}
		}
	}
	// Lo demás de esas secciones (el driver de una red, por ejemplo) y las
	// secciones que no se conocen.
	for _, k := range slices.Sorted(maps.Keys(doc)) {
		switch {
		case k == "services" || k == "version" || strings.HasPrefix(k, "x-"):
		case slices.Contains([]string{"volumes", "networks", "secrets", "configs"}, k):
			items := mapping(doc[k])
			for _, name := range slices.Sorted(maps.Keys(items)) {
				m := mapping(items[name])
				for _, opt := range slices.Sorted(maps.Keys(m)) {
					if slices.Contains([]string{"external", "name", "file"}, opt) || (opt == "driver_opts" && k != "networks") {
						continue
					}
					out = append(out, Risk{Kind: RiskOther, Value: k + "." + name + "." + opt + ": " + text(m[opt])})
				}
			}
		default:
			out = append(out, Risk{Kind: RiskOther, Value: k + ": " + text(doc[k])})
		}
	}
	// Con external o con un nombre puesto a mano, un volumen o una red pueden
	// ser los de otro stack: la base de otro servicio, por ejemplo.
	for _, k := range []string{"volumes", "networks"} {
		items := mapping(doc[k])
		for _, name := range slices.Sorted(maps.Keys(items)) {
			m := mapping(items[name])
			ext := text(m["external"])
			if (ext == "" || strings.EqualFold(ext, "false")) && text(m["name"]) == "" {
				continue
			}
			real := name
			if n := text(m["name"]); n != "" {
				real = n
			}
			out = append(out, Risk{Kind: RiskExternal, Value: k + ": " + real})
		}
	}
	return out
}

// secretRefs son las variables secretas que usa un compose, con
// la línea en la que están: usar la misma en otro lugar también se avisa.
func secretRefs(content string, secret func(string) bool) []Risk {
	var out []Risk
	for l := range strings.Lines(content) {
		for _, name := range redact.References(l) {
			if secret(name) {
				// La línea entera decide si es la misma; después queda solo
				// el nombre.
				out = append(out, Risk{Kind: RiskSecret, Service: "", Value: name + "\x00" + strings.TrimSpace(l)})
			}
		}
	}
	return out
}

func text(v any) string {
	switch v := v.(type) {
	case nil:
		return ""
	case map[string]any, map[any]any, []any:
		b, err := json.Marshal(normal(v))
		if err != nil {
			return fmt.Sprint(v)
		}
		return string(b)
	default:
		return fmt.Sprint(v)
	}
}

// normal cambia los mapas de clave suelta por los que entiende JSON.
func normal(v any) any {
	if m := mapping(v); m != nil {
		out := make(map[string]any, len(m))
		for k, v := range m {
			out[k] = normal(v)
		}
		return out
	}
	if l, ok := v.([]any); ok {
		out := make([]any, len(l))
		for i := range l {
			out[i] = normal(l[i])
		}
		return out
	}
	return v
}
