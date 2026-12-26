package hub

import (
	"regexp"
	"strings"

	"github.com/ImJustDoingMyPart/maestro/internal/redact"
)

// Lo que sale hacia el agente de IA sin que nadie lo apruebe no puede llevar
// el texto de compose ni el de Docker tal cual. Los dos repiten valores, y a
// veces los cambian (en minúsculas, cortados en los ":"), así que buscar los
// secretos conocidos no alcanza.

var (
	quotedText = regexp.MustCompile(`"[^"]*"|'[^']*'|` + "`[^`]*`")
	// Una ruta, o el nombre de un programa.
	plainQuoted = regexp.MustCompile(`^(?:\.{0,2}/[^\s$]*|[a-z][a-z.-]{0,20})$`)
)

// hideQuoted tapa lo que un mensaje cita entre comillas. Con plain deja las
// rutas y los nombres de programa, que dicen qué falta.
func hideQuoted(s string, plain bool) string {
	return quotedText.ReplaceAllStringFunc(s, func(q string) string {
		if in := q[1 : len(q)-1]; in == "" || plain && plainQuoted.MatchString(in) {
			return q
		}
		return q[:1] + redact.Mark() + q[len(q)-1:]
	})
}

// composeWords deja de un error de docker compose config solo las palabras de
// sus mensajes y las que ya están en known, un texto que el agente leyó
// censurado; el resto va tapado. Las que escribió el agente en su cambio no
// cuentan como conocidas: poniendo ahí una lista de claves posibles, el error
// diría cuál es.
func composeWords(out, known string) string {
	seen := map[string]bool{}
	for _, w := range wordRe.FindAllString(known, -1) {
		seen[w] = true
	}
	ok := func(w string) bool { return seen[w] || composeVocabulary[strings.ToLower(w)] }
	lines := strings.Split(strings.TrimSpace(out), "\n")
	for i, l := range lines {
		var words []string
		prev := ""
		for _, tok := range strings.Fields(l) {
			shown := tok
			core := strings.Trim(tok, `.,:;"'()\`+"`")
			switch {
			case core == "" && len(tok) == 1:
			case pathRe.MatchString(core):
				// La ruta de una clave: services.web.ports.0
				parts := strings.Split(core, ".")
				for j, p := range parts {
					if !indexRe.MatchString(p) && !ok(indexSuffix.ReplaceAllString(p, "")) {
						parts[j] = redact.Mark()
					}
				}
				shown = strings.Replace(tok, core, strings.Join(parts, "."), 1)
			case (prev == "line" || prev == "column") && indexRe.MatchString(core):
			case ok(core) && len(tok)-len(core) <= 3:
			default:
				shown = redact.Mark()
			}
			prev = core
			if shown == redact.Mark() && len(words) > 0 && words[len(words)-1] == shown {
				continue // no dice en cuántos pedazos venía
			}
			words = append(words, shown)
		}
		lines[i] = strings.Join(words, " ")
	}
	return strings.Join(lines, "\n")
}

var (
	wordRe      = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_-]*`)
	pathRe      = regexp.MustCompile(`^(?:services|networks|volumes|secrets|configs)\.\S+$`)
	indexRe     = regexp.MustCompile(`^\d{1,4}$`)
	indexSuffix = regexp.MustCompile(`\[\d{1,4}\]$`)
)

var composeVocabulary = func() map[string]bool {
	out := map[string]bool{}
	for w := range strings.FieldsSeq(`
a additional address after blank cast colons due following many messages to defaulting already alias allowed an anchor and any are array as at bad be boolean both block bool but by
can cannot character circular collection column compose conflicting container container_name containerport contains
could cycle decode decoding declared defined dependency depends did docker does duplicate duplicated either empty end
entry equal error escape exceeds expected external failed field file filename find first for format forbidden found from
greater has have host hostip hostport image in indentation integer interpolating interpolation into invalid ip is it its
items key keys length less level line list map mapping mappings match maximum merge minimum missing mode more mount must
name negative neither network networks no nor not nothing null number object of on one only option or out parse parser
parsing path pattern port ports positive project properties property proto protocol published range read reference
referenced refers required same scalar secret secrets section sequence service services set should simple size
specification specified specify start string strings syntax tab target than that the there this to token too top-level
type unable undefined unexpected unique unit unknown unmarshal unsupported use used using validating value values
variable version volume volumes was were when while with yaml
annotations build cap_add cap_drop command cpus deploy devices dns entrypoint env_file environment expose extra_hosts
healthcheck hostname interval ipam labels logging mem_limit memory network_mode pid privileged profiles read_only
resources restart retries security_opt shm_size start_period sysctls test timeout tmpfs ulimits user working_dir`) {
		out[w] = true
	}
	return out
}()
