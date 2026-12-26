package report

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/loglevel"
)

func TestFit(t *testing.T) {
	r := full()
	r.Logs = nil
	for i := range 300 {
		r.Logs = append(r.Logs,
			LogLine{At: at("10:00:00").Add(time.Duration(i) * time.Second), Level: loglevel.Info, Text: fmt.Sprintf(`{"ts":%d,"msg":"renewal","id":"a%dF"}`, i, i)},
			LogLine{At: at("10:00:00").Add(time.Duration(i) * time.Second), Level: loglevel.Info, Text: strings.Repeat(string(rune('a'+i%26))+string(rune('a'+i/26)), 400) + " fin"})
	}
	r.Logs[0] = LogLine{At: at("09:00:00"), Level: loglevel.Error, Text: "FATAL la causa"}
	got := Fit(r, 40000)
	if len(got) > 41000 {
		t.Errorf("mide %d", len(got))
	}
	for _, want := range []string{"FATAL la causa", "(×299 desde 2026-11-11 10:00:01)", " …(324)… ", " fin\n", "no entraron", "image: jellyfin/jellyfin:10.11"} {
		if !strings.Contains(got, want) {
			t.Errorf("falta %q", want)
		}
	}
	if n := strings.Count(got, `"renewal"`); n != 1 {
		t.Errorf("la repetida sale %d veces", n)
	}
	// Con pocos logs no se pierde ninguna.
	if got := Fit(full(), 40000); strings.Contains(got, "no entraron") || !strings.Contains(got, "línea sin hora") || !strings.Contains(got, "slow query") {
		t.Errorf("informe corto:\n%s", got)
	}
}

func TestMissing(t *testing.T) {
	text := "E 2026-11-11 10:00:00 FATAL  cannot open /etc/hostnam\nimage: nginx:1\n"
	for q, want := range map[string]int{
		"FATAL cannot open /etc/hostnam":                   0,
		"> `fatal cannot open`":                            0,
		"The log says \"cannot open /etc/hostnam\" always": 0,
		"FATAL cannot open /etc/passwd":                    1,
		"the disk is full\nimage: nginx:1":                 1,
		"up":                                               0,
		"FATAL cannot …(20)… /etc/hostnam (×34 since 2026-11-11 09:00:00)": 0,
	} {
		if got := Missing(q, "otro", text); len(got) != want {
			t.Errorf("%q: %q", q, got)
		}
	}
}

func TestReportFallas(t *testing.T) {
	r := broken()
	r.Containers[0].Error, r.Containers[0].OOMKilled = "failed to bind host port", true
	r.Failed = &Command{Name: "up", At: at("10:00:00"), Result: "falló", Output: "manifest unknown"}
	r.Proposals = []Proposal{{ID: 7, At: at("09:00:00"), Kind: "cambio", State: "Rechazada", Detail: "usa otro puerto", Reason: "r", Change: "-a\n+b"}}
	got := Render(r)
	for _, want := range []string{"immich_redis: Docker no lo pudo arrancar: failed to bind host port", "(OOM)", "manifest unknown", "#7", "**Resultado**: usa otro puerto", "+b"} {
		if !strings.Contains(got, want) {
			t.Errorf("falta %q en:\n%s", want, got)
		}
	}
}
