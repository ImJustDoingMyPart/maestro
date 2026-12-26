package collect

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/agent"
	"github.com/ImJustDoingMyPart/maestro/internal/procfs"
)

// stuckUnits no vuelve hasta que se cierra gate, aunque se cancele el
// contexto: como un proceso trabado en el kernel.
type stuckUnits struct{ gate chan struct{} }

func (s stuckUnits) Units(context.Context) ([]agent.Unit, error) {
	<-s.gate
	return []agent.Unit{{Name: "a.service"}}, nil
}

// Una fuente trabada deja su error en la muestra; lo demás sigue saliendo,
// y cuando se destraba vuelven sus datos.
func TestFuenteTrabada(t *testing.T) {
	proc := t.TempDir()
	write(t, proc, "stat", "cpu 100 0 0 900 0 0 0 0\n")
	write(t, proc, "self/mounts", "")
	gate := make(chan struct{})
	c := New(Options{Interval: 60 * time.Millisecond, Proc: proc, Sys: t.TempDir(), Units: stuckUnits{gate}})
	at := time.Unix(1_800_000_000, 0)
	for range 4 {
		at = at.Add(15 * time.Second)
		c.sample(context.Background(), at)
	}
	s := c.System()
	if !s.At.Equal(at) || s.Metrics == nil {
		t.Errorf("la muestra no avanzó: %+v", s)
	}
	if len(s.Errors) != 1 || s.Units != nil {
		t.Errorf("errores %q, unidades %v", s.Errors, s.Units)
	}
	// Con una lectura en curso no se arranca otra ni se la espera.
	c.opts.Interval = time.Hour
	start := time.Now()
	c.sample(context.Background(), at.Add(15*time.Second))
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("esperó %v a la que venía demorada", d)
	}
	close(gate)
	deadline := time.Now().Add(5 * time.Second)
	for len(c.System().Units) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("se destrabó y sus datos no volvieron")
		}
		time.Sleep(time.Millisecond)
		c.sample(context.Background(), at.Add(30*time.Second))
	}
	if e := c.System().Errors; len(e) != 0 {
		t.Errorf("sigue con errores: %q", e)
	}
}

// Un hijo que se queda con la salida abierta no deja esperando al agent.
func TestCommandNoEsperaAlHijo(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := command(ctx, "sh", "-c", "sleep 20 & sleep 20").Output(); err == nil {
		t.Error("tenía que fallar")
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("tardó %v", d)
	}
}

func TestJobPanico(t *testing.T) {
	var j job[int]
	j.start(context.Background(), time.Minute, func(context.Context) (int, error) { panic("boom") })
	if _, err := j.wait(make(chan struct{})); err == nil {
		t.Error("el pánico no volvió como error")
	}
}

// El número de hwmon cambia al reiniciar; el nombre de cada sensor no.
func TestSensorLabels(t *testing.T) {
	a := procfs.Temp{Chip: "spd5118", Label: "temp1", Path: "i2c-19/19-0051"}
	b := procfs.Temp{Chip: "spd5118", Label: "temp1", Path: "i2c-19/19-0053"}
	cpu := procfs.Temp{Chip: "k10temp", Label: "Tctl", Path: "z"}
	if got := sensorLabels([]procfs.Temp{cpu, a, b}); !slices.Equal(got, []string{"Tctl", "temp1", "temp1 (2)"}) {
		t.Errorf("%q", got)
	}
	if got := sensorLabels([]procfs.Temp{b, cpu, a}); !slices.Equal(got, []string{"temp1 (2)", "Tctl", "temp1"}) {
		t.Errorf("con otro orden: %q", got)
	}
}
