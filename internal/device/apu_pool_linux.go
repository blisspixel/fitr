//go:build linux

package device

func readAPUDRMInto(acc *UnifiedPoolAccount, drmRoot string) {
	adapters := readDRMAdapters(drmRoot)
	if len(adapters) != 1 || !adapters[0].APU {
		return
	}
	ap := adapters[0]
	assignDRMCounterPtr(&acc.UMACarveoutBytes, acc.FieldStates, "uma_carveout_bytes", ap.VRAM)
	assignDRMCounterPtr(&acc.GTTTotalBytes, acc.FieldStates, "gtt_total_bytes", ap.GTT)
	assignDRMCounterPtr(&acc.GTTUsedBytes, acc.FieldStates, "gtt_used_bytes", ap.GTTUsed)
}

func assignDRMCounterPtr(dst **uint64, states map[string]string, field string, c drmCounter) {
	states[field] = string(c.State)
	if c.State == drmObserved {
		v := c.Bytes
		*dst = &v
	}
}
