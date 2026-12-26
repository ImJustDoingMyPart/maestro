// Package selfid dice en qué contenedor corre este proceso, para no dejar
// que Maestro se actualice o se reinicie a sí mismo a mitad de una propuesta.
package selfid

import (
	"os"
	"regexp"
	"sync"
)

// containerRe es la carpeta que Docker monta en cada contenedor para
// /etc/hosts, /etc/hostname y /etc/resolv.conf. El hostname no alcanza: con
// network_mode: host, que es como corre el agent, es el del host.
var containerRe = regexp.MustCompile(`/containers/([0-9a-f]{64})/`)

// ID es el del contenedor propio; "" si no corre en uno o no se sabe.
var ID = sync.OnceValue(func() string {
	b, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return ""
	}
	return find(string(b))
})

func find(mountinfo string) string {
	if m := containerRe.FindStringSubmatch(mountinfo); m != nil {
		return m[1]
	}
	return ""
}
