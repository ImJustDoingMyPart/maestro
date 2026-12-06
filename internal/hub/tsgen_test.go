package hub

// Tipos de TypeScript para el JSON que el hub le manda a la interfaz,
// generados por reflexión desde los tipos de Go. Reflexión y no el código
// fuente porque así se ve la forma exacta que produce encoding/json: tags,
// omitempty, campos embebidos (con sus reglas de qué campo gana) y campos
// sin exportar que se caen. Un slice o un mapa nil sale como null, así que
// se tipan T[] | null.
//
// Un campo con el tag ts:"nonnull" se tipa sin el null: es la promesa de
// que el hub nunca lo manda vacío como nil (lo arma con make o le pone un
// valor), y vale escribirla en el struct, al lado del código que la cumple.
//
// TestTSGen compara lo generado con web/src/app/lib/api.gen.ts y falla si
// quedó viejo; con -update lo reescribe:
//
//	go test ./internal/hub -run TestTSGen -update

import (
	"encoding"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/agent"
	"github.com/ImJustDoingMyPart/maestro/internal/icons"
)

var updateTS = flag.Bool("update", false, "reescribe web/src/app/lib/api.gen.ts")

const tsOut = "../../web/src/app/lib/api.gen.ts"

// tsRoots son los tipos que la interfaz recibe; el resto sale de recorrerlos.
var tsRoots = []any{
	pageData{}, apiPortada{}, apiNotifications{}, metricsData{},
	logEvent{}, stateEvent{}, noticeEvent{}, runLine{}, runStarted{}, runEnd{}, iconHit{}, chartLine{},
	agent.CheckResult{}, agent.WriteResult{}, agent.ErrorBody{},
}

var (
	timeType      = reflect.TypeFor[time.Time]()
	jsonMarshaler = reflect.TypeFor[json.Marshaler]()
	textMarshaler = reflect.TypeFor[encoding.TextMarshaler]()
)

type tsGen struct {
	decl  map[string]string       // nombre en TypeScript -> declaración
	names map[reflect.Type]string // tipo de Go -> nombre en TypeScript
	owner map[string]reflect.Type // nombre en TypeScript -> tipo de Go, para ver choques
	err   []string
}

func newTSGen() *tsGen {
	return &tsGen{decl: map[string]string{}, names: map[reflect.Type]string{}, owner: map[string]reflect.Type{}}
}

func (g *tsGen) fail(format string, args ...any) {
	g.err = append(g.err, fmt.Sprintf(format, args...))
}

// name da el nombre en TypeScript de un tipo con nombre: el de Go con
// mayúscula inicial, y con el paquete adelante si no es del hub
// (AgentCheckResult).
func (g *tsGen) name(t reflect.Type) string {
	n := t.Name()
	if strings.ContainsAny(n, "[]") {
		g.fail("%s: los tipos genéricos no tienen traducción", t)
	}
	n = strings.ToUpper(n[:1]) + n[1:]
	if pkg := t.PkgPath(); !strings.HasSuffix(pkg, "/internal/hub") {
		p := pkg[strings.LastIndex(pkg, "/")+1:]
		n = strings.ToUpper(p[:1]) + p[1:] + n
	}
	if o, ok := g.owner[n]; ok && o != t {
		g.fail("%s y %s se llamarían los dos %s", o, t, n)
	}
	g.owner[n] = t
	return n
}

func (g *tsGen) typ(t reflect.Type) string {
	if t == timeType {
		g.decl["GoTime"] = "// Hora en RFC 3339. La hora cero de Go (0001-01-01T00:00:00Z) quiere decir \"sin hora\".\nexport type GoTime = string;"
		return "GoTime"
	}
	if t.Kind() != reflect.Pointer && t.Kind() != reflect.Interface {
		if t.Implements(jsonMarshaler) || reflect.PointerTo(t).Implements(jsonMarshaler) {
			g.fail("%s tiene MarshalJSON: hay que decir a mano qué forma tiene", t)
			return "unknown"
		}
		if t.Implements(textMarshaler) || reflect.PointerTo(t).Implements(textMarshaler) {
			return "string"
		}
	}
	switch t.Kind() {
	case reflect.Pointer:
		return g.typ(t.Elem()) + " | null"
	case reflect.Slice:
		if t.Elem().Kind() == reflect.Uint8 {
			return "string | null" // []byte va en base64
		}
		return g.elem(t.Elem()) + "[] | null"
	case reflect.Array:
		return g.elem(t.Elem()) + "[]"
	case reflect.Map:
		switch t.Key().Kind() {
		case reflect.String, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
			reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		default:
			if !t.Key().Implements(textMarshaler) {
				g.fail("%s: clave de mapa sin traducción", t)
			}
		}
		return "Record<string, " + g.typ(t.Elem()) + "> | null"
	case reflect.String:
		return g.alias(t, "string")
	case reflect.Bool:
		return g.alias(t, "boolean")
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return g.alias(t, "number")
	case reflect.Interface:
		return "unknown"
	case reflect.Struct:
		return g.strukt(t)
	}
	g.fail("%s: tipo sin traducción", t)
	return "unknown"
}

// elem es el tipo de un elemento de lista, entre paréntesis si es una unión.
func (g *tsGen) elem(t reflect.Type) string {
	s := g.typ(t)
	if strings.Contains(s, " | ") {
		return "(" + s + ")"
	}
	return s
}

// alias nombra los tipos básicos con nombre propio (type State string),
// que así se leen en el TypeScript.
func (g *tsGen) alias(t reflect.Type, base string) string {
	if t.PkgPath() == "" {
		return base
	}
	if n, ok := g.names[t]; ok {
		return n
	}
	n := g.name(t)
	g.names[t] = n
	g.decl[n] = fmt.Sprintf("export type %s = %s;", n, base)
	return n
}

func (g *tsGen) strukt(t reflect.Type) string {
	if t.Name() == "" {
		var b strings.Builder
		b.WriteString("{ ")
		for _, f := range g.fields(t) {
			fmt.Fprintf(&b, "%s%s: %s; ", f.name, f.opt, f.ts)
		}
		b.WriteString("}")
		return b.String()
	}
	if n, ok := g.names[t]; ok {
		return n
	}
	n := g.name(t)
	g.names[t] = n
	var b strings.Builder
	fmt.Fprintf(&b, "export interface %s {\n", n)
	for _, f := range g.fields(t) {
		fmt.Fprintf(&b, "  %s%s: %s;\n", f.name, f.opt, f.ts)
	}
	b.WriteString("}")
	g.decl[n] = b.String()
	return n
}

type tsField struct {
	name, opt, ts string
	depth         int
	tagged        bool
	index         int // orden en que aparece, como lo escribe encoding/json
}

// fields junta los campos de un struct como los ve encoding/json: los de
// un embebido sin tag suben al nivel del que lo contiene; si dos tienen el
// mismo nombre gana el menos profundo, a igual profundidad el que tiene tag,
// y si siguen empatados no sale ninguno.
// jsonName es el nombre JSON de un campo de Go, con la regla del código:
// la sigla del principio va en minúscula (ID → id, URL → url, VMID →
// vmid, HTTPCode → httpCode) y lo demás queda como está (LastOK → lastOK,
// ReportURL → reportURL).
var conRegla = map[string]bool{
	reflect.TypeFor[pageData]().PkgPath():  true,
	reflect.TypeFor[icons.Ref]().PkgPath(): true,
}

func jsonName(goName string) string {
	r := []rune(goName)
	n := 0
	for n < len(r) && r[n] >= 'A' && r[n] <= 'Z' {
		n++
	}
	switch {
	case n == len(r): // todo sigla
	case n > 1:
		n-- // la última mayúscula abre la palabra que sigue
	default:
		n = 1
	}
	return strings.ToLower(string(r[:n])) + string(r[n:])
}

func (g *tsGen) fields(t reflect.Type) []tsField {
	var all []tsField
	var walk func(t reflect.Type, depth int, viaPtr bool)
	walk = func(t reflect.Type, depth int, viaPtr bool) {
		for f := range t.Fields() {
			tag := f.Tag.Get("json")
			if tag == "-" {
				continue
			}
			name, opts, _ := strings.Cut(tag, ",")
			if f.Anonymous && name == "" {
				et := f.Type
				ptr := et.Kind() == reflect.Pointer
				if ptr {
					et = et.Elem()
				}
				if et.Kind() == reflect.Struct {
					walk(et, depth+1, viaPtr || ptr)
					continue
				}
			}
			if !f.IsExported() {
				continue
			}
			tf := tsField{name: name, depth: depth, tagged: name != "", index: len(all)}
			// La regla de nombres vale para los tipos del hub y de los
			// logos; el protocolo con los agents tiene la suya (snake_case).
			// Un nombre que se aparta a propósito lo dice con ts:"nombre".
			if conRegla[t.PkgPath()] && f.Tag.Get("ts") != "nombre" {
				if tf.name == "" {
					g.fail("%s.%s: sin tag json (va %q)", t, f.Name, jsonName(f.Name))
				} else if want := jsonName(f.Name); name != want {
					g.fail("%s.%s: el tag json es %q y la regla da %q", t, f.Name, name, want)
				}
			}
			if tf.name == "" {
				tf.name = f.Name
			}
			// omitempty u omitzero: el campo puede faltar. Un embebido por
			// puntero que es nil tampoco escribe sus campos.
			if viaPtr || strings.Contains(opts, "omitempty") || strings.Contains(opts, "omitzero") {
				tf.opt = "?"
			}
			tf.ts = g.typ(f.Type)
			if f.Tag.Get("ts") == "nonnull" {
				nn, ok := strings.CutSuffix(tf.ts, " | null")
				if !ok {
					g.fail("%s.%s: ts:\"nonnull\" en un campo que no puede ser null", t, f.Name)
				}
				tf.ts = nn
			}
			if strings.Contains(","+opts+",", ",string,") {
				tf.ts = "string"
			}
			all = append(all, tf)
		}
	}
	walk(t, 0, false)

	var out []tsField
	for _, f := range all {
		win := true
		for _, o := range all {
			if o.index == f.index || o.name != f.name {
				continue
			}
			if o.depth < f.depth || (o.depth == f.depth && o.tagged && !f.tagged) ||
				(o.depth == f.depth && o.tagged == f.tagged) {
				win = false
			}
		}
		if win {
			out = append(out, f)
		}
	}
	return out
}

func generateTS() (string, []string) {
	g := newTSGen()
	for _, r := range tsRoots {
		g.typ(reflect.TypeOf(r))
	}
	names := make([]string, 0, len(g.decl))
	for n := range g.decl {
		names = append(names, n)
	}
	slices.Sort(names)
	var b strings.Builder
	b.WriteString("// Tipos del JSON que manda el hub, generados desde Go por\n")
	b.WriteString("// internal/hub/tsgen_test.go: no se edita a mano. Para regenerarlo:\n")
	b.WriteString("//   go test ./internal/hub -run TestTSGen -update\n")
	for _, n := range names {
		b.WriteString("\n" + g.decl[n] + "\n")
	}
	return b.String(), g.err
}

func TestTSGen(t *testing.T) {
	got, errs := generateTS()
	for _, e := range errs {
		t.Error(e)
	}
	if len(errs) > 0 {
		return
	}
	if *updateTS {
		if err := os.WriteFile(tsOut, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(tsOut)
	if err != nil {
		t.Fatalf("%v: correr go test ./internal/hub -run TestTSGen -update", err)
	}
	if string(want) != got {
		t.Errorf("%s no está al día con los tipos de Go: correr go test ./internal/hub -run TestTSGen -update", tsOut)
	}
}

// TestTSGenEmbebidos fija las reglas de los campos embebidos contra lo que
// hace encoding/json de verdad.
func TestTSGenEmbebidos(t *testing.T) {
	type inner struct {
		A int
		B int `json:"b"`
		C int
	}
	type other struct {
		C int
	}
	type outer struct {
		inner
		*other
		A string // le gana al A embebido, que está más hondo
		D []int  `json:"d,omitempty"`
		e int
	}
	g := newTSGen()
	var got []string
	for _, f := range g.fields(reflect.TypeFor[outer]()) {
		got = append(got, f.name+f.opt+":"+f.ts)
	}
	// C está en inner y en other a la misma profundidad: no sale.
	want := []string{"b:number", "A:string", "d?:number[] | null"}
	if !slices.Equal(got, want) {
		t.Errorf("campos = %v, quiero %v", got, want)
	}
	b, _ := json.Marshal(outer{inner: inner{A: 1, B: 2, C: 3}, other: &other{C: 4}, A: "x"})
	if string(b) != `{"b":2,"A":"x"}` {
		t.Errorf("encoding/json cambió sus reglas: %s", b)
	}
}

// TestTSGenNonNull: el tag saca el null de un slice y es un error en un
// campo que nunca es null.
func TestTSGenNonNull(t *testing.T) {
	type ok struct {
		L []int `json:"l" ts:"nonnull"`
	}
	type mal struct {
		N int `json:"n" ts:"nonnull"`
	}
	g := newTSGen()
	if f := g.fields(reflect.TypeFor[ok]()); f[0].ts != "number[]" {
		t.Errorf("L = %s, quiero number[]", f[0].ts)
	}
	g.fields(reflect.TypeFor[mal]())
	if len(g.err) != 1 {
		t.Errorf("errores = %v, quiero uno por N", g.err)
	}
}
