package collect

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ImJustDoingMyPart/maestro/internal/agent"
)

const dmiUnModulo = `I:1234
E:MEMORY_ARRAY_LOCATION=System Board Or Motherboard
E:MEMORY_DEVICE_0_SIZE=17179869184
E:MEMORY_DEVICE_0_LOCATOR=DIMM_A1
E:MEMORY_DEVICE_0_BANK_LOCATOR=Not Specified
E:MEMORY_DEVICE_0_TYPE=DDR4
E:MEMORY_DEVICE_0_SPEED_MTS=3200
E:MEMORY_DEVICE_0_MANUFACTURER=Kingston
E:MEMORY_DEVICE_0_SERIAL_NUMBER=SECRETO
E:MEMORY_DEVICE_0_PART_NUMBER=KHX3200C16D4/16GX  
E:MEMORY_DEVICE_0_CONFIGURED_SPEED_MTS=2666
E:MEMORY_DEVICE_1_PRESENT=0
E:MEMORY_DEVICE_1_TYPE=Unknown
E:MEMORY_DEVICE_1_MANUFACTURER=Not Specified
E:MEMORY_ARRAY_NUM_DEVICES=2
`

func TestParseDMIMemory(t *testing.T) {
	want := &agent.Memory{Slots: 2, Modules: []agent.MemoryModule{{Slot: "DIMM_A1", Manufacturer: "Kingston",
		Part: "KHX3200C16D4/16GX", Type: "DDR4", Size: 16 << 30, SpeedMTs: 2666, RatedMTs: 3200}}}
	if got := ParseDMIMemory(strings.NewReader(dmiUnModulo)); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
	for name, in := range map[string]string{
		"vacío":      "",
		"sin módulo": "E:MEMORY_ARRAY_NUM_DEVICES=4\n",
		"QEMU": "E:MEMORY_DEVICE_0_SIZE=12884901888\nE:MEMORY_DEVICE_0_TYPE=RAM\n" +
			"E:MEMORY_DEVICE_0_MANUFACTURER=QEMU\nE:MEMORY_ARRAY_NUM_DEVICES=1\n",
	} {
		if got := ParseDMIMemory(strings.NewReader(in)); got != nil {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// El agent de un contenedor la busca en el host, y el de una LXC no la
// manda aunque la vea.
func TestMemoryHostFS(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, udevDMI)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(dmiUnModulo), 0o644); err != nil {
		t.Fatal(err)
	}
	c := &Collector{opts: Options{HostFS: root}}
	if m := c.memory(); m == nil || len(m.Modules) != 1 {
		t.Errorf("con hostfs: %+v", m)
	}
	c.lxc = true
	if m := c.memory(); m != nil {
		t.Errorf("en una LXC: %+v", m)
	}
}
