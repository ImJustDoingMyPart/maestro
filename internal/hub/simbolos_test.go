package hub

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// La interfaz dibuja con Lucide, y el hub manda nombres de Material Symbols
// cuando no hay logo (deployed_code, hard_drive…). Cada nombre que el hub
// puede poner tiene que estar en web/src/app/lib/simbolos.ts: si no, la
// tarjeta queda con las iniciales. El test junta del código del hub los
// literales que terminan en un ícono: lo que devuelven las funciones
// …Icon, el campo Icon de un literal, la asignación a .Icon y el ícono de
// newTile.
func TestSimbolosDelHub(t *testing.T) {
	ts, err := os.ReadFile("../../web/src/app/lib/simbolos.ts")
	if err != nil {
		t.Fatal(err)
	}
	conocidos := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^  ([a-z0-9_]+): [A-Za-z0-9]+,$`).FindAllSubmatch(ts, -1) {
		conocidos[string(m[1])] = true
	}
	if len(conocidos) < 10 {
		t.Fatalf("simbolos.ts: leí %d nombres, ¿cambió el formato?", len(conocidos))
	}

	usados := iconosDelHub(t)
	if len(usados) < 10 {
		t.Fatalf("encontré %d íconos en el hub, ¿cambió la forma de ponerlos?", len(usados))
	}
	for nombre, donde := range usados {
		if !conocidos[nombre] {
			t.Errorf("%s: el ícono %q no está en web/src/app/lib/simbolos.ts", donde, nombre)
		}
	}
}

// iconosDelHub devuelve cada nombre de ícono literal del paquete, con
// dónde aparece.
func iconosDelHub(t *testing.T) map[string]string {
	t.Helper()
	archivos, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	out := map[string]string{}
	agregar := func(e ast.Expr) {
		lit, ok := e.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return
		}
		v, err := strconv.Unquote(lit.Value)
		if err == nil && v != "" {
			out[v] = fset.Position(lit.Pos()).String()
		}
	}
	for _, a := range archivos {
		if strings.HasSuffix(a, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, a, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncDecl:
				if strings.HasSuffix(n.Name.Name, "Icon") && n.Body != nil {
					ast.Inspect(n.Body, func(m ast.Node) bool {
						if r, ok := m.(*ast.ReturnStmt); ok {
							for _, e := range r.Results {
								agregar(e)
							}
						}
						return true
					})
				}
			case *ast.KeyValueExpr:
				if k, ok := n.Key.(*ast.Ident); ok && k.Name == "Icon" {
					agregar(n.Value)
				}
			case *ast.AssignStmt:
				for i, l := range n.Lhs {
					if s, ok := l.(*ast.SelectorExpr); ok && s.Sel.Name == "Icon" && i < len(n.Rhs) {
						agregar(n.Rhs[i])
					}
				}
			case *ast.CallExpr:
				if id, ok := n.Fun.(*ast.Ident); ok && id.Name == "newTile" && len(n.Args) > 2 {
					agregar(n.Args[2])
				}
			}
			return true
		})
	}
	return out
}
