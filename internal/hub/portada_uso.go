package hub

import (
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/agent"
	"github.com/ImJustDoingMyPart/maestro/internal/catalog"
	"github.com/ImJustDoingMyPart/maestro/internal/status"
	"github.com/ImJustDoingMyPart/maestro/internal/store"
)

// La tabla de la portada nueva (etapa 12) muestra por servicio su host, la
// CPU y la RAM de sus contenedores y una barra por cada una de las últimas
// 24 horas. Sale de lo que el hub ya tiene: la última muestra de cada agent
// (Snapshot.Systems) y los cambios de estado guardados.

// horasPortada es cuántas barras tiene la historia de un servicio, una por
// hora.
const horasPortada = 24

// Valores de una hora: arriba, con problemas, caído y sin datos (detenido
// o desconocido, que no cuentan como falla).
const (
	horaArriba    = 1.0
	horaProblemas = 0.5
	horaCaida     = 0.0
	horaSinDatos  = -1.0
)

// valorHora es el valor de un estado en una barra.
func valorHora(s status.State) float64 {
	switch s {
	case status.Up:
		return horaArriba
	case status.Degraded:
		return horaProblemas
	case status.Down:
		return horaCaida
	}
	return horaSinDatos
}

// peorHora junta dos valores de una misma hora: gana el que más falla, y
// sin datos solo queda si no hay otra cosa.
func peorHora(a, b float64) float64 {
	switch {
	case a == horaSinDatos:
		return b
	case b == horaSinDatos:
		return a
	}
	return min(a, b)
}

// horasDe arma las barras de un servicio con sus cambios de estado de las
// últimas 24 horas (del más viejo al más nuevo) y su estado de ahora. Una
// hora vale lo peor por lo que pasó en ella. Antes del primer cambio, el
// servicio estaba en el estado del que salió; sin cambios, estuvo todo el
// tiempo como está ahora.
func horasDe(events []store.StateEvent, now status.State, hasta time.Time) []float64 {
	out := make([]float64, horasPortada)
	desde := hasta.Add(-horasPortada * time.Hour)
	estado := now
	if len(events) > 0 {
		estado = status.State(events[0].From)
	}
	i := 0
	for h := range out {
		fin := desde.Add(time.Duration(h+1) * time.Hour)
		v := valorHora(estado)
		for ; i < len(events) && events[i].At.Before(fin); i++ {
			estado = status.State(events[i].To)
			v = peorHora(v, valorHora(estado))
		}
		out[h] = v
	}
	return out
}

// usoPortada completa cada tarjeta con el host, el uso de sus contenedores
// y sus horas. events son los cambios de estado de las últimas 24 horas de
// todos los servicios.
func usoPortada(groups []group, systems map[string]agent.System, events []store.StateEvent, statusOf func(string) status.Status, now time.Time) {
	stats := map[string]agent.ContainerStats{} // host/ID → la muestra
	for host, sys := range systems {
		for _, c := range sys.Containers {
			stats[host+"/"+c.ID] = c
		}
	}
	porServicio := map[string][]store.StateEvent{}
	for _, e := range events {
		porServicio[e.Service] = append(porServicio[e.Service], e)
	}
	for gi := range groups {
		for ci := range groups[gi].Services {
			c := &groups[gi].Services[ci]
			var cpu, mem float64
			medidos := 0
			for _, k := range c.containers {
				if s, ok := stats[k.Host+"/"+k.ID]; ok {
					cpu, mem = cpu+s.CPU, mem+float64(s.Mem)
					medidos++
				}
			}
			if medidos > 0 {
				c.CPU, c.Mem = &cpu, &mem
			}
			for i, id := range c.ids {
				h := horasDe(porServicio[id], statusOf(id).State, now)
				if i == 0 {
					c.Hours = h
					continue
				}
				for j := range h {
					c.Hours[j] = peorHora(c.Hours[j], h[j])
				}
			}
		}
	}
}

// contenedores son los contenedores de unos servicios, para sumar su uso.
func contenedores(svcs ...catalog.Service) []catalog.Container {
	var out []catalog.Container
	for _, s := range svcs {
		out = append(out, s.Containers...)
	}
	return out
}
