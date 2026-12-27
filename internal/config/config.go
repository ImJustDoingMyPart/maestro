package config

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"go.yaml.in/yaml/v4"

	"github.com/ImJustDoingMyPart/maestro/internal/agent"
	"github.com/ImJustDoingMyPart/maestro/internal/catalog"
	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
)

// Config es maestro.yaml ya leído, con las variables expandidas y validado.
type Config struct {
	// Language es el idioma de la interfaz, los avisos y el informe: "en" o
	// "es". Vacío: el que se elija en la interfaz (por defecto, inglés).
	Language string `yaml:"language"`
	// Hosts son los hosts con agent, por nombre.
	Hosts map[string]Host `yaml:"hosts"`
	// Services pisan servicios de compose (clave "<proyecto>/<servicio>") o
	// declaran servicios propios (clave sin "/"). Ver catalog.FileService.
	Services map[string]Service `yaml:"services"`
	// Stacks pisan la tarjeta de un stack de compose en la portada; la
	// clave es "<host>/<proyecto>".
	Stacks map[string]Stack `yaml:"stacks"`
	// Groups fija el orden de los grupos de la portada. Los que no están
	// van después, por nombre; "Otros" siempre al final.
	Groups []string `yaml:"groups"`
	// APIToken deja pedir la API (el informe para IA) con
	// "Authorization: Bearer <token>", sin sesión, por ejemplo con curl
	// desde un agente. Vacío: la API solo con sesión. Es un secreto: va en
	// una variable ${...}.
	APIToken string `yaml:"api_token"`
	// MCPToken abre el servidor MCP en /mcp, para que un agente de IA lea el
	// estado y los informes y proponga cambios que una persona aprueba. Es
	// aparte de APIToken porque ese solo deja leer. Vacío: la ruta no existe.
	MCPToken string `yaml:"mcp_token"`
	// MCPInstructions son indicaciones propias para el agente, que se suman a
	// las de Maestro. El agente las lee: no llevan secretos.
	MCPInstructions string `yaml:"mcp_instructions"`
	// Telegram es a dónde van los avisos de caídas. nil: no se avisa.
	Telegram *Telegram `yaml:"telegram"`
	// PublicURL es la dirección del hub tal como se abre desde afuera
	// (https://maestro.example.org), para los links de los avisos. Vacía:
	// los avisos van sin link.
	PublicURL string `yaml:"public_url"`
}

// Telegram es el bot que manda los avisos. Token y chat son secretos: van
// en variables ${...}.
type Telegram struct {
	// Token es el de BotFather ("123456:ABC…").
	Token string `yaml:"token"`
	// Chat es uno o más chat_id separados por espacios o comas, como el
	// TELEGRAM_CHATID de notify.sh: un número (negativo en grupos y
	// canales) o "@canal".
	Chat string `yaml:"chat"`
	// API es la dirección de la Bot API; vacía es la de Telegram. Sirve
	// para un servidor propio (telegram-bot-api) o para probar.
	API string `yaml:"api"`
}

// Chats da los destinos de Chat, en orden y sin vacíos.
func (t Telegram) Chats() []string {
	return strings.FieldsFunc(t.Chat, func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
}

// String no muestra el token ni los chats.
func (t Telegram) String() string {
	return fmt.Sprintf("{token: [redacted], chats: %d}", len(t.Chats()))
}

// LogValue hace lo mismo para slog.
func (t Telegram) LogValue() slog.Value {
	return slog.GroupValue(slog.String("token", "[redacted]"), slog.Int("chats", len(t.Chats())))
}

var (
	// botToken es la forma de un token de BotFather: el ID del bot, ":" y
	// el secreto.
	botToken = regexp.MustCompile(`^[0-9]+:[A-Za-z0-9_-]{20,}$`)
	// chatID es un chat_id numérico o el @nombre de un canal público.
	chatID = regexp.MustCompile(`^(-?[0-9]+|@[A-Za-z][A-Za-z0-9_]{3,})$`)
)

// MinAPITokenLen es el largo mínimo del token de la API: da acceso a los
// informes, con su compose censurado y sus logs.
const MinAPITokenLen = 32

// MaxMCPInstructions es el largo máximo de mcp_instructions, en caracteres:
// con las de Maestro, entran en los 4096 que Claude Code le muestra al modelo.
const MaxMCPInstructions = 2000

// Host es un host con agent.
type Host struct {
	Agent string `yaml:"agent"` // URL base del agent, http o https
	Token string `yaml:"token"` // secreto: siempre de una variable ${...}
	// CertSHA256 es la huella del certificado del agent (sha256 del DER, en
	// hexadecimal, con o sin ":"). Con ella se acepta ese certificado y
	// ningún otro, aunque sea autofirmado. Vacía: se valida con las CA.
	CertSHA256 string `yaml:"cert_sha256"`
	// Personal marca una PC de uso diario: que no responda no es un
	// problema (está apagada o suspendida), no avisa por memoria y cada
	// sensor se mide contra el límite que declara.
	Personal bool `yaml:"personal"`
}

// String no muestra el token, para que un fmt.Println o un %v en un error
// no lo saque del proceso.
func (h Host) String() string {
	return fmt.Sprintf("{agent: %s, token: [redacted]}", h.Agent)
}

// LogValue hace lo mismo para slog.
func (h Host) LogValue() slog.Value {
	return slog.GroupValue(slog.String("agent", h.Agent), slog.String("token", "[redacted]"))
}

// Stack es una entrada de "stacks:": nombre, grupo y si se oculta la
// tarjeta de un stack. Lo que se declara acá no se cambia desde la
// interfaz.
type Stack struct {
	Name   string `yaml:"name"`
	Group  string `yaml:"group"`
	Hidden *bool  `yaml:"hidden"`
}

// Service es una entrada de "services:".
type Service struct {
	Name        string `yaml:"name"`
	Group       string `yaml:"group"`
	Icon        string `yaml:"icon"`
	URL         string `yaml:"url"`
	Description string `yaml:"description"`
	Host        string `yaml:"host"` // solo servicios propios
	Unit        string `yaml:"unit"` // solo servicios propios; exige host
	Check       *Check `yaml:"check"`
	// Punteros: nil es "no declarado", que no es lo mismo que false.
	Alert  *bool `yaml:"alert"`
	Ignore *bool `yaml:"ignore"`
	// Separate saca a un servicio de compose de la tarjeta de su stack.
	Separate *bool `yaml:"separate"`
	// OnDemand: el contenedor puede estar apagado sin que sea una caída.
	OnDemand *bool `yaml:"on_demand"`
	// Hidden oculta (true) la tarjeta en la portada o la fija como
	// visible (false). Distinto de ignore: se sigue vigilando.
	Hidden *bool `yaml:"hidden"`
}

// Check son los checks de un servicio: uno HTTP, uno TCP, uno DNS y uno
// push como mucho, con el mismo intervalo y timeout.
type Check struct {
	HTTP      string `yaml:"http"`
	Expect    int    `yaml:"expect"`    // código esperado; 0 si no se declara
	Redirects *bool  `yaml:"redirects"` // seguir redirecciones; nil es sí
	TCP       string `yaml:"tcp"`       // host:puerto
	// DNS es un nombre que se pregunta a Resolver (host o host:puerto, 53
	// por defecto; vacío es el resolver del hub). Pasa si da al menos una
	// dirección.
	DNS      string `yaml:"dns"`
	Resolver string `yaml:"resolver"`
	// Push es el token que el script pone en /push/<token>. Es un secreto:
	// va en una variable ${...}.
	Push string `yaml:"push"`
	// Interval y Timeout son duraciones de Go ("30s", "96h"). Para push,
	// Interval es cada cuánto tiene que llegar la llamada.
	Interval string `yaml:"interval"`
	Timeout  string `yaml:"timeout"`
}

// MinPushTokenLen es el largo mínimo del token de un check push: se puede
// adivinar por fuerza bruta contra /push/, que no pide login.
const MinPushTokenLen = 16

// String no muestra el token push.
func (c Check) String() string {
	push := ""
	if c.Push != "" {
		push = "[redacted]"
	}
	return fmt.Sprintf("{http: %s, expect: %d, tcp: %s, dns: %s, resolver: %s, push: %s, interval: %s, timeout: %s}",
		c.HTTP, c.Expect, c.TCP, c.DNS, c.Resolver, push, c.Interval, c.Timeout)
}

// LookupFunc busca una variable de entorno. Es la firma de os.LookupEnv; los
// tests pasan otra.
type LookupFunc func(name string) (string, bool)

// Load lee y valida el archivo en path, con las variables del entorno.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	cfg, err := Parse(data, os.LookupEnv)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}

// Parse decodifica data, expande las variables con lookup y valida. Una
// clave desconocida es un error, para que una clave mal escrita no pase en
// silencio. Los errores de validación se juntan: se ven todos a la vez.
func Parse(data []byte, lookup LookupFunc) (*Config, error) {
	// Primero a un árbol de nodos: la expansión se hace sobre los valores
	// ya parseados, no sobre el texto, así un token con ":" o "#" no puede
	// cambiar la estructura del YAML.
	cfg := &Config{}
	loader, err := yaml.NewLoader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	var root yaml.Node
	if err := loader.Load(&root); errors.Is(err, io.EOF) {
		return cfg, nil // archivo vacío o solo comentarios
	} else if err != nil {
		return nil, err
	}
	if err := expandNode(&root, lookup); err != nil {
		return nil, err
	}
	if err := root.Load(cfg, yaml.WithKnownFields()); err != nil {
		return nil, err
	}
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// varRef reconoce ${NOMBRE}. Un "$" que no forma una referencia válida queda
// tal cual.
var varRef = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// expandNode recorre el árbol y expande las variables en los valores string.
// Las claves de los mapas no se tocan.
func expandNode(n *yaml.Node, lookup LookupFunc) error {
	switch n.Kind {
	case yaml.ScalarNode:
		if n.ShortTag() != "!!str" || !strings.Contains(n.Value, "${") {
			return nil
		}
		var missing []string
		n.Value = varRef.ReplaceAllStringFunc(n.Value, func(ref string) string {
			name := ref[2 : len(ref)-1] // "${NOMBRE}" → "NOMBRE"
			v, ok := lookup(name)
			if !ok {
				missing = append(missing, name)
			}
			return v
		})
		if len(missing) > 0 {
			return fmt.Errorf(i18n.T("line %d: undefined environment variable: %s", "línea %d: variable de entorno sin definir: %s"), n.Line, strings.Join(missing, ", "))
		}
	case yaml.MappingNode:
		// Content alterna clave, valor, clave, valor…
		var errs []error
		for i := 1; i < len(n.Content); i += 2 {
			errs = append(errs, expandNode(n.Content[i], lookup))
		}
		return errors.Join(errs...)
	case yaml.DocumentNode, yaml.SequenceNode:
		var errs []error
		for _, c := range n.Content {
			errs = append(errs, expandNode(c, lookup))
		}
		return errors.Join(errs...)
	}
	return nil
}

func (c *Config) validate() error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	// Recorrido en orden de clave para que los mensajes salgan siempre igual.
	if c.Language != "" && !i18n.Valid(c.Language) {
		add("language: has to be en or es, not %q", c.Language)
	}

	for _, name := range sortedKeys(c.Hosts) {
		h := c.Hosts[name]
		if err := checkURL(h.Agent); err != nil {
			add("hosts.%s.agent: %v", name, err)
		}
		if h.CertSHA256 != "" {
			if _, err := agent.ParseFingerprint(h.CertSHA256); err != nil {
				add("hosts.%s.cert_sha256: %v", name, err)
			} else if !strings.HasPrefix(h.Agent, "https://") {
				add(i18n.T("hosts.%s.cert_sha256: agent has to be an https:// URL", "hosts.%s.cert_sha256: agent tiene que ser una URL https://"), name)
			}
		}
		if h.Token == "" {
			add(i18n.T("hosts.%s.token: missing (it goes in an environment variable, ${...})", "hosts.%s.token: falta (va en una variable de entorno, ${...})"), name)
		}
	}

	if c.APIToken != "" && len(c.APIToken) < MinAPITokenLen {
		add(i18n.T("api_token: has to be at least %d characters (openssl rand -hex 32)", "api_token: tiene que tener al menos %d caracteres (openssl rand -hex 32)"), MinAPITokenLen)
	}

	switch {
	case c.MCPToken == "":
	case len(c.MCPToken) < MinAPITokenLen:
		add(i18n.T("mcp_token: has to be at least %d characters (openssl rand -hex 32)", "mcp_token: tiene que tener al menos %d caracteres (openssl rand -hex 32)"), MinAPITokenLen)
	case c.MCPToken == c.APIToken:
		add("%s", i18n.T("mcp_token: has to be different from api_token, which can only read", "mcp_token: tiene que ser distinto de api_token, que solo deja leer"))
	}

	if n := utf8.RuneCountInString(c.MCPInstructions); n > MaxMCPInstructions {
		add(i18n.T("mcp_instructions: at most %d characters, and it has %d", "mcp_instructions: como mucho %d caracteres, y tiene %d"), MaxMCPInstructions, n)
	}

	if t := c.Telegram; t != nil {
		// Los valores no van en el mensaje: son secretos.
		if !botToken.MatchString(t.Token) {
			add("%s", i18n.T("telegram.token: does not look like a BotFather token (<number>:<secret>)", "telegram.token: no tiene la forma de un token de BotFather (<número>:<secreto>)"))
		}
		if len(t.Chats()) == 0 {
			add("%s", i18n.T("telegram.chat: missing (one or more chat_id separated by spaces or commas)", "telegram.chat: falta (uno o más chat_id separados por espacios o comas)"))
		}
		if t.API != "" {
			if err := checkURL(t.API); err != nil {
				add("telegram.api: %v", err)
			}
		}
		for i, chat := range t.Chats() {
			if !chatID.MatchString(chat) {
				add(i18n.T("telegram.chat: destination %d is not a chat_id (number or @channel)", "telegram.chat: el destino %d no es un chat_id (número o @canal)"), i+1)
			}
		}
	}
	if c.PublicURL != "" {
		if err := checkURL(c.PublicURL); err != nil {
			add("public_url: %v", err)
		}
	}

	for _, key := range sortedKeys(c.Stacks) {
		host, project, ok := strings.Cut(key, "/")
		if !ok || host == "" || project == "" || strings.Contains(project, "/") {
			add(i18n.T("stacks.%s: the key has to be <host>/<project>", "stacks.%s: la clave va como <host>/<proyecto>"), key)
			continue
		}
		if _, ok := c.Hosts[host]; !ok {
			add(i18n.T("stacks.%s: host %q is not in hosts", "stacks.%s: el host %q no está en hosts"), key, host)
		}
	}
	seenGroups := map[string]bool{}
	for i, g := range c.Groups {
		switch {
		case strings.TrimSpace(g) == "":
			add(i18n.T("groups[%d]: empty name", "groups[%d]: nombre vacío"), i)
		case seenGroups[g]:
			add(i18n.T("groups: %q is repeated", "groups: %q está repetido"), g)
		case IsOtherGroup(g):
			add("%s", i18n.T("groups: \"Other\" is the group for cards without a group and always goes last", "groups: \"Otros\" es el grupo de las tarjetas sin grupo y va siempre al final"))
		}
		seenGroups[g] = true
	}

	pushTokens := map[string]string{} // token → primer servicio que lo usa
	for _, key := range sortedKeys(c.Services) {
		s := c.Services[key]
		if s.Check != nil && s.Check.Push != "" {
			if other, dup := pushTokens[s.Check.Push]; dup {
				add(i18n.T("services.%s.check.push: same token as %s; each service needs its own", "services.%s.check.push: el mismo token que %s; cada servicio lleva el suyo"), key, other)
			}
			pushTokens[s.Check.Push] = key
		}
		if s.URL != "" {
			if err := checkURL(s.URL); err != nil {
				add("services.%s.url: %v", key, err)
			}
		}
		if strings.Contains(key, "/") {
			// Pisa a un servicio de compose: host y unit no aplican, y
			// catalog los ignoraría en silencio.
			if s.Host != "" {
				add(i18n.T("services.%s.host: only valid for custom services (key without /)", "services.%s.host: solo vale en servicios propios (clave sin /)"), key)
			}
			if s.Unit != "" {
				add(i18n.T("services.%s.unit: only valid for custom services (key without /)", "services.%s.unit: solo vale en servicios propios (clave sin /)"), key)
			}
		} else {
			if s.Unit != "" && s.Host == "" {
				add(i18n.T("services.%s: unit needs host (the agent that reads the unit)", "services.%s: unit necesita host (el agent que lee la unidad)"), key)
			}
		}
		if s.Host != "" {
			if _, ok := c.Hosts[s.Host]; !ok {
				add(i18n.T("services.%s.host: %q is not in hosts", "services.%s.host: %q no está en hosts"), key, s.Host)
			}
		}
		if s.Check != nil {
			validateCheck(key, s.Check, add)
		}
	}
	return errors.Join(errs...)
}

func validateCheck(key string, c *Check, add func(string, ...any)) {
	if c.HTTP == "" && c.TCP == "" && c.DNS == "" && c.Push == "" {
		add(i18n.T("services.%s.check: http, tcp, dns or push is missing", "services.%s.check: falta http, tcp, dns o push"), key)
	}
	if c.HTTP != "" {
		if err := checkURL(c.HTTP); err != nil {
			add("services.%s.check.http: %v", key, err)
		}
	} else if c.Expect != 0 || c.Redirects != nil {
		add(i18n.T("services.%s.check: expect and redirects belong to http", "services.%s.check: expect y redirects son de http"), key)
	}
	if c.Expect != 0 && (c.Expect < 100 || c.Expect > 599) {
		add(i18n.T("services.%s.check.expect: %d is not an HTTP code", "services.%s.check.expect: %d no es un código HTTP"), key, c.Expect)
	}
	if c.TCP != "" {
		if _, port, err := net.SplitHostPort(c.TCP); err != nil || port == "" {
			add(i18n.T("services.%s.check.tcp: %q is not host:port", "services.%s.check.tcp: %q no es host:puerto"), key, c.TCP)
		}
	}
	if c.DNS != "" && !validDNSName(c.DNS) {
		add(i18n.T("services.%s.check.dns: %q is not a domain name", "services.%s.check.dns: %q no es un nombre de dominio"), key, c.DNS)
	}
	if c.Resolver != "" {
		if c.DNS == "" {
			add(i18n.T("services.%s.check: resolver belongs to dns", "services.%s.check: resolver es de dns"), key)
		} else if _, err := resolverAddr(c.Resolver); err != nil {
			add(i18n.T("services.%s.check.resolver: %q is not host or host:port", "services.%s.check.resolver: %q no es host o host:puerto"), key, c.Resolver)
		}
	}
	if c.Push != "" && len(c.Push) < MinPushTokenLen {
		add(i18n.T("services.%s.check.push: the token has to be at least %d characters (openssl rand -hex 16)", "services.%s.check.push: el token tiene que tener al menos %d caracteres (openssl rand -hex 16)"), key, MinPushTokenLen)
	}
	for _, d := range []struct{ name, v string }{{"interval", c.Interval}, {"timeout", c.Timeout}} {
		if d.v == "" {
			continue
		}
		if v, err := time.ParseDuration(d.v); err != nil || v <= 0 {
			add(i18n.T("services.%s.check.%s: %q is not a duration (30s, 5m, 96h)", "services.%s.check.%s: %q no es una duración (30s, 5m, 96h)"), key, d.name, d.v)
		}
	}
}

// validDNSName acepta un nombre de dominio: etiquetas de letras, dígitos,
// "-" y "_" separadas por puntos, con un punto final opcional.
func validDNSName(name string) bool {
	name = strings.TrimSuffix(name, ".")
	if name == "" || len(name) > 253 {
		return false
	}
	for label := range strings.SplitSeq(name, ".") {
		if label == "" || len(label) > 63 || strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return false
		}
		for _, r := range label {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
				return false
			}
		}
	}
	return true
}

// resolverAddr completa el servidor de un check DNS con el puerto 53 si no
// lo trae ("192.168.0.12" es "192.168.0.12:53"; una IPv6 va entre
// corchetes si lleva puerto).
func resolverAddr(raw string) (string, error) {
	if host, port, err := net.SplitHostPort(raw); err == nil {
		if host == "" || port == "" {
			return "", errors.New(i18n.T("host or port is missing", "falta el host o el puerto"))
		}
		return raw, nil
	}
	host := strings.TrimSuffix(strings.TrimPrefix(raw, "["), "]")
	if host == "" || strings.ContainsAny(host, "[]/ ") {
		return "", errors.New(i18n.T("not a host", "no es un host"))
	}
	return net.JoinHostPort(host, "53"), nil
}

// checkURL exige una URL absoluta http o https.
func checkURL(raw string) error {
	if raw == "" {
		return errors.New(i18n.T("the URL is missing", "falta la URL"))
	}
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf(i18n.T("%q is not an absolute http(s) URL", "%q no es una URL http(s) absoluta"), raw)
	}
	return nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// FileServices convierte "services:" a la forma que recibe catalog.Build.
func (c *Config) FileServices() map[string]catalog.FileService {
	out := make(map[string]catalog.FileService, len(c.Services))
	for key, s := range c.Services {
		fs := catalog.FileService{
			Name:        s.Name,
			Group:       s.Group,
			Icon:        s.Icon,
			URL:         s.URL,
			Description: s.Description,
			Host:        s.Host,
			Unit:        s.Unit,
			Alert:       s.Alert,
			Ignore:      s.Ignore,
			Separate:    s.Separate,
			OnDemand:    s.OnDemand,
			Hidden:      s.Hidden,
		}
		if s.Check != nil {
			fs.Checks = s.Check.checks()
		}
		out[key] = fs
	}
	return out
}

// checks pasa un Check ya validado a los de catalog, uno por tipo. Nunca
// devuelve nil: un check declarado reemplaza a los de los labels.
func (c *Check) checks() []catalog.Check {
	// Ya validados: un error de parseo acá no puede pasar.
	interval, _ := time.ParseDuration(cmp.Or(c.Interval, "0s"))
	timeout, _ := time.ParseDuration(cmp.Or(c.Timeout, "0s"))
	out := []catalog.Check{}
	if c.HTTP != "" {
		out = append(out, catalog.Check{
			Kind: catalog.CheckHTTP, Target: c.HTTP, Expect: c.Expect,
			NoRedirects: c.Redirects != nil && !*c.Redirects,
			Interval:    interval, Timeout: timeout,
		})
	}
	if c.TCP != "" {
		out = append(out, catalog.Check{Kind: catalog.CheckTCP, Target: c.TCP, Interval: interval, Timeout: timeout})
	}
	if c.DNS != "" {
		var resolver string
		if c.Resolver != "" {
			resolver, _ = resolverAddr(c.Resolver)
		}
		out = append(out, catalog.Check{Kind: catalog.CheckDNS, Target: c.DNS, Resolver: resolver, Interval: interval, Timeout: timeout})
	}
	if c.Push != "" {
		out = append(out, catalog.Check{Kind: catalog.CheckPush, Target: c.Push, Interval: interval})
	}
	return out
}

// ValidateCheck valida un check con las mismas reglas que el archivo; key
// es el nombre del servicio para los mensajes. La usa la interfaz para los
// servicios externos que se crean ahí.
func ValidateCheck(key string, c *Check) error {
	var errs []error
	validateCheck(key, c, func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) })
	return errors.Join(errs...)
}

// ValidURL dice si raw es una URL http o https absoluta, como las del
// archivo.
func ValidURL(raw string) error { return checkURL(raw) }

// Checks pasa un check ya validado a los de catalog (ver FileServices).
func (c *Check) Checks() []catalog.Check { return c.checks() }

// IsOtherGroup dice si name es el nombre del grupo de las tarjetas sin grupo, en
// cualquiera de los dos idiomas: valen los dos, cualquiera sea el elegido.
func IsOtherGroup(name string) bool {
	return strings.EqualFold(name, "Other") || strings.EqualFold(name, "Otros")
}
