package hub

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/agent"
	"github.com/ImJustDoingMyPart/maestro/internal/catalog"
)

func TestTopStacksJuntaPorStack(t *testing.T) {
	svc := func(id, name, project, container string) catalog.Service {
		return catalog.Service{ID: id, Name: name, Project: project, Containers: []catalog.Container{{ID: container}}}
	}
	svcs := map[string]catalog.Service{
		"a1": svc("vm/arr/sonarr", "sonarr", "arr", "a1"),
		"a2": svc("vm/arr/radarr", "radarr", "arr", "a2"),
		"j1": svc("vm/jellyfin/jellyfin", "Jellyfin", "jellyfin", "j1"),
	}
	cs := []agent.ContainerStats{
		{ID: "a1", Name: "sonarr", CPU: 1, Mem: 300},
		{ID: "a2", Name: "radarr", CPU: 2, Mem: 500},
		{ID: "j1", Name: "jellyfin", CPU: 5, Mem: 700},
		{ID: "x", Name: "suelto", Mem: 100},
	}
	rows, more := topStacks("vm", cs, svcs)
	if more != 0 || len(rows) != 3 {
		t.Fatalf("filas = %d, más = %d", len(rows), more)
	}
	arr := rows[0]
	if arr.Name != "arr" || len(arr.Members) != 2 || arr.mem != 800 || arr.cpu != 3 || arr.Href != "/stacks/vm/arr" {
		t.Errorf("stack arr = %+v", arr)
	}
	if arr.Members[0].Name != "radarr" {
		t.Errorf("los contenedores no van por memoria: %+v", arr.Members)
	}
	// Un stack de un contenedor es una fila común que lleva a su servicio.
	if j := rows[1]; j.Name != "jellyfin" || j.Members != nil || j.Href != servicePath("vm/jellyfin/jellyfin") {
		t.Errorf("jellyfin = %+v", j)
	}
	if s := rows[2]; s.Name != "suelto" || s.Href != "" || s.Icon != "deployed_code" {
		t.Errorf("suelto = %+v", s)
	}

	many := make([]agent.ContainerStats, maxContainerRows+3)
	for i := range many {
		many[i] = agent.ContainerStats{ID: string(rune('a' + i)), Name: string(rune('a' + i))}
	}
	if rows, more := topStacks("vm", many, nil); len(rows) != maxContainerRows || more != 3 {
		t.Errorf("filas = %d, más = %d", len(rows), more)
	}
}

// TestTempCharts: un gráfico por grupo de sensores, con las líneas por
// nombre (Core 2 antes que Core 10) y sin el chip cuando es uno solo; con
// más sensores que colores, van los más calientes.
func TestTempCharts(t *testing.T) {
	temps := []agent.TempValue{
		{Chip: "coretemp", Label: "Core 10", Celsius: 50},
		{Chip: "coretemp", Label: "Core 2", Celsius: 40},
		{Chip: "nvme", Label: "Composite", Celsius: 35},
		{Chip: "gigabyte_wmi", Label: "temp1", Celsius: 30},
		{Chip: "pch_cometlake", Label: "temp1", Celsius: 45},
	}
	for i := range 9 {
		temps = append(temps, agent.TempValue{Chip: "amdgpu", Label: fmt.Sprintf("s%d", i), Celsius: float64(60 + i)})
	}
	cs := tempCharts("pve", temps)
	var got []string
	for _, c := range cs {
		var lines []chartLine
		if err := json.Unmarshal([]byte(c.Series), &lines); err != nil {
			t.Fatal(err)
		}
		var ls []string
		for _, l := range lines {
			ls = append(ls, l.Label)
		}
		got = append(got, strings.TrimPrefix(c.ID, "chart:")+" "+c.Title+": "+strings.Join(ls, ", "))
	}
	want := []string{
		"temp-cpu Temperaturas · Procesador: Core 2, Core 10",
		"temp-gpu Temperaturas · Placa de video (las 8 más altas de 9): s1, s2, s3, s4, s5, s6, s7, s8",
		"temp-disk Temperaturas · Discos: Composite",
		"temp-board Temperaturas · Placa madre: gigabyte_wmi · temp1, pch_cometlake · temp1",
	}
	if !slices.Equal(got, want) {
		t.Errorf("gráficos:\n%s\nquería:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestMemoryLine(t *testing.T) {
	patriot := agent.MemoryModule{Manufacturer: "PATRIOT", Part: "6000 Series", Type: "DDR5", Size: 16 << 30, SpeedMTs: 6000, RatedMTs: 6000}
	lento := agent.MemoryModule{Manufacturer: "Kingston", Part: "KHX3200C16D4/16GX", Type: "DDR4", Size: 16 << 30, SpeedMTs: 2666, RatedMTs: 3200}
	xmp := agent.MemoryModule{Manufacturer: "Corsair", Type: "DDR5", Size: 8 << 30, SpeedMTs: 6000, RatedMTs: 4800}
	sinMarca := agent.MemoryModule{Manufacturer: "04CB", Type: "DDR4", Size: 512 << 20}
	for want, mem := range map[string]*agent.Memory{
		"": nil,
		"2 × 16 GB Patriot DDR5-6000 · 2 de 4 ranuras":               {Slots: 4, Modules: []agent.MemoryModule{patriot, patriot}},
		"16 GB Kingston DDR4-3200 CL16 a 2666 MT/s · 1 de 2 ranuras": {Slots: 2, Modules: []agent.MemoryModule{lento}},
		// Distintos: cada uno con lo suyo, en el orden de las ranuras.
		"2 × 16 GB Patriot DDR5-6000 + 8 GB Corsair DDR5-6000 · 3 de 4 ranuras": {Slots: 4, Modules: []agent.MemoryModule{patriot, xmp, patriot}},
		"512 MB DDR4 · 1 de 1 ranuras":                                          {Modules: []agent.MemoryModule{sinMarca}},
	} {
		if got := strings.ReplaceAll(memoryLine(mem), "\u00a0", " "); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestCASLatency(t *testing.T) {
	for _, c := range []struct{ kind, part, want string }{
		{"DDR4", "KHX2666C16D4/16GX", "CL16"},
		{"DDR4", "F4-3200C16-8GVK", "CL16"},
		{"DDR5", "CMK32GX5M2B6000C36", "CL36"},
		{"DDR4", "M378A2K43CB1-CTD", ""}, // la C no va seguida de dos cifras
		{"DDR4", "XX3200C36", ""},        // imposible en DDR4
		{"DDR5", "6000 Series", ""},
		{"LPDDR5", "XX6400C36", ""},
	} {
		if got := casLatency(c.kind, c.part); got != c.want {
			t.Errorf("%s %s = %q, se esperaba %q", c.kind, c.part, got, c.want)
		}
	}
}

func TestGuestOf(t *testing.T) {
	const disco = 1000 << 30
	pve := agent.System{Guests: []agent.Guest{{Kind: "vm", VMID: 100, Name: "Debian-Server"}, {Kind: "lxc", VMID: 102, Name: "dns"}, {Kind: "vm", VMID: 105, Name: "pc"}},
		SMART: []agent.SMARTDisk{{Device: "/dev/sdb", Size: disco, VMID: 100}}}
	host := func(name string) agent.System { return agent.System{Host: agent.HostInfo{Hostname: name}} }
	vm := host("debian-server")
	vm.Metrics = &agent.HostMetrics{FS: []agent.FSUsage{{Mount: "/", Virtual: true, DiskSize: 90 << 30}, {Mount: "/mnt", Virtual: true, DiskSize: disco}}}
	pc := host("pc")
	pc.Memory = &agent.Memory{Slots: 2, Modules: []agent.MemoryModule{{Type: "DDR5"}}}
	systems := map[string]agent.System{"pve": pve, "vm": vm, "adguard": host("dns"), "pc": pc, "vps": host("alquilado")}
	ver := func(systems map[string]agent.System) map[string]hostHardware {
		snap := Snapshot{Systems: systems}
		for name := range systems {
			snap.Hosts = append(snap.Hosts, HostStatus{Name: name, OK: true})
		}
		out := map[string]hostHardware{}
		for _, h := range buildHardware(snap, time.Now()) {
			out[h.Name] = h
		}
		return out
	}
	got := ver(systems)
	// "pc" se llama como una VM, pero declara sus módulos: es física.
	for name, want := range map[string][2]string{"vm": {"VM 100", "pve"}, "adguard": {"LXC 102", "pve"}, "pve": {}, "pc": {}, "vps": {}} {
		if h := got[name]; h.Guest != want[0] || h.GuestOf != want[1] {
			t.Errorf("%s: %q en %q, se esperaba %v", name, h.Guest, h.GuestOf, want)
		}
	}
	if fs := got["vm"].FS; !fs[0].Virtual || fs[1].Virtual {
		t.Errorf("el disco entregado entero no es virtual: %+v", fs)
	}
	// Otro Proxmox con una VM del mismo nombre: no se sabe cuál es.
	systems["pve2"] = agent.System{Guests: []agent.Guest{{Kind: "vm", VMID: 100, Name: "debian-server"}}}
	if h := ver(systems)["vm"]; h.Guest != "" {
		t.Errorf("ambigua: %q en %q", h.Guest, h.GuestOf)
	}
}
