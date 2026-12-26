// Package redact censura secretos en el compose, el .env y el texto libre
// (logs, motivos, URLs) que van al informe para IA. El informe está hecho
// para salir del servidor, así que la censura se equivoca a favor de
// censurar: un valor de más tapado es una molestia; uno de menos, un
// secreto filtrado.
//
// No hay modo sin censura: quien necesita el valor real lo ve en la pestaña
// Compose, con sesión.
package redact

import (
	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Mark reemplaza a cada valor censurado.
func Mark() string { return i18n.T("[redacted]", "[censurado]") }

// HasMark dice si s tiene la marca de censura, en cualquiera de los dos
// idiomas (el del hub puede haber cambiado desde que se leyó el texto).
func HasMark(s string) bool {
	return strings.Contains(s, "[redacted]") || strings.Contains(s, "[censurado]")
}

// variableRe es el uso de una variable en un compose: $VAR o ${VAR…}.
var variableRe = regexp.MustCompile(`\$\{?([A-Za-z_][A-Za-z0-9_]*)`)

// References son los nombres de las variables que usa una línea de compose.
// Una escapada ($$VAR, que compose no reemplaza) también cuenta: el
// contenedor la resuelve al correr.
func References(line string) []string {
	var out []string
	for _, m := range variableRe.FindAllStringSubmatch(line, -1) {
		out = append(out, m[1])
	}
	return out
}

// minKnownLen es el largo mínimo de un valor del .env para buscarlo en el
// resto del texto. Uno más corto taparía pedazos de cualquier línea.
const minKnownLen = 4

// Redactor censura un stack: primero el .env (Env), que le enseña los
// valores secretos, y después el compose (Compose) y el texto libre (Text),
// donde esos valores se tapan aunque aparezcan sin su nombre. El valor cero
// sirve, sin .env.
//
// No es seguro para varias goroutines: Env cambia lo que sabe.
type Redactor struct {
	known []string        // valores secretos del .env, del más largo al más corto
	names map[string]bool // variables del .env censuradas
}

// SecretName dice si el nombre de una variable, clave o parámetro parece de
// un secreto: contiene password, passwd, passphrase, secret, token,
// credential, private, apikey o requirepass, o tiene una palabra pass, pwd,
// pw, key, auth o salt (las palabras se separan por _, ., -, espacios y mayúsculas:
// "DB_PASS", "homepage.widget.key", "apiKey"). Los que terminan en _FILE
// son rutas (la convención de Docker para los secretos en archivo), no
// secretos.
func SecretName(name string) bool {
	lower := strings.ToLower(name)
	if strings.HasSuffix(lower, "_file") {
		return false
	}
	for _, s := range []string{"password", "passwd", "passphrase", "secret", "token", "credential", "private", "apikey", "requirepass"} {
		if strings.Contains(lower, s) {
			return true
		}
	}
	for _, w := range words(name) {
		switch w {
		case "pass", "pwd", "pw", "key", "auth", "salt":
			return true
		}
	}
	return false
}

// RandomValue dice si un valor parece generado al azar (un token, una
// clave) aunque su nombre no lo delate (MAESTRO_PUSH_RESTIC=0c3f…): de 20
// caracteres o más, solo letras, dígitos y _+=-, con letras y dígitos
// mezclados, sin palabras de cinco letras o más entre los separadores, y
// más de 3,3 bits de entropía por carácter. Un UUID no cuenta
// (los logs y la configuración están llenos de IDs que no son secretos), ni
// algo con / o . (rutas, dominios, versiones).
func RandomValue(v string) bool {
	if len(v) < 20 || len(v) > 512 || uuidRe.MatchString(v) {
		return false
	}
	var letter, digit bool
	count := map[rune]int{}
	for _, c := range v {
		switch {
		case c >= '0' && c <= '9':
			digit = true
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z':
			letter = true
		case c == '_' || c == '+' || c == '=' || c == '-':
		default:
			return false
		}
		count[c]++
	}
	if !letter || !digit {
		return false
	}
	// Una palabra entre separadores (release-2024-candidate) es un nombre,
	// no un token.
	for _, seg := range strings.FieldsFunc(v, func(c rune) bool { return c == '-' || c == '_' }) {
		if len(seg) >= 5 && strings.IndexFunc(seg, func(c rune) bool { return !unicode.IsLetter(c) }) < 0 {
			return false
		}
	}
	var h float64
	for _, n := range count {
		p := float64(n) / float64(len(v))
		h -= p * math.Log2(p)
	}
	return h > 3.3
}

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// words parte un nombre en palabras en minúsculas: por separadores y por el
// paso de minúscula a mayúscula ("apiKey" → api, key).
func words(name string) []string {
	var out []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			out = append(out, strings.ToLower(string(cur)))
			cur = cur[:0]
		}
	}
	prevLower := false
	for _, r := range name {
		switch {
		case !unicode.IsLetter(r) && !unicode.IsDigit(r):
			flush()
			prevLower = false
			continue
		case unicode.IsUpper(r) && prevLower:
			flush()
		}
		cur = append(cur, r)
		prevLower = unicode.IsLower(r)
	}
	flush()
	return out
}

// harmless son valores que no se censuran aunque el nombre parezca de
// secreto: WEBUI_AUTH=true no esconde nada, y taparlo esconde información.
func harmless(v string) bool {
	switch strings.ToLower(v) {
	case "", "true", "false", "yes", "no", "on", "off", "0", "1", "null", "none", "~", "''", `""`:
		return true
	}
	return false
}

// Secret dice si una variable es secreta: por su nombre, o porque Env o
// Compose la censuraron por su valor.
func (r *Redactor) Secret(name string) bool { return SecretName(name) || r.names[name] }

// learn agrega un valor secreto para buscarlo en el resto del texto.
func (r *Redactor) learn(name, value string) {
	if r.names == nil {
		r.names = map[string]bool{}
	}
	r.names[name] = true
	if len(value) < minKnownLen || slices.Contains(r.known, value) {
		return
	}
	r.known = append(r.known, value)
	// El más largo primero: si uno contiene a otro, se tapa entero.
	slices.SortStableFunc(r.known, func(a, b string) int { return len(b) - len(a) })
}

// envLine es KEY=valor, con export opcional adelante.
var envLine = regexp.MustCompile(`^(\s*(?:export\s+)?)([A-Za-z_][A-Za-z0-9_.-]*)(\s*=\s*)(.*)$`)

// Env censura un .env: el valor de cada variable con nombre de secreto
// (SecretName), aunque ocupe varias líneas entre comillas. Los demás valores
// pasan por Text. Los valores censurados quedan aprendidos para Compose y
// Text.
func (r *Redactor) Env(content string) string {
	lines := strings.Split(content, "\n")
	for i := 0; i < len(lines); i++ {
		m := envLine.FindStringSubmatch(lines[i])
		if m == nil {
			lines[i] = r.Text(lines[i])
			continue
		}
		prefix, name, eq, value := m[1], m[2], m[3], m[4]
		if !SecretName(name) && !RandomValue(unquote(stripComment(strings.TrimSpace(value)))) {
			lines[i] = r.Text(lines[i])
			continue
		}
		raw := strings.TrimSpace(value)
		q := quote(raw)
		if q == 0 {
			// Sin comillas, un " #" empieza un comentario.
			if c := strings.Index(raw, " #"); c >= 0 {
				raw = strings.TrimSpace(raw[:c])
			}
			if !harmless(raw) {
				r.learn(name, raw)
				lines[i] = prefix + name + eq + Mark()
			}
			continue
		}
		// Entre comillas: puede seguir en las líneas de abajo hasta que
		// cierre.
		body, closed := raw[1:], false
		if end := strings.IndexByte(body, q); end >= 0 {
			body, closed = body[:end], true
		}
		j := i
		for !closed && j+1 < len(lines) {
			j++
			if end := strings.IndexByte(lines[j], q); end >= 0 {
				body += "\n" + lines[j][:end]
				closed = true
			} else {
				body += "\n" + lines[j]
			}
		}
		if harmless(body) {
			continue
		}
		for _, part := range strings.Split(body, "\n") {
			r.learn(name, strings.TrimSpace(part))
		}
		lines[i] = prefix + name + eq + string(q) + Mark() + string(q)
		lines = slices.Delete(lines, i+1, j+1)
	}
	return strings.Join(lines, "\n")
}

// quote devuelve la comilla con la que empieza v, o 0.
func quote(v string) byte {
	if v != "" && (v[0] == '"' || v[0] == '\'') {
		return v[0]
	}
	return 0
}

// composeEntry es una entrada de un mapa ("KEY: valor", también dentro de
// una lista) o de una lista de variables ("- KEY=valor", con o sin comillas
// alrededor).
var (
	composeMap  = regexp.MustCompile(`^(\s*(?:-\s+)?)(["']?)([A-Za-z_][A-Za-z0-9_.\-/]*)(["']?)(\s*:)(\s+(.*))?$`)
	composeList = regexp.MustCompile(`^(\s*-\s+)(["']?)([A-Za-z_][A-Za-z0-9_.\-/]*)=(.*)$`)
)

// Compose censura un compose.yml línea por línea, sin parsearlo, para que
// el resultado se lea igual que el archivo (comentarios incluidos):
//
//   - el valor de una clave o variable con nombre de secreto, salvo que sea
//     solo una referencia (${VAR}, ${VAR:?mensaje}, $VAR), que no dice
//     nada; un bloque (| o >) se tapa entero;
//   - el valor por defecto de ${VAR:-defecto} si VAR parece secreto o está
//     censurada en el .env;
//   - todo lo que tapa Text.
//
// Los valores censurados quedan aprendidos: una clave escrita acá y no en el
// .env también se tapa si vuelve a aparecer, en otra línea o en un log.
func (r *Redactor) Compose(content string) string {
	// Dos pasadas: la primera aprende, para que valga también en las líneas
	// de arriba de la que lo muestra.
	r.compose(content)
	return r.compose(content)
}

// plainWord es una palabra suelta en minúsculas.
var plainWord = regexp.MustCompile(`^[a-z]{1,12}$`)

// learnFrom aprende un valor del compose. Una palabra común que además está
// en otra línea (POSTGRES_PASSWORD: immich, en el stack de Immich) no: no
// protege nada y taparía el nombre del servicio en todos lados.
func (r *Redactor) learnFrom(content, name, value string) {
	if plainWord.MatchString(value) && strings.Count(content, value) > 1 {
		return
	}
	r.learn(name, value)
}

func (r *Redactor) compose(content string) string {
	lines := strings.Split(content, "\n")
	secretNext := false // la línea anterior es un flag de secreto suelto en una lista
	blockIndent := -1   // indentación de la clave cuyo bloque se está tapando
	blockName := ""
	flag := "" // el flag de la línea anterior
	for i, line := range lines {
		if blockIndent >= 0 {
			if strings.TrimSpace(line) == "" || indent(line) > blockIndent {
				if v := strings.TrimSpace(line); v != "" {
					r.learnFrom(content, blockName, v)
					lines[i] = line[:indent(line)] + Mark()
				}
				continue
			}
			blockIndent = -1
		}
		if m := listItemRe.FindStringSubmatch(line); m != nil {
			value := strings.TrimSpace(stripComment(m[2]))
			bare := unquote(value)
			wasNext, name := secretNext, flag
			flag = bare
			secretNext = flagRe.MatchString(bare) && SecretName(bare)
			if wasNext && !secretNext && !reference(bare) && !harmless(bare) {
				q := ""
				if c := quote(value); c != 0 {
					q = string(c)
				}
				r.learnFrom(content, name, bare)
				lines[i] = m[1] + q + Mark() + q
				continue
			}
		} else if strings.TrimSpace(line) != "" {
			secretNext = false
		}
		if m := composeList.FindStringSubmatch(line); m != nil && (SecretName(m[3]) || RandomValue(unquote(strings.TrimSpace(m[4])))) {
			q, value := m[2], strings.TrimSpace(m[4])
			if q != "" {
				value = strings.TrimSuffix(value, q)
			}
			if !reference(value) && !harmless(value) {
				r.learnFrom(content, m[3], value)
				lines[i] = m[1] + q + m[3] + "=" + Mark() + q
				continue
			}
		} else if m := composeMap.FindStringSubmatch(line); m != nil && m[6] != "" && (SecretName(m[3]) || RandomValue(unquote(strings.TrimSpace(stripComment(m[7]))))) {
			value := strings.TrimSpace(stripComment(m[7]))
			switch {
			case strings.HasPrefix(value, "|") || strings.HasPrefix(value, ">"):
				// El bloque va más adentro que la clave (que en una lista
				// está después del "- ").
				blockIndent, blockName = len(m[1]), m[3]
				continue
			case defaultRe.MatchString(unquote(value)) && defaultRe.FindString(unquote(value)) == unquote(value):
				// ${VAR:-defecto} entero: queda la referencia, se tapa el
				// defecto aunque VAR no parezca secreto.
				sub := defaultRe.FindStringSubmatch(unquote(value))
				if harmless(sub[3]) {
					break
				}
				q := ""
				if c := quote(value); c != 0 {
					q = string(c)
				}
				r.learnFrom(content, sub[1], sub[3])
				lines[i] = m[1] + m[2] + m[3] + m[4] + m[5] + " " + q + "${" + sub[1] + sub[2] + Mark() + "}" + q
				continue
			case !reference(unquote(value)) && !harmless(unquote(value)):
				q := ""
				if c := quote(value); c != 0 {
					q = string(c)
				}
				r.learnFrom(content, m[3], unquote(value))
				lines[i] = m[1] + m[2] + m[3] + m[4] + m[5] + " " + q + Mark() + q
				continue
			}
		}
		lines[i] = r.Text(line)
	}
	return strings.Join(lines, "\n")
}

func indent(line string) int { return len(line) - len(strings.TrimLeft(line, " \t")) }

// stripComment saca un comentario de YAML (" #" fuera de comillas).
func stripComment(v string) string {
	var q rune
	for i, c := range v {
		switch {
		case q != 0:
			if c == q {
				q = 0
			}
		case c == '"' || c == '\'':
			q = c
		case c == '#' && (i == 0 || v[i-1] == ' ' || v[i-1] == '\t'):
			return v[:i]
		}
	}
	return v
}

func unquote(v string) string {
	if len(v) >= 2 && quote(v) != 0 && v[len(v)-1] == v[0] {
		return v[1 : len(v)-1]
	}
	return v
}

// reference reconoce un valor que es solo una referencia a una variable sin
// valor por defecto: ${VAR}, ${VAR:?mensaje}, ${VAR?mensaje} o $VAR.
var referenceRe = regexp.MustCompile(`^\$(?:[A-Za-z_][A-Za-z0-9_]*|\{[A-Za-z_][A-Za-z0-9_]*(?::?\?[^}]*)?\})$`)

func reference(v string) bool { return referenceRe.MatchString(v) }

var (
	// ${VAR:-defecto}, ${VAR-defecto}, ${VAR:=defecto}, ${VAR:+alternativa}
	defaultRe = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(:?[-=+])([^}]*)\}`)
	// esquema://usuario:clave@ y esquema://token@
	urlCredRe = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.\-]*://)([^/\s:@'"]*)(:[^/\s@'"]*)?@`)
	// ?nombre=valor y &nombre=valor
	queryRe = regexp.MustCompile(`([?&;])([^=&\s?#]+)=([^&\s#"']+)`)
	// Authorization: Bearer xxx / Basic xxx
	bearerRe = regexp.MustCompile(`(?i)\b(bearer|basic)(\s+)([A-Za-z0-9._~+/=\-]{8,})`)
	// --nombre valor y "--nombre", "valor". El valor no empieza con "-" (otro
	// flag) ni con "$" o "[", como en assignRe.
	flagValueRe = regexp.MustCompile(`(--?[A-Za-z][A-Za-z0-9_.\-]*)(["']?\s*,\s*["']?|["']?\s+["']?)([^\s"',\-$\[][^\s"',\]]*)`)
	// Un elemento de una lista de YAML, y uno que es solo un flag.
	listItemRe = regexp.MustCompile(`^(\s*-\s+)(.*)$`)
	flagRe     = regexp.MustCompile(`^--?[A-Za-z][A-Za-z0-9_.\-]*$`)
	// Un JWT suelto: el encabezado en base64 siempre empieza con eyJ ("{\"").
	jwtRe = regexp.MustCompile(`\beyJ[A-Za-z0-9_\-]{8,}(?:\.[A-Za-z0-9_\-]*)*`)
	// Cookie: a=1; b=2 y Set-Cookie: a=1; Path=/ (hasta la comilla o el fin
	// de la línea), y cada par de adentro.
	cookieRe     = regexp.MustCompile(`(?i)\b((?:set-)?cookie["']?\s*[:=]\s*\[?["']?)([^"'\n]+)`)
	cookiePairRe = regexp.MustCompile(`([^=;\s]+)=([^;\s]+)`)
	// nombre="valor con espacios" y "nombre": "valor".
	quotedRe = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_.\-]*)("?\s*[=:]\s*)"([^"$\[][^"]*)"`)
	// nombre=valor, nombre: valor, "nombre":"valor". El valor no empieza
	// con "$" (una referencia), "[" (ya censurado) ni "-", "?", "=" o "+"
	// (el resto de ${VAR:-…} o ${VAR:?…}).
	assignRe = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_.\-]*)("?\s*[=:]\s*"?)([^\s"',;&}\-$\[?=+][^\s"',;&}]*)`)
)

// replaceKnown tapa un valor secreto en s, también si el programa que lo
// repite lo pasó a otras mayúsculas. Una palabra común en minúsculas se busca
// tal cual: con DB_PASSWORD=postgres taparía todos los POSTGRES_USER.
func replaceKnown(s, v string) string {
	low, lowV := strings.ToLower(s), strings.ToLower(v)
	if plainWord.MatchString(v) || len(low) != len(s) || len(lowV) != len(v) {
		return strings.ReplaceAll(s, v, Mark())
	}
	var b strings.Builder
	for {
		i := strings.Index(low, lowV)
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		b.WriteString(s[:i])
		b.WriteString(Mark())
		s, low = s[i+len(v):], low[i+len(v):]
	}
}

// Text censura texto libre (una línea de log, un motivo, una URL): los
// valores secretos que aprendieron Env y Compose, credenciales en URLs, parámetros de
// query y asignaciones con nombre de secreto (password=…, "token":"…"),
// argumentos (--password …), valores por defecto secretos de ${VAR:-…},
// tokens de Authorization, JWT y cookies.
func (r *Redactor) Text(s string) string {
	for _, v := range r.known {
		s = replaceKnown(s, v)
	}
	s = defaultRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := defaultRe.FindStringSubmatch(m)
		if (SecretName(sub[1]) || r.names[sub[1]]) && !harmless(sub[3]) && !reference(sub[3]) {
			return "${" + sub[1] + sub[2] + Mark() + "}"
		}
		return m
	})
	s = urlCredRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := urlCredRe.FindStringSubmatch(m)
		if sub[3] == "" { // solo usuario: puede ser un token (https://<token>@github.com)
			if sub[2] == "" || reference(sub[2]) {
				return m
			}
			return sub[1] + Mark() + "@"
		}
		if reference(sub[3][1:]) {
			return m
		}
		return sub[1] + sub[2] + ":" + Mark() + "@"
	})
	s = queryRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := queryRe.FindStringSubmatch(m)
		if SecretName(sub[2]) && !harmless(sub[3]) && !reference(sub[3]) {
			return sub[1] + sub[2] + "=" + Mark()
		}
		return m
	})
	s = jwtRe.ReplaceAllLiteralString(s, Mark())
	s = bearerRe.ReplaceAllString(s, "${1}${2}"+Mark())
	s = cookieRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := cookieRe.FindStringSubmatch(m)
		return sub[1] + cookiePairRe.ReplaceAllString(sub[2], "${1}="+Mark())
	})
	s = flagValueRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := flagValueRe.FindStringSubmatch(m)
		if SecretName(sub[1]) && !harmless(sub[3]) {
			return sub[1] + sub[2] + Mark()
		}
		return m
	})
	s = quotedRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := quotedRe.FindStringSubmatch(m)
		if SecretName(sub[1]) && !harmless(sub[3]) {
			return sub[1] + sub[2] + `"` + Mark() + `"`
		}
		return m
	})
	s = assignRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := assignRe.FindStringSubmatch(m)
		if SecretName(sub[1]) && !harmless(sub[3]) {
			return sub[1] + sub[2] + Mark()
		}
		return m
	})
	return s
}
