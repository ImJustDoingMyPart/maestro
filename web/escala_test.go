package web

// Control de la escala de la interfaz nueva (Tailwind, app.css). Borrar el
// tema de Tailwind no alcanza: los espacios son un multiplicador (p-13
// vale), un valor arbitrario (p-[13px]) pasa siempre y una clase que no
// existe no da error, solo no genera CSS. Estos tests recorren las clases
// de los .svelte y .ts y fallan con:
//
//   - un valor arbitrario en una utilidad (p-[13px], bg-(--x)); los
//     corchetes en una variante (data-[state=open]:, [&_svg]:) sí van,
//     porque eligen a qué elemento se aplica y no qué valor toma, y
//     también las variables --bits-…, que son la posición y el tamaño que
//     bits-ui calcula para un menú (datos, como un style:prop={dato});
//   - un número de espacio fuera de la grilla (escalaEspacios);
//   - un color escrito fuera de app.css;
//   - un style="…" fijo (style:prop={dato} sí: es un valor de los datos);
//   - una clase que no generó ninguna regla en el CSS compilado, lo que
//     atrapa errores de tipeo y utilidades que el tema borró (rounded-lg,
//     text-sm, shadow-md).
//
// Mientras convivan las dos interfaces, mira solo la nueva (dirsNuevos):
// la de hoy usa las clases de Beer CSS y maestro.css, que controla
// style_test.go.

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// dirsNuevos son las carpetas de la interfaz nueva.
var dirsNuevos = []string{"src/app/lib/components", "src/app/nuevo", "src/app/lib/utils.ts"}

// cssNuevo es el CSS compilado de la interfaz nueva; TestBundleAlDia
// controla que esté al día con src/.
const cssNuevo = "static/gen/app/nuevo.css"

// escalaEspacios son los números de espacio que existen: la grilla de 4 px
// de la escala (0.5 es la unión de 2 px).
var escalaEspacios = []string{"0", "0.5", "1", "2", "3", "4", "6", "8", "10", "16"}

// utilidadesDeEspacio son las utilidades que toman un número de la escala.
var utilidadesDeEspacio = regexp.MustCompile(`^-?(p[xytrblse]?|m[xytrblse]?|gap(-[xy])?|space-[xy]|w|h|size|min-[wh]|max-[wh]|inset(-[xy])?|top|right|bottom|left|start|end|translate-[xy]|scroll-[mp][xytrblse]?|indent|basis)-(\d+(\.\d+)?)$`)

// deBits es un valor arbitrario que solo lee una variable de bits-ui.
var deBits = regexp.MustCompile(`^[\w-]+-\(--bits-[\w-]+\)$`)

// porDefecto son los bloques defaultVariants de un tv(: sus cadenas son
// nombres de variantes, no clases.
var porDefecto = regexp.MustCompile(`defaultVariants:\s*\{[^}]*\}`)

// marcadores son clases que no generan CSS a propósito: nombran a un
// elemento para las variantes group-* y peer-*.
var marcadores = regexp.MustCompile(`^(group|peer)(/[\w-]+)?$`)

// scriptsConGanchos son los módulos que manejan un pedazo de la página
// por sus clases (el visor de logs y el editor de Compose, que sirven a las
// dos interfaces). Una clase que no genera CSS pasa si alguno la busca.
var scriptsConGanchos = []string{"src/viewer.ts", "src/compose.ts"}

// selectorDeClase es una clase dentro de un selector escrito en un texto:
// ".log-scroll", "textarea.editor-source", ".file-tabs [data-value]".
var selectorDeClase = regexp.MustCompile(`\.([a-z][\w-]*)`)

// ganchos son las clases que scriptsConGanchos buscan en sus querySelector.
func ganchos(t *testing.T) map[string]bool {
	g := map[string]bool{}
	for _, a := range scriptsConGanchos {
		src, err := os.ReadFile(a)
		if err != nil {
			t.Fatal(err)
		}
		for _, q := range regexp.MustCompile(`querySelector(?:All)?(?:<[^>]*>)?\("([^"]*)"\)`).FindAllStringSubmatch(string(src), -1) {
			for _, m := range selectorDeClase.FindAllStringSubmatch(q[1], -1) {
				g[m[1]] = true
			}
		}
	}
	return g
}

// claseLeida es una clase con el archivo y la línea donde aparece.
type claseLeida struct {
	clase   string
	archivo string
	linea   int
}

var (
	// class="…" sin expresiones; class={…} con expresión (de una línea o
	// varias, hasta la llave que cierra al mismo nivel se busca a mano).
	attrClase = regexp.MustCompile(`\bclass="([^"{]*)"`)
	// Literales de texto: "…", '…' y `…` sin ${}.
	literal = regexp.MustCompile("\"([^\"\\\\\\n]*)\"|'([^'\\\\\\n]*)'|`([^`$]*)`")
	// Colores escritos a mano.
	colorSuelto = regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b|\b(rgba?|hsla?|oklch|oklab|lab|lch|hwb)\(`)
	// style="…" fijo.
	estiloFijo = regexp.MustCompile(`\sstyle="`)
)

// archivosNuevos lista los .svelte y .ts de la interfaz nueva.
func archivosNuevos(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, d := range dirsNuevos {
		err := filepath.WalkDir(d, func(p string, e os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !e.IsDir() && (strings.HasSuffix(p, ".svelte") || strings.HasSuffix(p, ".ts")) {
				out = append(out, p)
			}
			return nil
		})
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	return out
}

// clasesDe saca las clases de un archivo: los class="…", las cadenas de un
// class={…} y las de las llamadas a tv( y cn(.
func clasesDe(nombre, src string) []claseLeida {
	var out []claseLeida
	// Se tapan con espacios, así las líneas siguen valiendo.
	src = porDefecto.ReplaceAllStringFunc(src, func(b string) string {
		return regexp.MustCompile(`[^\n]`).ReplaceAllString(b, " ")
	})
	add := func(texto string, off int) {
		linea := 1 + strings.Count(src[:off], "\n")
		for _, c := range strings.Fields(texto) {
			out = append(out, claseLeida{c, nombre, linea})
		}
	}
	literales := func(desde, hasta int) {
		for _, m := range literal.FindAllStringSubmatchIndex(src[desde:hasta], -1) {
			for g := 1; g <= 3; g++ {
				if m[2*g] < 0 {
					continue
				}
				fin := desde + m[1]
				// Una cadena entre "{" o "," y ":" es la clave de un
				// objeto ("icon-xs": …), no una clase; en un ternario
				// (ok ? "a" : "b") la precede "?" y sí lo es. Tampoco es
				// clase la de una comparación (estado === "down").
				antes := strings.TrimRight(src[:desde+m[0]], " \t\n")
				resto := strings.TrimLeft(src[fin:], " \t")
				if strings.HasPrefix(resto, ":") && (strings.HasSuffix(antes, "{") || strings.HasSuffix(antes, ",")) {
					continue
				}
				if strings.HasSuffix(antes, "==") || strings.HasSuffix(antes, "!=") {
					continue
				}
				add(src[desde+m[2*g]:desde+m[2*g+1]], desde+m[2*g])
			}
		}
	}
	for _, m := range attrClase.FindAllStringSubmatchIndex(src, -1) {
		add(src[m[2]:m[3]], m[2])
	}
	for _, abre := range []string{"class={", "tv(", "cn("} {
		for i := 0; ; {
			j := strings.Index(src[i:], abre)
			if j < 0 {
				break
			}
			ini := i + j + len(abre)
			fin := cierre(src, ini, abre[len(abre)-1])
			literales(ini, fin)
			i = ini
		}
	}
	return out
}

// cierre da dónde termina lo que abrió el carácter abre (una llave o un
// paréntesis) que empieza en ini, saltando las cadenas.
func cierre(src string, ini int, abre byte) int {
	cierra := map[byte]byte{'{': '}', '(': ')'}[abre]
	nivel := 1
	for i := ini; i < len(src); i++ {
		switch c := src[i]; c {
		case '"', '\'', '`':
			for i++; i < len(src) && src[i] != c; i++ {
				if src[i] == '\\' {
					i++
				}
			}
		case abre:
			nivel++
		case cierra:
			nivel--
			if nivel == 0 {
				return i
			}
		}
	}
	return len(src)
}

// utilidad separa una clase en sus variantes y la utilidad (lo que va
// después del último ":" que no está entre corchetes), sin el ! de
// importante.
func utilidad(c string) (variantes []string, u string) {
	nivel, ini := 0, 0
	for i := 0; i < len(c); i++ {
		switch c[i] {
		case '[', '(':
			nivel++
		case ']', ')':
			nivel--
		case ':':
			if nivel == 0 {
				variantes = append(variantes, c[ini:i])
				ini = i + 1
			}
		}
	}
	u = strings.TrimSuffix(strings.TrimPrefix(c[ini:], "!"), "!")
	return variantes, u
}

// problemaDeEscala dice qué tiene de malo una clase, o "" si nada.
func problemaDeEscala(c string) string {
	_, u := utilidad(c)
	if strings.ContainsAny(u, "[]()") && !deBits.MatchString(u) {
		return "valor arbitrario"
	}
	if m := utilidadesDeEspacio.FindStringSubmatch(u); m != nil {
		n := m[len(m)-2]
		if !slices.Contains(escalaEspacios, n) {
			return fmt.Sprintf("espacio %s fuera de la escala %v", n, escalaEspacios)
		}
	}
	return ""
}

func TestEscalaClases(t *testing.T) {
	archivos := archivosNuevos(t)
	if len(archivos) == 0 {
		t.Skip("todavía no hay interfaz nueva")
	}
	for _, a := range archivos {
		src, err := os.ReadFile(a)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range clasesDe(a, string(src)) {
			if p := problemaDeEscala(c.clase); p != "" {
				t.Errorf("%s:%d: %s: %s", c.archivo, c.linea, c.clase, p)
			}
		}
		for _, m := range colorSuelto.FindAllStringIndex(string(src), -1) {
			t.Errorf("%s:%d: color escrito a mano (%s): los colores salen de los roles de app.css", a, 1+bytes.Count(src[:m[0]], []byte("\n")), src[m[0]:m[1]])
		}
		for _, m := range estiloFijo.FindAllIndex(src, -1) {
			t.Errorf("%s:%d: style=\"…\" fijo: va una clase, o style:prop={dato} si sale de los datos", a, 1+bytes.Count(src[:m[0]], []byte("\n")))
		}
	}
}

// escapar escribe una clase como aparece en un selector de CSS.
func escapar(c string) string {
	var b strings.Builder
	for i, r := range c {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r == '-', r == '_', r > 127:
			b.WriteRune(r)
		case r >= '0' && r <= '9':
			if i == 0 {
				fmt.Fprintf(&b, "\\3%c ", r)
			} else {
				b.WriteRune(r)
			}
		default:
			b.WriteByte('\\')
			b.WriteRune(r)
		}
	}
	return b.String()
}

// TestClasesConRegla falla con una clase que no generó CSS: un error de
// tipeo o una utilidad que el tema no tiene.
func TestClasesConRegla(t *testing.T) {
	archivos := archivosNuevos(t)
	if len(archivos) == 0 {
		t.Skip("todavía no hay interfaz nueva")
	}
	css, err := os.ReadFile(cssNuevo)
	if err != nil {
		t.Fatalf("%v: correr go generate ./web", err)
	}
	vistas := map[string]bool{}
	g := ganchos(t)
	for _, a := range archivos {
		src, err := os.ReadFile(a)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range clasesDe(a, string(src)) {
			if vistas[c.clase] || marcadores.MatchString(c.clase) || g[c.clase] {
				continue
			}
			vistas[c.clase] = true
			if !bytes.Contains(css, []byte("."+escapar(c.clase))) {
				t.Errorf("%s:%d: %s no generó CSS (¿mal escrita, o el tema no tiene ese valor?)", c.archivo, c.linea, c.clase)
			}
		}
	}
}

// El lector de clases y las reglas tienen que ver lo que se plantó, o los
// tests de arriba no prueban nada.
func TestEscalaDetecta(t *testing.T) {
	src := `<script lang="ts">
	const v = tv({ base: "p-13 rounded-caja", variants: { size: { "icon-xs": "size-3.5 [&_svg]:size-4" } } });
</script>
<div class="gap-[13px] data-[state=open]:p-2" style="color: red"></div>
<span class={["px-2.5", ok && "bg-(--x)", "origin-(--bits-menu-origin)", e === "p-7" ? "p-9" : ""]}></span>`
	var got []string
	for _, c := range clasesDe("x.svelte", src) {
		if p := problemaDeEscala(c.clase); p != "" {
			got = append(got, c.clase)
		}
	}
	want := []string{"gap-[13px]", "p-13", "size-3.5", "px-2.5", "bg-(--x)", "p-9"}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("marcadas %v, quiero %v", got, want)
	}
	if !estiloFijo.MatchString(src) {
		t.Error("no vio el style fijo")
	}
	if escapar("data-[state=open]:p-2") != `data-\[state\=open\]\:p-2` || escapar("w-1/2") != `w-1\/2` || escapar("p-0.5") != `p-0\.5` {
		t.Error("escapar no escribe como un selector de CSS")
	}
}
