package device

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestListenerGTTPairsLinuxDescriptorAndAdapter(t *testing.T) {
	proc, root := t.TempDir(), t.TempDir()
	sys := filepath.Join(root, "card1", "device")
	for _, s := range []string{sys, filepath.Join(proc, "fd"), filepath.Join(proc, "fdinfo")} {
		if err := os.MkdirAll(s, 0700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, data string) {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(sys, "uevent"), "DRIVER=amdgpu\nPCI_SLOT_NAME=0000:01:00.0\n")
	write(filepath.Join(sys, "mem_info_gtt_used"), "98452652032\n")
	add := func(fd int, target, data string) {
		if err := os.Symlink(target, filepath.Join(proc, "fd", strconv.Itoa(fd))); err != nil {
			t.Fatal(err)
		}
		write(filepath.Join(proc, "fdinfo", strconv.Itoa(fd)), data)
	}
	read := func(expected string, before uint64) drmClient {
		v, state := readListenerGTT(proc, root, "card1", before)
		if state != expected {
			t.Fatalf("wanted %s got %s", expected, state)
		}
		return v
	}
	const used = 98452652032
	add(1, "pipe:[17]", "")
	read("unavailable", used)
	add(5, "/dev/dri/renderD128", nativeFDInfo)
	add(7, "/dev/dri/renderD128", nativeFDInfo)
	v := read("observed", used)
	if v.reading.Descriptors != 2 || *v.reading.Resident != 98436059136 || *v.reading.AdapterUsed != used {
		t.Fatal("duplicated file was double counted")
	}
	read("unstable", used+1)
	path := filepath.Join(proc, "fdinfo", "7")
	write(path, strings.ReplaceAll(nativeFDInfo, "96128964", "96128963"))
	read("unstable", used)
	write(path, strings.ReplaceAll(nativeFDInfo, "17001", "17002"))
	read("multiple_clients", used)
	write(path, strings.ReplaceAll(nativeFDInfo, "01:00", "02:00"))
	read("incomplete", used)
	write(path, strings.Repeat("x", maxDRMInfo+1))
	read("incomplete", used)
	write(filepath.Join(sys, "uevent"), "PCI_SLOT_NAME=0000:01:00.0\nPCI_SLOT_NAME=0000:01:00.0\n")
	read("unavailable", used)
}
