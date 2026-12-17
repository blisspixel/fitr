package device

import "testing"

func FuzzParseProcFootprintCounters(f *testing.F) {
	f.Add([]byte("drm-driver: amdgpu\ndrm-client-id: 42\ndrm-pdev: 0000:01:00.0\ndrm-resident-gtt: 3072 KiB\ndrm-shared-gtt: 0\n"))
	f.Add([]byte("Name:\tllama-server\nVmRSS:\t56800000 kB\nRssAnon:\t2000000 kB\nRssFile:\t54000000 kB\nRssShmem:\t100000 kB\n"))
	f.Add([]byte("MemTotal: 196608000 kB\nMemAvailable: 10000000 kB\nSwapTotal: 8388608 kB\nSwapFree: 4194304 kB\n"))
	f.Add([]byte("pswpout 0\noom_kill 0\nnr_free_pages 42\n"))
	f.Add([]byte("RssAnon: 18446744073709551615 kB\nSwapTotal: 10 kB\nSwapFree: 20 kB\n"))
	f.Add([]byte{})

	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = parseDRMInfo(data, "0000:01:00.0")
		_ = ParseProcStatusRSS(data)
		avail, swapUsed, ok := ParseProcMemInfoCounters(data)
		if !ok && (avail != 0 || swapUsed != 0) {
			t.Fatalf("ParseProcMemInfoCounters returned non-zero values with ok=false: avail=%d swap=%d", avail, swapUsed)
		}
		_ = ParseProcVMStat(data)
	})
}
