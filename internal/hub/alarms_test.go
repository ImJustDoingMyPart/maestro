package hub

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/agent"
	"github.com/ImJustDoingMyPart/maestro/internal/catalog"
	"github.com/ImJustDoingMyPart/maestro/internal/store"
)

// alarmBench es un motor con su base, una hora que avanza a mano y lo que
// mandaría a Telegram.
type alarmBench struct {
	t    *testing.T
	st   *store.Store
	e    *alarmEngine
	now  time.Time
	sent []string
}

func newAlarmBench(t *testing.T) *alarmBench {
	t.Helper()
	st, _ := openStore(t)
	b := &alarmBench{t: t, st: st, now: time.UnixMilli(1_700_000_000_000)}
	b.restart()
	return b
}

// restart arma un motor nuevo sobre la misma base, como al reiniciar el hub.
func (b *alarmBench) restart() {
	b.t.Helper()
	e, err := newAlarmEngine(context.Background(), b.st, slog.New(slog.DiscardHandler))
	if err != nil {
		b.t.Fatal(err)
	}
	e.notify = func(a store.Alarm, resolved bool) {
		s := "abre " + a.Key
		if resolved {
			s = "resuelve " + a.Key
		}
		b.sent = append(b.sent, s)
	}
	b.e = e
}

// tick avanza d y le pasa al motor un host "pve" que responde, con sys.
func (b *alarmBench) tick(d time.Duration, sys agent.System) {
	b.now = b.now.Add(d)
	b.e.Observe(Snapshot{At: b.now, Hosts: []HostStatus{{Name: "pve", OK: true, LastOK: b.now}}, Systems: map[string]agent.System{"pve": sys}})
}

// hold repite una muestra cada 15 s durante d.
func (b *alarmBench) hold(d time.Duration, sys agent.System) {
	for range int(d / (15 * time.Second)) {
		b.tick(15*time.Second, sys)
	}
}

func (b *alarmBench) level(key string) string {
	for _, a := range b.e.Active() {
		if a.Key == key {
			return a.Level
		}
	}
	return ""
}

func tempSys(c float64) agent.System {
	return agent.System{Metrics: &agent.HostMetrics{Temps: []agent.TempValue{{Chip: "coretemp", Label: "Package id 0", Celsius: c}}}}
}

func TestAlarmaDeTemperatura(t *testing.T) {
	b := newAlarmBench(t)
	const key = "temp/pve"
	b.hold(4*time.Minute, tempSys(85))
	if got := b.level(key); got != "" {
		t.Fatalf("a los 4 min ya hay alarma: %q", got)
	}
	b.hold(time.Minute+15*time.Second, tempSys(85))
	if got := b.level(key); got != levelWarn {
		t.Fatalf("a los 5 min: %q", got)
	}
	if len(b.sent) != 0 {
		t.Errorf("un aviso no va a Telegram: %q", b.sent)
	}
	b.hold(2*time.Minute+15*time.Second, tempSys(92))
	if got := b.level(key); got != levelCrit {
		t.Fatalf("a 92 °C: %q", got)
	}
	// Dentro del margen sigue abierta y no vuelve a avisar.
	b.hold(time.Minute, tempSys(78))
	if got := b.level(key); got != levelCrit {
		t.Errorf("a 78 °C (margen): %q", got)
	}
	b.tick(15*time.Second, tempSys(74))
	if got := b.level(key); got != "" {
		t.Errorf("a 74 °C sigue: %q", got)
	}
	want := []string{"abre temp/pve", "resuelve temp/pve"}
	if strings.Join(b.sent, "|") != strings.Join(want, "|") {
		t.Errorf("Telegram: %q, quería %q", b.sent, want)
	}
}

func TestAlarmaNoSeDisparaConPicos(t *testing.T) {
	b := newAlarmBench(t)
	for range 10 {
		b.hold(4*time.Minute, tempSys(85))
		b.tick(15*time.Second, tempSys(50))
	}
	if got := b.e.Active(); len(got) != 0 {
		t.Errorf("picos de 4 min dispararon: %+v", got)
	}
	// Un hueco largo en los datos también empieza la cuenta de nuevo.
	b.hold(4*time.Minute, tempSys(85))
	b.tick(10*time.Minute, tempSys(85))
	if got := b.level("temp/pve"); got != "" {
		t.Errorf("después de un hueco: %q", got)
	}
}

func TestSensoresQueNoCuentan(t *testing.T) {
	got, ok := hottestSensor([]agent.TempValue{
		{Chip: "nvme", Label: "Composite", Celsius: 84}, {Chip: "drivetemp", Celsius: 70},
		{Chip: "gigabyte_wmi", Label: "temp9", Celsius: 127}, {Chip: "acpitz", Celsius: -40},
		{Chip: "coretemp", Label: "Core 0", Celsius: 44},
	})
	if !ok || got.Chip != "coretemp" {
		t.Errorf("%+v, %v", got, ok)
	}
}

func fsSys(used uint64) agent.System {
	return agent.System{Metrics: &agent.HostMetrics{FS: []agent.FSUsage{{Mount: "/mnt/d", Total: 100, Used: used}}}}
}

func TestAlarmaDeEspacio(t *testing.T) {
	b := newAlarmBench(t)
	const key = "fs/pve//mnt/d"
	b.tick(15*time.Second, fsSys(91))
	if got := b.level(key); got != levelWarn {
		t.Fatalf("al 91 %%: %q", got)
	}
	b.tick(15*time.Second, fsSys(96))
	if got := b.level(key); got != levelCrit || len(b.sent) != 1 {
		t.Fatalf("al 96 %%: %q, %q", got, b.sent)
	}
	b.tick(15*time.Second, fsSys(89))
	if b.level(key) == "" {
		t.Error("al 89 % (margen) ya se cerró")
	}
	b.tick(15*time.Second, fsSys(87))
	if b.level(key) != "" {
		t.Error("al 87 % sigue abierta")
	}
	// Un punto de montaje que desaparece no queda abierto para siempre.
	b.tick(15*time.Second, fsSys(92))
	b.tick(15*time.Second, agent.System{Metrics: &agent.HostMetrics{}})
	if b.level(key) != "" {
		t.Error("sigue abierta sin su punto de montaje")
	}
}

func TestAlarmaDeAgent(t *testing.T) {
	b := newAlarmBench(t)
	b.tick(15*time.Second, fsSys(92))
	lastOK := b.now
	down := func(d time.Duration) {
		b.now = b.now.Add(d)
		b.e.Observe(Snapshot{At: b.now, Hosts: []HostStatus{{Name: "pve", Err: "x", LastOK: lastOK}}})
	}
	for range 11 {
		down(15 * time.Second)
	}
	if got := b.level("agent/pve"); got != "" {
		t.Fatalf("antes de los 3 min: %q", got)
	}
	down(15 * time.Second)
	down(15 * time.Second)
	if got := b.level("agent/pve"); got != levelCrit {
		t.Fatalf("a los 3 min: %q", got)
	}
	// Sin datos del host, lo que tenía abierto no se da por resuelto.
	if got := b.level("fs/pve//mnt/d"); got != levelWarn {
		t.Errorf("la alarma de espacio con el agent caído: %q", got)
	}
	b.tick(15*time.Second, fsSys(92))
	if got := b.level("agent/pve"); got != "" {
		t.Errorf("el agent volvió y sigue: %q", got)
	}
	if strings.Join(b.sent, "|") != "abre agent/pve|resuelve agent/pve" {
		t.Errorf("Telegram: %q", b.sent)
	}
	// Un host que sale de la config no deja nada abierto.
	b.now = b.now.Add(15 * time.Second)
	b.e.Observe(Snapshot{At: b.now})
	if got := b.e.Active(); len(got) != 0 {
		t.Errorf("sin el host: %+v", got)
	}
}

func TestAlarmasSobrevivenAlReinicio(t *testing.T) {
	b := newAlarmBench(t)
	b.tick(15*time.Second, fsSys(96))
	b.restart()
	b.tick(15*time.Second, fsSys(96))
	if got := b.level("fs/pve//mnt/d"); got != levelCrit || len(b.sent) != 1 {
		t.Fatalf("después de reiniciar: %q, %q", got, b.sent)
	}
	b.tick(15*time.Second, fsSys(10))
	if len(b.sent) != 2 {
		t.Errorf("Telegram: %q", b.sent)
	}
}

func i64(v int64) *int64 { return &v }

func smartSys(d agent.SMARTDisk) agent.System {
	d.Device, d.Serial = "/dev/sda", "S1"
	return agent.System{SMART: []agent.SMARTDisk{d}}
}

func TestSectoresMalos(t *testing.T) {
	b := newAlarmBench(t)
	ctx := context.Background()
	closed := func() []store.Alarm {
		got, err := b.st.ClosedAlarms(ctx, time.Time{}, 10)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	// Un disco viejo con sectores reasignados no avisa por tenerlos.
	b.tick(15*time.Second, smartSys(agent.SMARTDisk{Reallocated: i64(8), Pending: i64(0)}))
	b.restart()
	b.tick(15*time.Second, smartSys(agent.SMARTDisk{Reallocated: i64(8), Pending: i64(0)}))
	if got := closed(); len(got) != 0 {
		t.Fatalf("sin cambios: %+v", got)
	}
	b.tick(15*time.Second, smartSys(agent.SMARTDisk{Reallocated: i64(9), Pending: i64(0)}))
	if got := closed(); len(got) != 1 || got[0].Level != levelWarn || !strings.Contains(got[0].Detail, "de 8 a 9") || len(b.sent) != 0 {
		t.Fatalf("reasignados: %+v, %q", got, b.sent)
	}
	b.tick(15*time.Second, smartSys(agent.SMARTDisk{Reallocated: i64(9), Pending: i64(2)}))
	if got := closed(); len(got) != 2 || got[0].Level != levelCrit || len(b.sent) != 1 {
		t.Fatalf("pendientes: %+v, %q", got, b.sent)
	}
	// Bajar no avisa, y volver a subir sí.
	b.tick(15*time.Second, smartSys(agent.SMARTDisk{Reallocated: i64(9), Pending: i64(0)}))
	b.tick(15*time.Second, smartSys(agent.SMARTDisk{Reallocated: i64(9), Pending: i64(1)}))
	if got := closed(); len(got) != 3 {
		t.Errorf("después de bajar y subir: %+v", got)
	}
	if got := b.e.Active(); len(got) != 0 {
		t.Errorf("un evento quedó activo: %+v", got)
	}
}

func TestDiscoQueFalla(t *testing.T) {
	b := newAlarmBench(t)
	const key = "smart/pve/S1"
	no, yes := false, true
	b.tick(15*time.Second, smartSys(agent.SMARTDisk{Passed: &no}))
	if got := b.level(key); got != levelCrit {
		t.Fatalf("%q", got)
	}
	// Dormido no hay veredicto: no cuenta como que se curó.
	b.tick(15*time.Second, smartSys(agent.SMARTDisk{Note: "en reposo"}))
	if got := b.level(key); got != levelCrit {
		t.Errorf("con el disco dormido: %q", got)
	}
	b.tick(15*time.Second, smartSys(agent.SMARTDisk{Passed: &yes}))
	if got := b.level(key); got != "" || len(b.sent) != 2 {
		t.Errorf("%q, %q", got, b.sent)
	}
}

func TestAlarmText(t *testing.T) {
	at := time.Date(2026, 11, 18, 14, 32, 0, 0, time.UTC)
	a := store.Alarm{Title: "Temperatura <alta>", Detail: "Core 0: 91 °C", Changed: at}
	got := alarmText(a, false, time.UTC, "https://m/hardware?host=pve")
	for _, want := range []string{"🔴 <b>Temperatura &lt;alta&gt;</b>", "14:32 · 💬 Core 0: 91 °C", `href="https://m/hardware?host=pve"`} {
		if !strings.Contains(got, want) {
			t.Errorf("sin %q en %q", want, got)
		}
	}
	got = alarmText(a, true, time.UTC, "")
	if !strings.Contains(got, "✅") || !strings.Contains(got, "resuelta") || strings.Contains(got, "91") {
		t.Errorf("resuelta: %q", got)
	}
}

func TestNotificaciones(t *testing.T) {
	b := newAlarmBench(t)
	ctx := context.Background()
	on := catalog.Service{ID: "web/app", Name: "App", Alert: true}
	off := catalog.Service{ID: "web/frigate", Name: "Frigate"}
	s := &server{poller: fixedSnapshot(Snapshot{Services: []catalog.Service{on, off}}), prefs: b.st, notif: b.st, alarms: b.e, logger: slog.New(slog.DiscardHandler)}

	event := func(id, from, to string, at time.Time) {
		t.Helper()
		if _, err := b.st.AddStateEvent(ctx, store.StateEvent{Service: id, At: at, From: from, To: to, Reason: "check http: timeout"}); err != nil {
			t.Fatal(err)
		}
	}
	event("web/app", "up", "down", b.now.Add(-time.Hour))
	event("web/frigate", "up", "down", b.now.Add(-time.Hour)) // sin avisos de Telegram: igual está
	event("web/borrado", "up", "down", b.now.Add(-time.Hour)) // ya no existe

	// La primera vez, lo anterior no cuenta como sin leer.
	got := s.notifications(ctx, b.now)
	if got.Unread != 0 || len(got.Items) != 2 || got.Items[0].Title != "App dejó de responder" || got.Items[1].Title != "Frigate dejó de responder" || got.Items[0].Level != StateDown {
		t.Fatalf("primera vez: %+v", got)
	}

	b.tick(time.Minute, fsSys(96))
	event("web/app", "down", "up", b.now)
	got = s.notifications(ctx, b.now)
	if got.Unread != 2 || got.Level != StateDown || len(got.Active) != 1 || !got.Active[0].Unread || got.Active[0].Href != "/hardware?host=pve" {
		t.Fatalf("con novedades: %+v", got)
	}
	if got.Items[0].Title != "App volvió a funcionar" || got.Items[0].Level != StateUp || !got.Items[0].Unread || got.Items[1].Unread {
		t.Errorf("historial: %+v", got.Items)
	}

	// Marcar leído: la alarma sigue activa, sin contar como nueva.
	form := url.Values{"at": {strconv.FormatInt(got.Now, 10)}}
	req := httptest.NewRequest(http.MethodPost, "/notifications/seen", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	s.notificationsSeen(w, req)
	if w.Code != http.StatusNoContent {
		t.Fatalf("seen: %d %s", w.Code, w.Body)
	}
	got = s.notifications(ctx, b.now)
	if got.Unread != 0 || len(got.Active) != 1 || got.Level != StateDown {
		t.Errorf("leídas: %+v", got)
	}

	// Al resolverse pasa al historial, como novedad y en verde.
	b.tick(time.Minute, fsSys(10))
	got = s.notifications(ctx, b.now)
	if got.Unread != 1 || got.Level != "" || len(got.Active) != 0 || got.Items[0].Level != StateUp || got.Items[0].Title != "Poco espacio en pve: resuelta" {
		t.Errorf("resuelta: %+v", got)
	}
}
