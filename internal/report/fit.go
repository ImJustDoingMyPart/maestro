package report

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ImJustDoingMyPart/maestro/internal/loglevel"
)

const (
	// lineHead y lineTail son lo que queda de una línea de log larga: el
	// principio dice qué pasó, y el final de un JSON suele traer el error.
	lineHead = 380
	lineTail = 100
	// minLogs es lo que tienen los logs aunque el resto ya pase el tope: el
	// compose va entero, porque los reemplazos se copian de ahí.
	minLogs = 8000
	// lineCost es lo que suma cada línea además de su texto: nivel, hora y
	// cuántas veces se repite.
	lineCost = 60
)

// Fit arma el informe para que entre en unos max bytes, achicando solo los
// logs: junta las líneas que se repiten, recorta las larguísimas y, si no
// alcanza, deja afuera las más viejas. Los errores y los avisos tienen
// reservada la mitad del lugar.
func Fit(r Report, max int) string {
	logs := r.Logs
	r.Logs, r.compact = nil, true
	budget := max - len(Render(r))
	if budget < minLogs {
		budget = minLogs
	}
	r.Logs, r.leftOut = pick(group(logs), budget)
	return Render(r)
}

// variableRe es lo que cambia entre dos líneas iguales: números e
// identificadores.
var variableRe = regexp.MustCompile(`[A-Za-z0-9_-]*[0-9][A-Za-z0-9_-]*`)

// group junta las líneas que solo difieren en números e identificadores.
// Queda la última, con cuántas fueron y desde cuándo.
func group(lines []LogLine) []LogLine {
	type key struct{ container, text string }
	at := map[key]int{} // dónde quedó en out
	var out []LogLine
	for _, l := range slices.Backward(lines) {
		k := key{l.Container, variableRe.ReplaceAllString(l.Text, "#")}
		if i, ok := at[k]; ok {
			out[i].Count++
			out[i].Since = l.At
			continue
		}
		l.Count, l.Text = 1, shorten(l.Text)
		at[k] = len(out)
		out = append(out, l)
	}
	slices.Reverse(out)
	return out
}

func shorten(s string) string {
	if utf8.RuneCountInString(s) <= lineHead+lineTail {
		return s
	}
	r := []rune(s)
	return string(r[:lineHead]) + " …(" + strconv.Itoa(len(r)-lineHead-lineTail) + ")… " + string(r[len(r)-lineTail:])
}

// pick elige las líneas que entran en budget y dice cuántas quedaron afuera.
func pick(lines []LogLine, budget int) (out []LogLine, leftOut int) {
	keep := make([]bool, len(lines))
	take := func(limit int, want func(LogLine) bool) {
		for i, l := range slices.Backward(lines) {
			if keep[i] || !want(l) {
				continue
			}
			cost := len(l.Text) + len(l.Container) + lineCost
			if cost > limit {
				return
			}
			limit -= cost
			budget -= cost
			keep[i] = true
		}
	}
	take(budget/2, func(l LogLine) bool { return l.Level == loglevel.Error || l.Level == loglevel.Warn })
	take(budget, func(LogLine) bool { return true })
	for i, l := range lines {
		if keep[i] {
			out = append(out, l)
		} else {
			leftOut += max(l.Count, 1)
		}
	}
	return out, leftOut
}

// Missing dice qué líneas de quoted no están en ninguno de los textos. Quien
// cita puede haber cambiado espacios, mayúsculas o comillas, o escribir una
// frase con la cita adentro: entonces alcanza con que estén los pedazos entre
// comillas.
func Missing(quoted string, texts ...string) []string {
	hay := make([]string, len(texts))
	for i, t := range texts {
		hay[i] = plain(t)
	}
	has := func(s string) bool {
		return slices.ContainsFunc(hay, func(h string) bool { return strings.Contains(h, s) })
	}
	var out []string
	for l := range strings.Lines(quoted) {
		// Lo que agrega Fit no es de la línea: cuántas veces se repite y el
		// corte del medio.
		l = repeatRe.ReplaceAllString(l, "")
		found := true
		for _, piece := range cutRe.Split(l, -1) {
			p := strings.Trim(plain(piece), "\"'`«»“”>-*•. ")
			found = found && (utf8.RuneCountInString(p) < minQuote || has(p))
		}
		if found {
			continue
		}
		parts := quotedRe.FindAllStringSubmatch(plain(l), -1)
		if len(parts) > 0 && !slices.ContainsFunc(parts, func(m []string) bool { return !has(m[1]) }) {
			continue
		}
		out = append(out, strings.TrimSpace(l))
	}
	return out
}

// minQuote es desde qué largo se busca una cita: una más corta ("up:") no
// prueba nada.
const minQuote = 8

var (
	repeatRe = regexp.MustCompile(` ?\(×\d+[^)]*\)`)
	cutRe    = regexp.MustCompile(` ?…\(\d+\)… ?`)
)

var quotedRe = regexp.MustCompile("[\"`«“]([^\"`»”]{8,})[\"`»”]")

func plain(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
