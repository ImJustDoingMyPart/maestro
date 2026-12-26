package hub

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/agent"
)

// personalStatus le pasa al motor una foto de "pc" con ese estado.
func (b *alarmBench) personalStatus(d time.Duration, st HostStatus, sys agent.System) {
	b.now = b.now.Add(d)
	st.Name, st.Personal = "pc", true
	b.e.Observe(Snapshot{At: b.now, Hosts: []HostStatus{st}, Systems: map[string]agent.System{"pc": sys}})
}

// Un pedido que falla no empieza de nuevo la cuenta; faltar más de
// alarmGap, sí.
func TestAlarmaToleraUnFallo(t *testing.T) {
	hot := temps(cpuTemp(110))
	b := newAlarmBench(t)
	b.personalHold(90*time.Second, hot)
	b.personalStatus(15*time.Second, HostStatus{Err: "timeout"}, hot)
	b.personalHold(45*time.Second, hot)
	if got := b.level("temp/pc"); got != levelCrit {
		t.Errorf("con un fallo en el medio: %q", got)
	}

	b = newAlarmBench(t)
	b.personalHold(90*time.Second, hot)
	for range 10 {
		b.personalStatus(15*time.Second, HostStatus{Err: "timeout"}, hot)
	}
	b.personalHold(45*time.Second, hot)
	if got := b.level("temp/pc"); got != "" {
		t.Errorf("después de un hueco largo: %q", got)
	}
}

// Una muestra que no avanza no abre ni cierra alarmas.
func TestAlarmaIgnoraMuestraVieja(t *testing.T) {
	b := newAlarmBench(t)
	old := HostStatus{OK: true, Stale: true}
	for range 40 {
		b.personalStatus(15*time.Second, old, temps(cpuTemp(110)))
	}
	if got := b.e.Active(); len(got) != 0 {
		t.Errorf("abrió con datos viejos: %+v", got)
	}
	b.personalHold(3*time.Minute, temps(cpuTemp(110)))
	b.personalStatus(15*time.Second, old, temps(cpuTemp(40)))
	if got := b.e.Active(); len(got) != 1 || !got[0].LastKnown {
		t.Errorf("con datos viejos: %+v", got)
	}
}

// La temperatura de un disco sale de SMART cada 10 minutos: hacen falta dos
// lecturas, no la misma repetida en cada muestra.
func TestDiscoCalienteDosLecturas(t *testing.T) {
	const key = "disk-temp/pve/S1"
	read := func(b *alarmBench, c float64) {
		b.hold(10*time.Minute, smartSys(agent.SMARTDisk{TempC: &c, At: b.now}))
	}
	b := newAlarmBench(t)
	read(b, 71)
	if got := b.level(key); got != "" {
		t.Fatalf("con una lectura: %q", got)
	}
	read(b, 72)
	if got := b.level(key); got != levelCrit || len(b.sent) != 1 {
		t.Fatalf("con dos: %q, %q", got, b.sent)
	}
	read(b, 50)
	if got := b.level(key); got != "" {
		t.Errorf("se enfrió y sigue: %q", got)
	}
	// Un pico entre dos lecturas normales no avisa.
	read(b, 71)
	read(b, 50)
	read(b, 71)
	if got := b.level(key); got != "" {
		t.Errorf("picos sueltos: %q", got)
	}
}

// Con la PC apagada, su alarma se lista como último dato y no pinta la
// campanita; al volver, sigue o se resuelve con lo que mida.
func TestAlarmaConLaPCApagada(t *testing.T) {
	b := newAlarmBench(t)
	s := &server{poller: fixedSnapshot(Snapshot{}), prefs: b.st, notif: b.st, alarms: b.e, logger: slog.New(slog.DiscardHandler)}
	b.personalHold(3*time.Minute, temps(cpuTemp(110)))
	if got := s.notifications(t.Context(), b.now); got.Level != StateDown || strings.Contains(got.Active[0].Detail, "último dato") {
		t.Fatalf("prendida: %+v", got)
	}
	b.personalStatus(time.Hour, HostStatus{Err: "no route to host"}, agent.System{})
	got := s.notifications(t.Context(), b.now)
	if got.Level != "" || len(got.Active) != 1 || got.Active[0].Level != StateStopped || !strings.Contains(got.Active[0].Detail, "último dato conocido") {
		t.Errorf("apagada: %+v", got)
	}
	b.personalTick(15*time.Second, temps(cpuTemp(40)))
	if got := b.e.Active(); len(got) != 0 {
		t.Errorf("volvió fría y sigue: %+v", got)
	}
}

// En un servidor que no responde, la alarma conserva su color.
func TestAlarmaConElServidorCaido(t *testing.T) {
	b := newAlarmBench(t)
	b.tick(15*time.Second, fsSys(96))
	b.now = b.now.Add(15 * time.Second)
	b.e.Observe(Snapshot{At: b.now, Hosts: []HostStatus{{Name: "pve", Err: "x"}}})
	if got := b.e.Active(); len(got) != 1 || !got[0].LastKnown || got[0].Off {
		t.Errorf("%+v", got)
	}
}

func TestPollerMuestraVieja(t *testing.T) {
	t0 := time.Unix(1_800_000_000, 0)
	vm := &fakeAgent{sys: &agent.System{At: t0.Add(-time.Hour)}} // la hora del agent no importa
	p := newPoller(map[string]agentClient{"vm": vm}, nil, slog.New(slog.DiscardHandler))
	at := func(d time.Duration) HostStatus {
		p.now = func() time.Time { return t0.Add(d) }
		p.poll(context.Background())
		return p.Snapshot().Hosts[0]
	}
	if at(0).Stale || at(time.Minute).Stale {
		t.Error("vieja antes de tiempo")
	}
	if h := at(75 * time.Second); !h.Stale || !h.OK || h.Fresh() {
		t.Errorf("no avanza hace 75 s: %+v", h)
	}
	vm.mu.Lock()
	vm.sys = &agent.System{At: t0}
	vm.mu.Unlock()
	if at(90 * time.Second).Stale {
		t.Error("llegó una nueva y sigue vieja")
	}
}

func TestPollerPrendidaSinAgent(t *testing.T) {
	pc := &fakeAgent{err: fmt.Errorf("dial: %w", syscall.ECONNREFUSED)}
	p := newPoller(map[string]agentClient{"pc": pc}, nil, slog.New(slog.DiscardHandler))
	host := func() HostStatus {
		p.poll(context.Background())
		return p.Snapshot().Hosts[0]
	}
	if h := host(); !h.AgentDown || h.OK {
		t.Errorf("conexión rechazada: %+v", h)
	}
	pc.set(nil, errors.New("no route to host"))
	if h := host(); h.AgentDown {
		t.Errorf("apagada: %+v", h)
	}
	pc.set(nil, nil)
	if h := host(); h.AgentDown || !h.OK {
		t.Errorf("de vuelta: %+v", h)
	}
}

// Un host apagado demora la vuelta en la que se cae y ninguna más; lo que
// contesta tarde entra en la siguiente, y no se le pide dos veces a la vez.
func TestPollerNoEsperaAlApagado(t *testing.T) {
	slow := &slowAgent{gate: make(chan struct{})}
	vm := &fakeAgent{}
	p := newPoller(map[string]agentClient{"vm": vm, "pc": slow}, nil, slog.New(slog.DiscardHandler))
	p.gracia = 10 * time.Millisecond
	p.tried["pc"] = true // ya había fallado

	for range 3 {
		done := make(chan struct{})
		go func() { p.poll(context.Background()); close(done) }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("la vuelta espera al apagado")
		}
		if !p.Snapshot().HostOK("vm") {
			t.Fatal("falta el que sí responde")
		}
	}
	if !p.inFlight["pc"] || len(p.inFlight) != 1 {
		t.Errorf("en curso: %v", p.inFlight)
	}
	close(slow.gate)
	deadline := time.Now().Add(5 * time.Second)
	for {
		p.poll(context.Background())
		if h := p.Snapshot().Hosts[0]; h.Name == "pc" && h.Err != "" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("lo que contestó tarde no entró")
		}
	}
}

func TestHardwareEstadoDelHost(t *testing.T) {
	hw := buildHardware(Snapshot{Hosts: []HostStatus{{Name: "pc", Personal: true, AgentDown: true}, {Name: "vm", OK: true, Stale: true}}}, time.Now())
	if !hw[0].AgentDown || !hw[1].Stale {
		t.Errorf("%+v", hw)
	}
}
