package hub

import (
	"context"
	"encoding/json"
	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
	"log/slog"
	"maps"
	"math"
	"net/http"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/agent"
	"github.com/ImJustDoingMyPart/maestro/internal/store"
)

// Claves de las series. Todas empiezan con el tipo y el host:
//
//	h/<host>/cpu, mem, swap, load1
//	h/<host>/net/<interfaz>/rx|tx
//	h/<host>/disk/<disco>/r|w
//	h/<host>/fs/<punto de montaje>        bytes usados
//	h/<host>/temp/<chip>/<sensor>
//	c/<host>/<contenedor>/cpu|mem|rx|tx|r|w
//	g/<host>/<vmid>/cpu|mem               LXC y VMs de un Proxmox
//
// El punto de montaje va último porque tiene "/".
func hostKey(host, rest string) string              { return "h/" + host + "/" + rest }
func containerKey(host, name, metric string) string { return "c/" + host + "/" + name + "/" + metric }
func guestKey(host string, vmid int, metric string) string {
	return "g/" + host + "/" + strconv.Itoa(vmid) + "/" + metric
}

// systemValues pasa una muestra de un host a valores de series.
func systemValues(host string, sys agent.System) map[string]float64 {
	v := map[string]float64{}
	if m := sys.Metrics; m != nil {
		v[hostKey(host, "cpu")] = m.CPU
		v[hostKey(host, "mem")] = float64(m.MemUsed)
		if m.Load != nil {
			v[hostKey(host, "load1")] = m.Load[0]
		}
		if m.SwapTotal > 0 {
			v[hostKey(host, "swap")] = float64(m.SwapUsed)
		}
		for _, n := range m.Net {
			v[hostKey(host, "net/"+n.Name+"/rx")] = n.Rx
			v[hostKey(host, "net/"+n.Name+"/tx")] = n.Tx
		}
		for _, d := range m.Disks {
			v[hostKey(host, "disk/"+d.Name+"/r")] = d.Read
			v[hostKey(host, "disk/"+d.Name+"/w")] = d.Write
		}
		for _, f := range m.FS {
			v[hostKey(host, "fs/"+f.Mount)] = float64(f.Used)
		}
		for _, t := range m.Temps {
			v[hostKey(host, "temp/"+t.Chip+"/"+t.Label)] = t.Celsius
		}
	}
	for _, c := range sys.Containers {
		v[containerKey(host, c.Name, "cpu")] = c.CPU
		v[containerKey(host, c.Name, "mem")] = float64(c.Mem)
		v[containerKey(host, c.Name, "rx")] = c.NetRx
		v[containerKey(host, c.Name, "tx")] = c.NetTx
		v[containerKey(host, c.Name, "r")] = c.Read
		v[containerKey(host, c.Name, "w")] = c.Write
	}
	for _, g := range sys.Guests {
		if g.Status != "running" {
			continue
		}
		v[guestKey(host, g.VMID, "cpu")] = g.CPU
		v[guestKey(host, g.VMID, "mem")] = float64(g.Mem)
	}
	return v
}

// metricsStore es lo que el registro y la ruta de datos usan de la base.
type metricsStore interface {
	AddMinute(ctx context.Context, at time.Time, values map[string]store.MetricSum) error
	Metrics(ctx context.Context, keys []string, res int, since time.Time) (map[string][]store.MetricPoint, error)
	CompactMetrics(ctx context.Context, now time.Time, r store.MetricRetention) (int64, error)
}

// recorder junta en memoria las muestras de los hosts y escribe un minuto
// entero cuando empieza el siguiente: una escritura por minuto en vez de una
// por host cada 15 s. Un corte pierde, como mucho, el minuto en curso; un
// apagado ordenado lo guarda (Close). Cada muestra se cuenta una vez: el poller pide cada 15 s y el agent muestrea cada 15 s, pero no
// están sincronizados, así que a veces llega la misma dos veces.
type recorder struct {
	store  metricsStore
	logger *slog.Logger

	mu      sync.Mutex
	lastAt  map[string]time.Time
	pending map[time.Time]map[string]store.MetricSum // por minuto
}

// maxPending es cuántos minutos se guardan en memoria si la base falla.
const maxPending = 10

func newRecorder(st metricsStore, logger *slog.Logger) *recorder {
	return &recorder{store: st, logger: logger, lastAt: map[string]time.Time{}, pending: map[time.Time]map[string]store.MetricSum{}}
}

// Record suma las muestras nuevas de la foto y escribe los minutos cerrados.
func (r *recorder) Record(snap Snapshot) {
	defer func() {
		if p := recover(); p != nil {
			r.logger.Error("panic while saving metrics", "panic", p, "stack", string(debug.Stack()))
		}
	}()
	r.mu.Lock()
	defer r.mu.Unlock()
	for host, sys := range snap.Systems {
		if sys.At.IsZero() || !sys.At.After(r.lastAt[host]) {
			continue
		}
		r.lastAt[host] = sys.At
		// En UTC: la clave del mapa compara también la zona, y cada agent
		// manda la suya.
		minute := sys.At.UTC().Truncate(time.Minute)
		values := r.pending[minute]
		if values == nil {
			values = map[string]store.MetricSum{}
			r.pending[minute] = values
		}
		for key, v := range systemValues(host, sys) {
			sum := values[key]
			sum.Add(v)
			values[key] = sum
		}
	}
	var newest time.Time
	for minute := range r.pending {
		if minute.After(newest) {
			newest = minute
		}
	}
	r.flushLocked(newest)
}

// Close guarda lo que quedó en memoria, al apagar el hub.
func (r *recorder) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.flushLocked(time.Time{})
}

// flushLocked escribe los minutos anteriores a before (todos, si es cero),
// en orden. Uno que falla queda para la próxima. Con mu tomado.
func (r *recorder) flushLocked(before time.Time) {
	for _, minute := range slices.SortedFunc(maps.Keys(r.pending), time.Time.Compare) {
		if !before.IsZero() && !minute.Before(before) {
			break
		}
		ctx, cancel := context.WithTimeout(context.Background(), storeTimeout)
		err := r.store.AddMinute(ctx, minute, r.pending[minute])
		cancel()
		if err != nil {
			r.logger.Error("saving metrics", "minute", minute, "err", err)
			if len(r.pending) <= maxPending {
				return
			}
		}
		delete(r.pending, minute)
	}
}

// Run compacta las series cada hora hasta que se cancele ctx.
func (r *recorder) Run(ctx context.Context) {
	t := time.NewTicker(compactEvery)
	defer t.Stop()
	for {
		n, err := r.store.CompactMetrics(ctx, time.Now(), store.DefaultRetention)
		if err != nil && ctx.Err() == nil {
			r.logger.Error("compacting metrics", "err", err)
		} else if n > 0 {
			r.logger.Info("metrics compacted", "points", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// metricRanges son los rangos que ofrecen los gráficos y la resolución con
// que se piden: unos cientos o miles de puntos como mucho.
var metricRanges = map[string]struct {
	span time.Duration
	res  int
}{
	"1h":  {time.Hour, store.ResMinute},
	"6h":  {6 * time.Hour, store.ResMinute},
	"24h": {24 * time.Hour, store.ResMinute},
	"7d":  {7 * 24 * time.Hour, store.Res10Min},
	"30d": {30 * 24 * time.Hour, store.ResHour},
	"1y":  {365 * 24 * time.Hour, store.ResHour},
}

// metricsData es la respuesta de /data/metrics, en el formato que uPlot
// usa: una sola lista de horas (segundos Unix) y, por serie, los valores
// alineados a esa lista, con null donde no hay dato. Entre dos puntos
// separados por más del doble de la resolución va un null, para que la
// línea se corte en el hueco (el agent caído) en vez de unir los extremos.
type metricsData struct {
	Range  string         `json:"range"`
	Res    int            `json:"res"`
	T      []int64        `json:"t" ts:"nonnull"`      // alignMetrics nunca lo deja en nil
	Series []metricSeries `json:"series" ts:"nonnull"` // ni esta
}

type metricSeries struct {
	Key string     `json:"key"`
	Avg []*float64 `json:"avg" ts:"nonnull"` // hechas con make
	Max []*float64 `json:"max" ts:"nonnull"`
}

// alignMetrics arma la respuesta con los puntos de cada serie, en el orden
// de keys.
func alignMetrics(keys []string, pts map[string][]store.MetricPoint, res int) metricsData {
	var ts []int64
	for _, k := range keys {
		for _, p := range pts[k] {
			ts = append(ts, p.At.Unix())
		}
	}
	slices.Sort(ts)
	ts = slices.Compact(ts)
	// Huecos: un instante sin datos en medio.
	var withGaps []int64
	for i, t := range ts {
		if i > 0 && t-ts[i-1] > int64(2*res) {
			withGaps = append(withGaps, ts[i-1]+int64(res))
		}
		withGaps = append(withGaps, t)
	}
	idx := make(map[int64]int, len(withGaps))
	for i, t := range withGaps {
		idx[t] = i
	}
	out := metricsData{Res: res, T: withGaps, Series: make([]metricSeries, 0, len(keys))}
	if out.T == nil {
		out.T = []int64{}
	}
	for _, k := range keys {
		s := metricSeries{Key: k, Avg: make([]*float64, len(withGaps)), Max: make([]*float64, len(withGaps))}
		for _, p := range pts[k] {
			i := idx[p.At.Unix()]
			avg, mx := round(p.Avg), round(p.Max)
			s.Avg[i], s.Max[i] = &avg, &mx
		}
		out.Series = append(out.Series, s)
	}
	return out
}

// round deja tres cifras decimales: más no se ve y engorda el JSON.
func round(v float64) float64 { return math.Round(v*1000) / 1000 }

// maxMetricKeys acota cuántas series se piden de una vez.
const maxMetricKeys = 64

// metricsHandler atiende GET /data/metrics?range=24h&key=…&key=…
func (s *server) metricsHandler(w http.ResponseWriter, r *http.Request) {
	if s.metrics == nil {
		http.Error(w, i18n.T("no metrics", "sin métricas"), http.StatusNotImplemented)
		return
	}
	q := r.URL.Query()
	rng := q.Get("range")
	if rng == "" {
		rng = "24h"
	}
	spec, ok := metricRanges[rng]
	if !ok {
		http.Error(w, i18n.T("invalid range", "rango inválido"), http.StatusBadRequest)
		return
	}
	keys := q["key"]
	if len(keys) == 0 || len(keys) > maxMetricKeys {
		http.Error(w, "entre 1 y 64 series", http.StatusBadRequest)
		return
	}
	for _, k := range keys {
		if len(k) > 512 || !(strings.HasPrefix(k, "h/") || strings.HasPrefix(k, "c/") || strings.HasPrefix(k, "g/")) {
			http.Error(w, i18n.T("invalid series", "serie inválida"), http.StatusBadRequest)
			return
		}
	}
	pts, err := s.metrics.Metrics(r.Context(), keys, spec.res, time.Now().Add(-spec.span))
	if err != nil {
		s.logger.Error("reading metrics", "err", err)
		http.Error(w, i18n.T("internal error", "error interno"), http.StatusInternalServerError)
		return
	}
	data := alignMetrics(keys, pts, spec.res)
	data.Range = rng
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(data)
}
