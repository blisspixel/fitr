package device

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestFootprintDoesNotGuessAmongAdapters(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"card0", "card1"} {
		path := filepath.Join(dir, name, "device")
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(path, "mem_info_gtt_used"), []byte("500"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if adapter, _, ok := DefaultLinuxFootprintSources(dir, dir, 1).ReadGTTUsed(); ok {
		t.Fatalf("arbitrarily chose %s", adapter)
	}
}

func TestPagingCountersRequireBothSourcesAndExactThreshold(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "42"), 0700); err != nil {
		t.Fatal(err)
	}
	write := func(file, value string) {
		if err := os.WriteFile(filepath.Join(root, file), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("42/stat", "42 (server (x)) S 1 42 42 0 -1 4194304 100 0 5 0 10 2 0 0 20 0 1 0 12345")
	write("42/io", "read_bytes: 0\n")
	if _, ok := ReadProcPaging(root, 42); ok {
		t.Fatal("missing vmstat")
	}
	write("vmstat", "pswpin 0\n")
	if _, ok := ReadProcPaging(root, 42); ok {
		t.Fatal("missing pswpout")
	}
	write("vmstat", "pswpin 0\npswpout 0\n")
	before, ok := ReadProcPaging(root, 42)
	if !ok || before.MajFlt != 5 {
		t.Fatal(before)
	}
	write("42/stat", "42 (server (x)) S 1 42 42 0 -1 4194304 100 0 8 0 10 2 0 0 20 0 1 0 12345")
	write("42/io", "read_bytes: 1000\n")
	after, ok := ReadProcPaging(root, 42)
	d := after.Subtract(before, "speed")
	if !ok || !d.Complete() || d.Observation(10000).State != "paged" || d.Observation(10001).State != "resident" || d.Observation(0).State != "unknown" {
		t.Fatal(d)
	}
	after.Pswpin = 1
	if after.Subtract(before, "speed").Observation(0).State != "paged" {
		t.Fatal("swap hidden by missing artifact size")
	}
	after.Pswpin = 0
	after.ReadBytes = math.MaxInt64 / 10
	if after.Subtract(before, "speed").Observation(math.MaxInt64).State != "resident" {
		t.Fatal("rounded up below threshold")
	}
	if (PagingDelta{}).Observation(1).State != "unknown" {
		t.Fatal("missing deltas")
	}
}
