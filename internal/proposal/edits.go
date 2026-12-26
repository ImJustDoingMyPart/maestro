// Package proposal tiene la parte sin efectos de las propuestas de un agente
// de IA: aplica reemplazos de texto a un compose que el agente solo vio
// censurado, y dice qué riesgos agrega el resultado. No lee ni escribe nada.
package proposal

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
	"github.com/ImJustDoingMyPart/maestro/internal/redact"
)

// Topes de una propuesta. Son para que una persona la pueda leer entera
// antes de aprobarla, no solo para acotar la base.
const (
	MaxEdits    = 20
	MaxEditSize = 8 << 10
)

// Edit es un reemplazo de texto, como lo manda el agente. Old tiene que
// aparecer una sola vez en el archivo censurado.
type Edit struct {
	Old string
	New string
}

// Op es un reemplazo ya ubicado: desde la línea Line (desde 0), las líneas
// Old pasan a ser New. Guarda solo líneas que la censura no tocó, así que
// una lista de Op no lleva secretos del archivo y sirve para ir y para
// volver (Apply y Revert).
type Op struct {
	Line int      `json:"line"`
	Old  []string `json:"old"`
	New  []string `json:"new"`
}

// Locate ubica edits en el archivo real a partir de shown, su versión
// censurada, que es la que el agente leyó. Devuelve los Op y el archivo
// resultante.
//
// La búsqueda se hace solo en shown: buscar en real dejaría adivinar un
// secreto probando coincidencias. Y el reemplazo pasa a real solo si todas
// las líneas que toca son iguales en las dos versiones: en una censurada, el
// agente no sabe qué está pisando. Cada edit se aplica sobre el resultado del
// anterior.
func Locate(real, shown string, edits []Edit) ([]Op, string, error) {
	switch {
	case len(edits) == 0:
		return nil, "", errors.New(i18n.T("there are no edits", "no hay reemplazos"))
	case len(edits) > MaxEdits:
		return nil, "", fmt.Errorf(i18n.T("too many edits: at most %d", "demasiados reemplazos: como mucho %d"), MaxEdits)
	}
	r, s := strings.Split(real, "\n"), strings.Split(shown, "\n")
	if len(r) != len(s) {
		// La censura trabaja línea por línea; si alguna vez deja de hacerlo,
		// no hay forma segura de saber qué línea es cuál.
		return nil, "", errors.New(i18n.T("this file cannot be edited through a proposal", "este archivo no se puede cambiar con una propuesta"))
	}

	var ops []Op
	for i, e := range edits {
		op, err := locate(r, s, e)
		if err != nil {
			return nil, "", fmt.Errorf(i18n.T("edit %d: %w", "reemplazo %d: %w"), i+1, err)
		}
		end := op.Line + len(op.Old)
		r = slices.Replace(r, op.Line, end, op.New...)
		s = slices.Replace(s, op.Line, end, op.New...)
		ops = append(ops, op)
	}
	out := strings.Join(r, "\n")
	if out == real {
		return nil, "", errors.New(i18n.T("the edits do not change anything", "los reemplazos no cambian nada"))
	}
	return ops, out, nil
}

func locate(real, shown []string, e Edit) (Op, error) {
	if len(e.Old) > MaxEditSize || len(e.New) > MaxEditSize {
		return Op{}, fmt.Errorf(i18n.T("too long: at most %d bytes", "demasiado largo: como mucho %d bytes"), MaxEditSize)
	}
	if strings.TrimSpace(e.Old) == "" {
		return Op{}, errors.New(i18n.T("old_text is empty", "old_text está vacío"))
	}
	if redact.HasMark(e.New) {
		return Op{}, errors.New(i18n.T("new_text has a redaction mark: it would be written to the file in place of the real value. Leave redacted lines out of the edit", "new_text tiene una marca de censura: quedaría escrita en el archivo en lugar del valor real. Dejá las líneas censuradas afuera del reemplazo"))
	}
	if r, bad := Hidden(e.New); bad {
		return Op{}, fmt.Errorf(i18n.T("new_text has a control or invisible character (%U): whoever approves it could not see it", "new_text tiene un carácter de control o invisible (%U): quien aprueba no lo vería"), r)
	}

	text := strings.Join(shown, "\n")
	start := strings.Index(text, e.Old)
	if start < 0 {
		return Op{}, errors.New(i18n.T("old_text is not in the file. Copy it exactly from the report, spaces included", "old_text no está en el archivo. Copialo tal cual del informe, con sus espacios"))
	}
	if strings.Contains(text[start+1:], e.Old) {
		return Op{}, errors.New(i18n.T("old_text appears more than once: add lines around it until it is unique", "old_text aparece más de una vez: sumá líneas de alrededor hasta que sea único"))
	}

	// Un salto de línea que está en las dos puntas no cambia nada, y sin él
	// el reemplazo no toca la línea de al lado (que puede estar censurada).
	old, repl := e.Old, e.New
	if strings.HasSuffix(old, "\n") && strings.HasSuffix(repl, "\n") {
		old, repl = old[:len(old)-1], repl[:len(repl)-1]
	}
	if strings.HasPrefix(old, "\n") && strings.HasPrefix(repl, "\n") {
		old, repl = old[1:], repl[1:]
		start++
	}
	end := start + len(old)

	first := strings.Count(text[:start], "\n")
	last := first + strings.Count(old, "\n")
	for i := first; i <= last; i++ {
		if real[i] != shown[i] {
			return Op{}, fmt.Errorf(i18n.T("line %d has a redacted value and cannot be changed through a proposal. If that value is the problem, explain it in the reason", "la línea %d tiene un valor censurado y no se puede cambiar con una propuesta. Si el problema es ese valor, explicalo en el motivo"), i+1)
		}
	}
	from := strings.LastIndexByte(text[:start], '\n') + 1
	to := len(text)
	if n := strings.IndexByte(text[end:], '\n'); n >= 0 {
		to = end + n
	}
	return Op{
		Line: first,
		Old:  slices.Clone(real[first : last+1]),
		New:  strings.Split(text[from:start]+repl+text[end:to], "\n"),
	}, nil
}

// errMoved es que un Op no encuentra las líneas que espera.
var errMoved = i18n.NewError("the file is not the one the proposal was made for", "el archivo no es el de la propuesta")

// Apply rehace los cambios sobre el archivo para el que se ubicaron.
func Apply(content string, ops []Op) (string, error) {
	lines := strings.Split(content, "\n")
	for _, op := range ops {
		var err error
		if lines, err = swap(lines, op.Line, op.Old, op.New); err != nil {
			return "", err
		}
	}
	return strings.Join(lines, "\n"), nil
}

// Revert los deshace, del último al primero.
func Revert(content string, ops []Op) (string, error) {
	lines := strings.Split(content, "\n")
	for _, op := range slices.Backward(ops) {
		var err error
		if lines, err = swap(lines, op.Line, op.New, op.Old); err != nil {
			return "", err
		}
	}
	return strings.Join(lines, "\n"), nil
}

func swap(lines []string, at int, from, to []string) ([]string, error) {
	end := at + len(from)
	if at < 0 || end > len(lines) || !slices.Equal(lines[at:end], from) {
		return nil, errMoved
	}
	return slices.Replace(lines, at, end, to...), nil
}

// Hidden busca un carácter que no se ve o que cambia cómo se ve el resto:
// controles (salvo salto de línea y tabulación), invisibles y los que
// invierten el sentido de la lectura, con los que un diff muestra algo
// distinto de lo que se escribe.
func Hidden(s string) (rune, bool) {
	for i, r := range s {
		if r == utf8.RuneError {
			if _, n := utf8.DecodeRuneInString(s[i:]); n == 1 {
				return r, true
			}
		}
		if hidden(r) {
			return r, true
		}
	}
	return 0, false
}

func hidden(r rune) bool {
	return r != '\n' && r != '\t' && unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp)
}

// Clean saca esos caracteres de un texto que solo se muestra (el motivo y la
// evidencia).
func Clean(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if hidden(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, "")))
}

// MaskDiff censura un diff para mostrarlo y guardarlo: una línea del archivo
// real que la censura tapa sale tapada, y las demás, tal cual. Las que cambió
// la propuesta nunca son de las tapadas (Locate no lo permite), así que quien
// aprueba ve entero todo lo que cambia. Saca el encabezado de git, que es lo
// que hay antes del primer tramo: quien lo muestra no filtra nada, porque una
// línea agregada que empieza con "++ " se ve igual que un encabezado.
func MaskDiff(diff, real, shown string) string {
	r, s := strings.Split(real, "\n"), strings.Split(shown, "\n")
	if len(r) != len(s) {
		return ""
	}
	masked := map[string]string{}
	for i := range r {
		if r[i] != s[i] {
			masked[r[i]] = s[i]
		}
	}
	lines := strings.Split(diff, "\n")
	if first := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "@@") }); first > 0 {
		lines = lines[first:]
	}
	for i, l := range lines {
		if l == "" || !strings.ContainsRune(" +-", rune(l[0])) {
			// En el encabezado de un tramo ("@@ -1,3 +1,3 @@ services:") git
			// repite una línea del archivo, que puede ser una tapada.
			if at := strings.LastIndex(l, "@@"); strings.HasPrefix(l, "@@") && at > 0 {
				lines[i] = l[:at+2]
			}
			continue
		}
		if m, ok := masked[l[1:]]; ok {
			lines[i] = l[:1] + m
		}
	}
	return strings.Join(lines, "\n")
}
