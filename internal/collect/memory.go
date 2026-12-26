package collect

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ImJustDoingMyPart/maestro/internal/agent"
)

// udevDMI es donde udev guarda lo que leyó de la ficha de la placa madre
// (SMBIOS) al arrancar. Se lee de ahí y no de /sys/firmware/dmi/tables, que
// pide root: el agent de un contenedor o de una computadora personal no lo
// tiene.
const udevDMI = "run/udev/data/+dmi:id"

// memory da los módulos de RAM del host. Es nil si udev no los publica (una
// placa sin SMBIOS, un systemd anterior), en una LXC (son del host) y en una
// VM, donde el módulo lo inventa el hipervisor.
func (c *Collector) memory() *agent.Memory {
	if c.lxc {
		return nil
	}
	f, err := os.Open(filepath.Join(cmpOr(c.opts.HostFS, "/"), udevDMI))
	if err != nil {
		return nil
	}
	defer f.Close()
	return ParseDMIMemory(f)
}

// ParseDMIMemory lee los módulos de RAM de la base de udev: líneas
// "E:MEMORY_DEVICE_<n>_<dato>=<valor>", con una serie por ranura. El número
// de serie no se lee.
func ParseDMIMemory(r io.Reader) *agent.Memory {
	props := map[string]string{}
	s := bufio.NewScanner(r)
	for s.Scan() {
		if kv, ok := strings.CutPrefix(s.Text(), "E:MEMORY_"); ok {
			k, v, _ := strings.Cut(kv, "=")
			props[k] = strings.TrimSpace(v)
		}
	}
	slots, _ := strconv.Atoi(props["ARRAY_NUM_DEVICES"])
	m := &agent.Memory{Slots: slots}
	for i := range slots {
		get := func(k string) string {
			v := props["DEVICE_"+strconv.Itoa(i)+"_"+k]
			switch strings.ToLower(v) {
			case "unknown", "not specified", "none", "undefined":
				return ""
			}
			return v
		}
		num := func(k string) uint64 {
			n, _ := strconv.ParseUint(get(k), 10, 64)
			return n
		}
		// Los hipervisores ponen "RAM", "DRAM" u "Other"; un módulo real
		// dice su generación (DDR4, LPDDR5).
		if get("PRESENT") == "0" || num("SIZE") == 0 || !strings.Contains(get("TYPE"), "DDR") {
			continue
		}
		m.Modules = append(m.Modules, agent.MemoryModule{
			Slot: get("LOCATOR"), Bank: get("BANK_LOCATOR"),
			Manufacturer: get("MANUFACTURER"), Part: get("PART_NUMBER"),
			Type: get("TYPE"), Size: num("SIZE"),
			SpeedMTs: num("CONFIGURED_SPEED_MTS"), RatedMTs: num("SPEED_MTS"),
		})
	}
	if len(m.Modules) == 0 {
		return nil
	}
	return m
}
