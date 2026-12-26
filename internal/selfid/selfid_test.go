package selfid

import (
	"strings"
	"testing"
)

func TestFind(t *testing.T) {
	id := strings.Repeat("ab12", 16)
	in := "612 590 0:52 / / rw - overlay overlay rw\n620 612 259:2 /var/lib/docker/containers/" + id + "/hostname /etc/hostname rw - ext4 /dev/sda1 rw\n"
	if got := find(in); got != id {
		t.Errorf("en un contenedor: %q", got)
	}
	if got := find("29 1 259:2 / / rw - ext4 /dev/sda1 rw\n"); got != "" {
		t.Errorf("afuera: %q", got)
	}
}
