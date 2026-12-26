package hub

import (
	"strings"
	"testing"
)

// Los errores de compose que dejaban leer un secreto en la auditoría del
// 2026-12-26: el valor vuelve en minúsculas, cortado o demasiado corto.
func TestComposeWords(t *testing.T) {
	const shown = "services:\n  web:\n    image: nginx:1\n"
	for in, want := range map[string]string{
		"services.web.ports.0 invalid proto: hunterdos99clave": "services.web.ports.0 invalid proto: [censurado]",
		"invalid IP address: abcd":                             "invalid IP address: [censurado]",
		"invalid size: 'a7Z'":                                  "invalid size: [censurado]",
		"invalid port: ab cd ef":                               "invalid port: [censurado]",
		"yaml: line 12: did not find expected key":             "yaml: line 12: did not find expected key",
		"invalid port 8443":                                    "invalid port [censurado]",
		`service "web" refers to undefined network otra`:       `service "web" refers to undefined network [censurado]`,
		"services.otro.ports[0] must be a string":              "services.[censurado].ports[0] must be a string",
		"services.web.ports[0] must be a string":               "services.web.ports[0] must be a string",
	} {
		if got := composeWords(in, shown); got != want {
			t.Errorf("%q: %q, quería %q", in, got, want)
		}
	}
}

func TestHideQuoted(t *testing.T) {
	const msg = `exec: "HuntErDos99Clave": executable file not found`
	if got := startError(msg); strings.Contains(got, "Hunt") {
		t.Errorf("startError: %s", got)
	}
	for _, s := range []string{`exec: "/app/x.sh": not found`, `exec: "curl": not found`} {
		if got := startError(s); got != s {
			t.Errorf("startError: %s", got)
		}
	}
	if got := hideQuoted(`exec: "curl": no`, false); strings.Contains(got, "curl") {
		t.Errorf("hideQuoted: %s", got)
	}
}
