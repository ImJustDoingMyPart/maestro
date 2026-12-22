package store

import (
	"context"
	"slices"
	"testing"
	"time"
)

func TestMetrics(t *testing.T) {
	ctx := context.Background()
	st, _ := openTest(t)
	t0 := time.Date(2026, 11, 11, 10, 0, 0, 0, time.UTC)

	// Cuatro muestras de 15 s: un minuto entero.
	cpu, web := MetricSum{}, MetricSum{}
	for _, v := range []float64{10, 20, 30, 60} {
		cpu.Add(v)
		web.Add(v / 10)
	}
	if err := st.AddMinute(ctx, t0, map[string]MetricSum{"h/vm/cpu": cpu, "c/vm/web/cpu": web}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddMinute(ctx, t0.Add(time.Minute), one("h/vm/cpu", 5)); err != nil {
		t.Fatal(err)
	}

	got, err := st.Metrics(ctx, []string{"h/vm/cpu", "nada"}, ResMinute, t0)
	if err != nil {
		t.Fatal(err)
	}
	want := []MetricPoint{{t0, 30, 60}, {t0.Add(time.Minute), 5, 5}}
	if len(got) != 1 || !slices.EqualFunc(got["h/vm/cpu"], want, func(a, b MetricPoint) bool {
		return a.At.Equal(b.At) && a.Avg == b.Avg && a.Max == b.Max
	}) {
		t.Fatalf("minutos = %+v", got)
	}

	hour, err := st.Metrics(ctx, []string{"h/vm/cpu"}, ResHour, t0.Add(-time.Hour))
	if err != nil || len(hour["h/vm/cpu"]) != 1 || hour["h/vm/cpu"][0].Avg != 25 || hour["h/vm/cpu"][0].Max != 60 {
		t.Fatalf("hora = %+v %v", hour, err)
	}

	keys, err := st.MetricKeys(ctx, "h/vm/")
	if err != nil || !slices.Equal(keys, []string{"h/vm/cpu"}) {
		t.Fatalf("claves = %v %v", keys, err)
	}

	// Un año después: se van los minutos y los 10 min; las horas del host
	// quedan, las del contenedor no.
	n, err := st.CompactMetrics(ctx, t0.Add(100*24*time.Hour), DefaultRetention)
	if err != nil {
		t.Fatal(err)
	}
	if n != 6 { // minutos: 2 del host y 1 del contenedor; 10 min: 1 y 1; hora: la del contenedor
		t.Fatalf("borró %d", n)
	}
	keys, _ = st.MetricKeys(ctx, "")
	if !slices.Equal(keys, []string{"h/vm/cpu"}) {
		t.Fatalf("series que quedan = %v", keys)
	}
}

func one(key string, v float64) map[string]MetricSum {
	return map[string]MetricSum{key: {Sum: v, N: 1, Max: v}}
}

// TestRollup: los 10 min y la hora se escriben al cerrarse, dan lo mismo
// que sumar cada muestra, y el tramo abierto sale de los minutos.
func TestRollup(t *testing.T) {
	ctx := context.Background()
	st, _ := openTest(t)
	t0 := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	stored := func(res int) (n int) {
		t.Helper()
		if err := st.db.QueryRow(`SELECT count(*) FROM metric_points WHERE res = ?`, res).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	check := func(what string, res int, want ...MetricPoint) {
		t.Helper()
		got, err := st.Metrics(ctx, []string{"h/vm/cpu"}, res, t0)
		if err != nil || !slices.EqualFunc(got["h/vm/cpu"], want, func(a, b MetricPoint) bool {
			return a.At.Equal(b.At) && a.Avg == b.Avg && a.Max == b.Max
		}) {
			t.Errorf("%s = %+v (%v), quería %+v", what, got["h/vm/cpu"], err, want)
		}
	}
	for m := range 60 {
		if m == 9 {
			continue // llega tarde, abajo
		}
		if err := st.AddMinute(ctx, t0.Add(time.Duration(m)*time.Minute), one("h/vm/cpu", float64(m))); err != nil {
			t.Fatal(err)
		}
	}
	if n := stored(Res10Min); n != 5 {
		t.Errorf("10 min guardados = %d, quería 5: el sexto sigue abierto", n)
	}
	if n := stored(ResHour); n != 0 {
		t.Errorf("horas guardadas = %d, quería 0", n)
	}
	// Un minuto que llega tarde rehace su intervalo, ya cerrado.
	if err := st.AddMinute(ctx, t0.Add(9*time.Minute), one("h/vm/cpu", 9)); err != nil {
		t.Fatal(err)
	}
	var ten []MetricPoint
	for i := range 6 {
		ten = append(ten, MetricPoint{t0.Add(time.Duration(i) * 10 * time.Minute), float64(i)*10 + 4.5, float64(i)*10 + 9})
	}
	check("10 min", Res10Min, ten...)
	check("hora abierta", ResHour, MetricPoint{t0, 29.5, 59})

	// El hub estuvo apagado dos días: la hora se cierra igual, antes de que
	// la compactación borre sus minutos.
	if _, err := st.CompactMetrics(ctx, t0.Add(48*time.Hour), DefaultRetention); err != nil {
		t.Fatal(err)
	}
	if n := stored(ResMinute); n != 0 {
		t.Errorf("quedaron %d minutos", n)
	}
	check("hora cerrada", ResHour, MetricPoint{t0, 29.5, 59})
	if err := st.AddMinute(ctx, t0.Add(48*time.Hour), one("h/vm/cpu", 1)); err != nil {
		t.Fatal(err)
	}
	check("con la hora nueva", ResHour, MetricPoint{t0, 29.5, 59}, MetricPoint{t0.Add(48 * time.Hour), 1, 1})
}

// TestEscriturasALaVez: guardar un minuto lee antes de escribir; con otra
// escritura en el medio tiene que esperar su turno y no fallar con
// SQLITE_BUSY.
func TestEscriturasALaVez(t *testing.T) {
	ctx := context.Background()
	st, _ := openTest(t)
	t0 := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	errs := make(chan error, 3)
	go func() {
		var err error
		for m := 0; m < 150 && err == nil; m++ {
			err = st.AddMinute(ctx, t0.Add(time.Duration(m)*time.Minute), one("h/vm/cpu", 1))
		}
		errs <- err
	}()
	go func() {
		var err error
		for i := 0; i < 150 && err == nil; i++ {
			err = st.Hide(ctx, "service:a", t0)
		}
		errs <- err
	}()
	go func() {
		var err error
		for i := 0; i < 50 && err == nil; i++ {
			_, err = st.CompactMetrics(ctx, t0, DefaultRetention)
		}
		errs <- err
	}()
	for range cap(errs) {
		if err := <-errs; err != nil {
			t.Error(err)
		}
	}
}
