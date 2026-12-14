package collect

import (
	"slices"
	"testing"
)

func TestPool(t *testing.T) {
	s := pveStorage{Storage: "local-lvm", Type: "lvmthin", Active: 1, Total: 1000, Used: 700}
	p := s.pool([]pveVolume{{Content: "images", Size: 600}, {Content: "rootdir", Size: 200}, {Content: "iso", Size: 50}})
	if !s.shared() || p.Assigned != 800 || p.Used != 700 || p.Total != 1000 {
		t.Errorf("pool = %+v", p)
	}
	if (pveStorage{Type: "dir", Active: 1}).shared() {
		t.Error("a directory storage is not a shared pool")
	}
}

func TestPassedDisks(t *testing.T) {
	got := passedDisks(map[string]any{
		"sata1":  "/dev/disk/by-id/ata-X,backup=0,size=10K",
		"scsi0":  "local-lvm:vm-100-disk-0,size=92G",
		"ide2":   "local:iso/x.iso,media=cdrom",
		"scsihw": "virtio-scsi-single",
		"cores":  8.0,
	})
	if !slices.Equal(got, []string{"/dev/disk/by-id/ata-X"}) {
		t.Errorf("passedDisks = %q", got)
	}
}

func TestSMARTCapacity(t *testing.T) {
	d, err := ParseSMART([]byte(`{"user_capacity":{"blocks":1953525168,"bytes":1000204886016}}`))
	if err != nil || d.Size != 1000204886016 {
		t.Errorf("size = %d, %v", d.Size, err)
	}
}
