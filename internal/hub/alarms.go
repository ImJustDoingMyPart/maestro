package hub

import (
	"cmp"
	"context"
	"fmt"
	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/agent"
	"github.com/ImJustDoingMyPart/maestro/internal/store"
)

// Alarmas: lo que el hub ve en las muestras de los hosts y merece un aviso
// aunque ningún servicio haya cambiado de estado. Hay dos niveles: "warn"
// queda en la campanita y "crit" además va a Telegram.
//
// Cada alarma es un episodio. Para abrirse, el valor tiene que sostenerse
// durante el tiempo de su regla (un pico de un minuto no avisa); para
// cerrarse, tiene que bajar un margen por debajo del umbral (así no rebota
// si queda justo en el límite). Un episodio avisa una vez al abrirse, una
// si pasa a crítico y una al resolverse, si llegó a crítico.

const (
	levelWarn = "warn"
	levelCrit = "crit"

	kindTemp     = "temp"
	kindDiskTemp = "disk-temp"
	kindMem      = "mem"
	kindFS       = "fs"
	kindAgent    = "agent"
	kindSMART    = "smart"
	kindSectors  = "sectors"

	// De qué parte de la muestra sale cada alarma: si esa parte llegó y la
	// alarma no aparece en ella, lo que vigilaba ya no está.
	sourceAgent   = "agent"
	sourceMetrics = "metrics"
	sourceSMART   = "smart"

	// alarmGap es cuánto puede faltar un valor sin perder el tiempo que
	// llevaba sostenido (el poller pasa cada 15 s): un pedido que falla no
	// empieza la cuenta de nuevo.
	alarmGap = 2 * time.Minute
	// keepAlarms es cuánto se guardan las alarmas cerradas.
	keepAlarms = 90 * 24 * time.Hour
	// maxSensorC descarta las lecturas imposibles: hay sensores sin
	// conectar que informan 127 °C o más.
	maxSensorC = 125
	// assumedLimitC es el límite que se le supone, en un host personal, a
	// un sensor que no publica el suyo. Da margen a un Ryzen 7600, que
	// trabaja a 95 °C por diseño: recién ahí avisa.
	assumedLimitC = 105
)

// alarmRule son los umbrales de una señal. Sin hasWarn, solo hay crítico.
type alarmRule struct {
	hasWarn          bool
	warnAt, critAt   float64
	warnFor, critFor time.Duration
	margin           float64
	// gap es cuánto puede faltar un valor sin perder el tiempo sostenido;
	// cero es alarmGap.
	gap time.Duration
}

func (r alarmRule) maxGap() time.Duration { return cmp.Or(r.gap, alarmGap) }

func (r alarmRule) clearAt() float64 {
	if r.hasWarn {
		return r.warnAt - r.margin
	}
	return r.critAt - r.margin
}

// Los avisos usan los mismos valores que ponen en alerta los mosaicos de
// Hardware (80 °C, 60 °C en un disco, 90 % de uso).
var (
	tempRule = alarmRule{hasWarn: true, warnAt: 80, critAt: 90, warnFor: 5 * time.Minute, critFor: 2 * time.Minute, margin: 5}
	// SMART se lee cada 10 minutos y solo cuentan las lecturas nuevas (ver
	// alarmReading.at), así que 5 minutos son dos lecturas seguidas.
	diskTempRule = alarmRule{hasWarn: true, warnAt: 60, critAt: 70, warnFor: 5 * time.Minute, critFor: 5 * time.Minute, margin: 5, gap: 25 * time.Minute}
	memRule      = alarmRule{hasWarn: true, warnAt: 90, critAt: 95, warnFor: 10 * time.Minute, critFor: 10 * time.Minute, margin: 5}
	fsRule       = alarmRule{hasWarn: true, warnAt: 90, critAt: 95, margin: 2}
	agentRule    = alarmRule{critAt: 1, critFor: 3 * time.Minute}
	smartRule    = alarmRule{critAt: 1}
	// personalTempRule es la de un host personal: el valor es la
	// temperatura menos el límite del sensor.
	personalTempRule = alarmRule{hasWarn: true, warnAt: -10, critAt: 0, warnFor: 10 * time.Minute, critFor: 2 * time.Minute, margin: 5}
)

// alarmReading es el valor actual de una señal. Con hold no hay dato pero
// la señal sigue existiendo (un disco dormido): no cambia nada.
type alarmReading struct {
	key, host, kind string
	title, detail   string
	value           float64
	rule            alarmRule
	hold            bool
	// at es cuándo se leyó, si no se lee en cada muestra (SMART): el mismo
	// valor repetido no es una lectura nueva. Cero en las demás.
	at time.Time
}

func alarmSource(kind string) string {
	switch kind {
	case kindAgent:
		return sourceAgent
	case kindDiskTemp, kindSMART, kindSectors:
		return sourceSMART
	}
	return sourceMetrics
}

// alarmHref es la página donde se ve lo que dispara una alarma.
func alarmHref(host string) string { return "/hardware?host=" + url.QueryEscape(host) }

func diskID(d agent.SMARTDisk) string {
	if d.Serial != "" {
		return d.Serial
	}
	return d.Device
}

func diskName(d agent.SMARTDisk) string {
	if d.Model != "" {
		return d.Device + " (" + d.Model + ")"
	}
	return d.Device
}

// hottestSensor es el sensor más caliente de CPU o placa. Los discos tienen
// su propia regla: su límite es mucho más bajo.
func hottestSensor(temps []agent.TempValue) (agent.TempValue, bool) {
	var hot agent.TempValue
	found := false
	for _, t := range temps {
		if t.Chip == "nvme" || t.Chip == "drivetemp" || t.Celsius <= 0 || t.Celsius >= maxSensorC {
			continue
		}
		if !found || t.Celsius > hot.Celsius {
			hot, found = t, true
		}
	}
	return hot, found
}

func sensorLimit(t agent.TempValue) float64 {
	if t.Limit <= 0 || t.Limit >= maxSensorC {
		return assumedLimitC
	}
	return t.Limit
}

// closestSensor es, en un host personal, el sensor al que le queda menos
// para su límite (que no tiene por qué ser el más caliente) y cuánto se
// pasó de él, negativo si no llegó. Entran los NVMe, que publican el suyo;
// los demás discos tienen su regla.
func closestSensor(temps []agent.TempValue) (agent.TempValue, float64, bool) {
	var close agent.TempValue
	var over float64
	found := false
	for _, t := range temps {
		if t.Chip == "drivetemp" || t.Celsius <= 0 || t.Celsius >= maxSensorC {
			continue
		}
		if o := t.Celsius - sensorLimit(t); !found || o > over {
			close, over, found = t, o, true
		}
	}
	return close, over, found
}

// hasOwnLimit dice si un disco es un NVMe cuyo sensor publica su límite.
// device es el del SMART ("/dev/nvme0n1") y el sensor nombra el controlador
// ("nvme0").
func hasOwnLimit(device string, temps []agent.TempValue) bool {
	return slices.ContainsFunc(temps, func(t agent.TempValue) bool {
		return t.Disk != "" && t.Limit > 0 && (device == "/dev/"+t.Disk || strings.HasPrefix(device, "/dev/"+t.Disk+"n"))
	})
}

func sensorName(t agent.TempValue) string {
	if t.Label == "" {
		return t.Chip
	}
	return t.Chip + " · " + t.Label
}

// alarmReadings saca de la foto el valor de cada señal y dice qué partes de
// la muestra de cada host llegaron ("<host>/<parte>"). De un host que no
// responde, o que repite una muestra vieja, solo sale la señal del agent.
func alarmReadings(snap Snapshot) ([]alarmReading, map[string]bool) {
	var out []alarmReading
	covered := map[string]bool{}
	for _, h := range snap.Hosts {
		// Se marca también en un host personal, que no emite esta señal:
		// así se cierra una alarma abierta de antes.
		covered[h.Name+"/"+sourceAgent] = true
		r := alarmReading{key: kindAgent + "/" + h.Name, host: h.Name, kind: kindAgent, rule: agentRule,
			title: i18n.T("The agent on ", "El agent de ") + h.Name + i18n.T(" is not responding", " no responde")}
		if !h.OK {
			r.value = 1
			r.detail = i18n.T("It has not answered since the hub started", "Todavía no respondió desde que arrancó el hub")
			if !h.LastOK.IsZero() {
				r.detail = fmt.Sprintf(i18n.T("Last data %s ago", "Último dato hace %s"), ago(snap.At.Sub(h.LastOK)))
			}
		}
		// Una PC de uso diario que no responde está apagada o suspendida.
		if !h.Personal {
			out = append(out, r)
		}
		if !h.Fresh() {
			continue
		}
		sys, ok := snap.Systems[h.Name]
		if !ok {
			continue
		}
		// En un host personal, un NVMe con límite propio se vigila como
		// sensor, sin la regla de los discos (crítica a 70 °C).
		var sensors []agent.TempValue
		if m := sys.Metrics; m != nil {
			covered[h.Name+"/"+sourceMetrics] = true
			out = append(out, metricReadings(h, m)...)
			if h.Personal {
				sensors = m.Temps
			}
		}
		if sys.SMART != nil {
			covered[h.Name+"/"+sourceSMART] = true
			out = append(out, smartReadings(h.Name, sys.SMART, sensors)...)
		}
	}
	return out, covered
}

// tempReading es la señal de temperatura de un host: una sola, con la misma
// clave sea cual sea su regla.
func tempReading(h HostStatus, temps []agent.TempValue) (alarmReading, bool) {
	r := alarmReading{key: kindTemp + "/" + h.Name, host: h.Name, kind: kindTemp,
		title: i18n.T("High temperature on ", "Temperatura alta en ") + h.Name}
	if h.Personal {
		t, over, ok := closestSensor(temps)
		r.rule, r.value = personalTempRule, over
		r.detail = fmt.Sprintf(i18n.T("%s: %.0f °C (limit %.0f °C)", "%s: %.0f °C (límite %.0f °C)"), sensorName(t), t.Celsius, sensorLimit(t))
		return r, ok
	}
	t, ok := hottestSensor(temps)
	r.rule, r.value = tempRule, t.Celsius
	r.detail = fmt.Sprintf("%s: %.0f °C", sensorName(t), t.Celsius)
	return r, ok
}

func metricReadings(h HostStatus, m *agent.HostMetrics) []alarmReading {
	host := h.Name
	var out []alarmReading
	if r, ok := tempReading(h, m.Temps); ok {
		out = append(out, r)
	}
	// Una PC con juegos o compilaciones llena la memoria a propósito.
	if m.MemTotal > 0 && !h.Personal {
		p := pct(float64(m.MemUsed), float64(m.MemTotal))
		out = append(out, alarmReading{key: kindMem + "/" + host, host: host, kind: kindMem, rule: memRule, value: p,
			title:  i18n.T("High memory on ", "Memoria alta en ") + host,
			detail: humanBytes(float64(m.MemUsed)) + i18n.T(" of ", " de ") + humanBytes(float64(m.MemTotal)) + " (" + fmtPct(p) + ")"})
	}
	for _, f := range m.FS {
		if f.Total == 0 {
			continue
		}
		p := pct(float64(f.Used), float64(f.Total))
		out = append(out, alarmReading{key: kindFS + "/" + host + "/" + f.Mount, host: host, kind: kindFS, rule: fsRule, value: p,
			title:  i18n.T("Low disk space on ", "Poco espacio en ") + host,
			detail: f.Mount + ": " + fmtPct(p) + i18n.T(" used, ", " usado, quedan ") + humanBytes(float64(f.Total-min(f.Used, f.Total)))})
	}
	return out
}

func smartReadings(host string, disks []agent.SMARTDisk, sensors []agent.TempValue) []alarmReading {
	var out []alarmReading
	for _, d := range disks {
		id := diskID(d)
		temp := alarmReading{key: kindDiskTemp + "/" + host + "/" + id, host: host, kind: kindDiskTemp, rule: diskTempRule,
			title: i18n.T("Hot disk on ", "Disco caliente en ") + host, hold: d.TempC == nil, at: d.At}
		if d.TempC != nil {
			temp.value = *d.TempC
			temp.detail = fmt.Sprintf("%s: %.0f °C", diskName(d), *d.TempC)
		}
		health := alarmReading{key: kindSMART + "/" + host + "/" + id, host: host, kind: kindSMART, rule: smartRule,
			title: i18n.T("Failing disk on ", "Disco con fallas en ") + host, hold: d.Passed == nil}
		if d.Passed != nil && !*d.Passed {
			health.value = 1
			health.detail = diskName(d) + i18n.T(": the SMART self-assessment failed", ": la autoevaluación SMART falló")
		}
		if !hasOwnLimit(d.Device, sensors) {
			out = append(out, temp)
		}
		out = append(out, health)
	}
	return out
}

// alarmStore es lo que las alarmas guardan. Lo cumple *store.Store.
type alarmStore interface {
	AddAlarm(ctx context.Context, a store.Alarm) (int64, error)
	RaiseAlarm(ctx context.Context, id int64, level, detail string, at time.Time) error
	CloseAlarm(ctx context.Context, id int64, at time.Time) error
	OpenAlarms(ctx context.Context) ([]store.Alarm, error)
	DeleteClosedAlarms(ctx context.Context, before time.Time) error
	AlarmCounters(ctx context.Context) (map[string]int64, error)
	SetAlarmCounter(ctx context.Context, key string, v int64) error
}

// alarmTimers es desde cuándo una señal está pasada de cada umbral.
type alarmTimers struct {
	warnSince, critSince, last time.Time
	read                       time.Time // alarmReading.at de la última lectura
	gap                        time.Duration
}

// alarmEngine sigue las señales de una foto a la otra. Observe lo llama el
// poller; Active, los pedidos web: por eso el mutex.
type alarmEngine struct {
	store  alarmStore
	logger *slog.Logger
	// notify recibe lo que va a Telegram (resolved: se resolvió); nil si no
	// hay a quién avisar. No puede bloquear. Se fija antes de la primera
	// Observe.
	notify func(a store.Alarm, resolved bool)

	mu        sync.Mutex
	open      map[string]*store.Alarm
	timers    map[string]*alarmTimers
	counters  map[string]int64
	last      time.Time // hora de la última foto vista
	lastPrune time.Time
	// personal son los hosts de uso diario, según la última foto.
	personal map[string]bool
	// fresh son los hosts con datos de ahora, según la última foto.
	fresh map[string]bool
}

// newAlarmEngine sigue donde quedó: las alarmas abiertas y los contadores
// están en la base, así que reiniciar el hub no repite ningún aviso.
func newAlarmEngine(ctx context.Context, st alarmStore, logger *slog.Logger) (*alarmEngine, error) {
	open, err := st.OpenAlarms(ctx)
	if err != nil {
		return nil, err
	}
	counters, err := st.AlarmCounters(ctx)
	if err != nil {
		return nil, err
	}
	e := &alarmEngine{store: st, logger: logger, open: map[string]*store.Alarm{}, timers: map[string]*alarmTimers{}, counters: counters}
	for i := range open {
		e.open[open[i].Key] = &open[i]
	}
	return e, nil
}

// Observe compara una foto nueva con lo que se venía viendo.
func (e *alarmEngine) Observe(snap Snapshot) {
	e.mu.Lock()
	defer e.mu.Unlock()
	// Cambiar lo que se muestra rearma la foto sin datos nuevos.
	if snap.At.IsZero() || !snap.At.After(e.last) {
		return
	}
	e.last = snap.At
	e.personal, e.fresh = map[string]bool{}, map[string]bool{}
	for _, h := range snap.Hosts {
		e.personal[h.Name] = h.Personal
		e.fresh[h.Name] = h.Fresh()
	}
	readings, covered := alarmReadings(snap)
	seen := make(map[string]bool, len(readings))
	for _, r := range readings {
		seen[r.key] = true
		e.step(r, snap.At)
	}
	hosts := make(map[string]bool, len(snap.Hosts))
	for _, h := range snap.Hosts {
		hosts[h.Name] = true
		if sys, ok := snap.Systems[h.Name]; ok && h.Fresh() {
			e.checkCounters(h.Name, sys.SMART, snap.At)
		}
	}
	// Lo que dejó de existir (un disco que se sacó, un host que ya no está
	// en la config) no va a bajar nunca del umbral: se cierra acá.
	for key, a := range e.open {
		if !seen[key] && (!hosts[a.Host] || covered[a.Host+"/"+alarmSource(a.Kind)]) {
			e.close(a, snap.At)
		}
	}
	for key, t := range e.timers {
		if !seen[key] && snap.At.Sub(t.last) > t.gap {
			delete(e.timers, key)
		}
	}
	e.prune(snap.At)
}

func sinceIf(t *time.Time, over bool, at time.Time) {
	switch {
	case !over:
		*t = time.Time{}
	case t.IsZero():
		*t = at
	}
}

// step avanza una señal con su valor nuevo.
func (e *alarmEngine) step(r alarmReading, at time.Time) {
	if r.hold {
		return
	}
	t := e.timers[r.key]
	if t == nil {
		t = &alarmTimers{gap: r.rule.maxGap()}
		e.timers[r.key] = t
	}
	if !r.at.IsZero() {
		if r.at.Equal(t.read) {
			return
		}
		t.read = r.at
	}
	if !t.last.IsZero() && at.Sub(t.last) > t.gap {
		t.warnSince, t.critSince = time.Time{}, time.Time{}
	}
	t.last = at
	sinceIf(&t.critSince, r.value >= r.rule.critAt, at)
	sinceIf(&t.warnSince, r.rule.hasWarn && r.value >= r.rule.warnAt, at)

	target := ""
	switch {
	case !t.critSince.IsZero() && at.Sub(t.critSince) >= r.rule.critFor:
		target = levelCrit
	case !t.warnSince.IsZero() && at.Sub(t.warnSince) >= r.rule.warnFor:
		target = levelWarn
	}

	a := e.open[r.key]
	switch {
	case a == nil && target != "":
		e.add(store.Alarm{Key: r.key, Host: r.host, Kind: r.kind, Level: target, Title: r.title, Detail: r.detail, Opened: at, Changed: at})
	case a == nil:
	case a.Level == levelWarn && target == levelCrit:
		e.raise(a, r.detail, at)
	case r.value < r.rule.clearAt():
		e.close(a, at)
	default:
		a.Detail = r.detail // lo que se ve mientras dura; la base guarda el de cada cambio
	}
}

func (e *alarmEngine) dbCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), storeTimeout)
}

// add guarda una alarma; si está abierta, queda seguida y, si es crítica,
// se avisa. Si la base falla no queda abierta: se reintenta en la próxima
// foto.
func (e *alarmEngine) add(a store.Alarm) {
	ctx, cancel := e.dbCtx()
	defer cancel()
	id, err := e.store.AddAlarm(ctx, a)
	if err != nil {
		e.logger.Error("saving an alarm", "key", a.Key, "err", err)
		return
	}
	a.ID = id
	e.logger.Warn("alarma", "key", a.Key, "level", a.Level, "detail", a.Detail)
	if a.Closed.IsZero() {
		e.open[a.Key] = &a
	}
	e.tell(a, false)
}

func (e *alarmEngine) raise(a *store.Alarm, detail string, at time.Time) {
	ctx, cancel := e.dbCtx()
	defer cancel()
	if err := e.store.RaiseAlarm(ctx, a.ID, levelCrit, detail, at); err != nil {
		e.logger.Error("raising an alarm", "key", a.Key, "err", err)
		return
	}
	a.Level, a.Detail, a.Changed = levelCrit, detail, at
	e.logger.Warn("critical alarm", "key", a.Key, "detail", detail)
	e.tell(*a, false)
}

func (e *alarmEngine) close(a *store.Alarm, at time.Time) {
	ctx, cancel := e.dbCtx()
	defer cancel()
	if err := e.store.CloseAlarm(ctx, a.ID, at); err != nil {
		e.logger.Error("closing an alarm", "key", a.Key, "err", err)
		return
	}
	delete(e.open, a.Key)
	a.Changed, a.Closed = at, at
	e.logger.Info("alarm resolved", "key", a.Key)
	e.tell(*a, true)
}

// tell manda a Telegram lo crítico.
func (e *alarmEngine) tell(a store.Alarm, resolved bool) {
	// Mientras se ajustan los umbrales de una PC con el uso real, sus
	// temperaturas quedan en la campanita. Sacar al terminar la prueba.
	if a.Kind == kindTemp && e.personal[a.Host] {
		return
	}
	if e.notify != nil && a.Level == levelCrit {
		e.notify(a, resolved)
	}
}

// checkCounters busca sectores malos nuevos. Un disco viejo puede tener
// sectores reasignados estables desde hace años: lo que importa es que
// suban. La primera vez que se ve un contador no avisa, y uno que baja
// (un sector pendiente que se recuperó) solo se anota.
func (e *alarmEngine) checkCounters(host string, disks []agent.SMARTDisk, at time.Time) {
	for _, d := range disks {
		for _, c := range []struct {
			name, label, level string
			v                  *int64
		}{
			{"reallocated", i18n.T("reallocated", "reasignados"), levelWarn, d.Reallocated},
			{"pending", i18n.T("pending", "pendientes"), levelCrit, d.Pending},
			{"uncorrectable", i18n.T("uncorrectable", "incorregibles"), levelCrit, d.Uncorrectable},
		} {
			if c.v == nil {
				continue
			}
			key := host + "/" + diskID(d) + "/" + c.name
			old, known := e.counters[key]
			if known && old == *c.v {
				continue
			}
			ctx, cancel := e.dbCtx()
			err := e.store.SetAlarmCounter(ctx, key, *c.v)
			cancel()
			if err != nil {
				e.logger.Error("saving a SMART counter", "key", key, "err", err)
				continue // se vuelve a comparar en la próxima foto
			}
			e.counters[key] = *c.v
			if known && *c.v > old {
				e.add(store.Alarm{Key: kindSectors + "/" + key, Host: host, Kind: kindSectors, Level: c.level,
					Title:  i18n.T("Bad sectors on ", "Sectores malos en ") + host,
					Detail: fmt.Sprintf(i18n.T("%s: %s from %d to %d", "%s: %s de %d a %d"), diskName(d), c.label, old, *c.v),
					Opened: at, Changed: at, Closed: at})
			}
		}
	}
}

func (e *alarmEngine) prune(at time.Time) {
	if at.Sub(e.lastPrune) < compactEvery {
		return
	}
	e.lastPrune = at
	ctx, cancel := e.dbCtx()
	defer cancel()
	if err := e.store.DeleteClosedAlarms(ctx, at.Add(-keepAlarms)); err != nil {
		e.logger.Error("deleting old alarms", "err", err)
	}
}

// activeAlarm es una alarma abierta y lo que se sabe hoy de su host.
type activeAlarm struct {
	store.Alarm
	// LastKnown: el host no da datos nuevos, así que es lo último que se
	// supo y puede haber cambiado.
	LastKnown bool
	// Off: además es una computadora personal, que se apaga a propósito.
	Off bool
}

// Active da las alarmas abiertas: primero las críticas y, dentro de cada
// nivel, las más nuevas.
func (e *alarmEngine) Active() []activeAlarm {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]activeAlarm, 0, len(e.open))
	for _, a := range e.open {
		// La del agent es justamente que no responde: es de ahora.
		last := a.Kind != kindAgent && !e.fresh[a.Host]
		out = append(out, activeAlarm{Alarm: *a, LastKnown: last, Off: last && e.personal[a.Host]})
	}
	slices.SortFunc(out, func(a, b activeAlarm) int {
		return cmp.Or(
			cmp.Compare(alarmRank(b.Level), alarmRank(a.Level)),
			b.Opened.Compare(a.Opened),
			strings.Compare(a.Key, b.Key),
		)
	})
	return out
}

func alarmRank(level string) int {
	if level == levelCrit {
		return 1
	}
	return 0
}
