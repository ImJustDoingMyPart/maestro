package collect

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ImJustDoingMyPart/maestro/internal/agent"
)

// proxmoxStorage es lo que el host de Proxmox sabe de sus discos y no está
// en /proc: los espacios comunes y qué discos enteros tiene cada VM.
type proxmoxStorage struct {
	pools []agent.Pool
	// disks: dispositivo ("/dev/sdb") → la VM que lo tiene entero.
	disks map[string]agent.Guest
}

// pveGet pide una ruta de la API local con pvesh y la decodifica en v.
func pveGet(ctx context.Context, path string, v any) error {
	out, err := exec.CommandContext(ctx, "pvesh", "get", path, "--output-format", "json").Output()
	if err != nil {
		return fmt.Errorf("pvesh get %s: %w%s", path, err, stderrOf(err))
	}
	if err := json.Unmarshal(out, v); err != nil {
		return fmt.Errorf("pvesh get %s: invalid output: %w", path, err)
	}
	return nil
}

// readStorage arma proxmoxStorage para el nodo (su hostname).
func readStorage(ctx context.Context, node string, guests []agent.Guest) (proxmoxStorage, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	res := proxmoxStorage{disks: map[string]agent.Guest{}}
	base := "/nodes/" + node

	var storages []pveStorage
	if err := pveGet(ctx, base+"/storage", &storages); err != nil {
		return res, err
	}
	for _, s := range storages {
		if !s.shared() {
			continue
		}
		var content []pveVolume
		if err := pveGet(ctx, base+"/storage/"+s.Storage+"/content", &content); err != nil {
			return res, err
		}
		res.pools = append(res.pools, s.pool(content))
	}
	for _, g := range guests {
		if g.Kind != "vm" {
			continue
		}
		var config map[string]any
		if err := pveGet(ctx, base+"/qemu/"+strconv.Itoa(g.VMID)+"/config", &config); err != nil {
			return res, err
		}
		for _, path := range passedDisks(config) {
			// La configuración usa /dev/disk/by-id: se sigue el link.
			if dev, err := filepath.EvalSymlinks(path); err == nil {
				res.disks[dev] = g
			}
		}
	}
	return res, nil
}

type pveStorage struct {
	Storage string `json:"storage"`
	Type    string `json:"type"`
	Active  int    `json:"active"`
	Total   uint64 `json:"total"`
	Used    uint64 `json:"used"`
}

// shared: los que reparten espacio por adelantado, donde lo asignado y lo
// ocupado difieren. Uno de carpeta ya sale como sistema de archivos.
func (s pveStorage) shared() bool {
	return s.Active == 1 && (s.Type == "lvmthin" || s.Type == "zfspool")
}

type pveVolume struct {
	Content string `json:"content"`
	Size    uint64 `json:"size"`
}

func (s pveStorage) pool(content []pveVolume) agent.Pool {
	p := agent.Pool{Name: s.Storage, Total: s.Total, Used: s.Used}
	for _, v := range content {
		if v.Content == "images" || v.Content == "rootdir" {
			p.Assigned += v.Size
		}
	}
	return p
}

var diskKey = regexp.MustCompile(`^(scsi|sata|virtio|ide)\d+$`)

// passedDisks son los discos de una VM que son un dispositivo del host
// ("/dev/disk/by-id/…,size=…") y no un volumen de un espacio común.
func passedDisks(config map[string]any) []string {
	var out []string
	for k, v := range config {
		s, ok := v.(string)
		if !ok || !diskKey.MatchString(k) {
			continue
		}
		if path, _, _ := strings.Cut(s, ","); strings.HasPrefix(path, "/dev/") {
			out = append(out, path)
		}
	}
	return out
}
