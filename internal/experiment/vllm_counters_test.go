package experiment

import (
	"os"
	"strings"
	"testing"
)

func TestVLLMCounterWindowMatchesThePinnedCPUScrapes(t *testing.T) {
	before, err := os.Open("testdata/vllm-0340-before.prom")
	if err != nil {
		t.Fatal(err)
	}
	defer before.Close()
	after, err := os.Open("testdata/vllm-0340-after.prom")
	if err != nil {
		t.Fatal(err)
	}
	defer after.Close()
	report, err := CompareVLLMCounters(before, after, "staging-qwen", "test-deployment")
	if err != nil || report.Continuity != "unverified" || len(report.Observations) != 8 {
		t.Fatalf("report or unresolved continuity changed: %+v %v", report, err)
	}
	for _, row := range report.Observations {
		var want uint64 = 3
		if row.FinishReason != "" && row.FinishReason != "stop" {
			want = 0
		}
		if row.State != "net_change" || row.NetIncrease == nil || *row.NetIncrease != want {
			t.Errorf("unexpected change for %s %s: %+v", row.Metric, row.FinishReason, row)
		}
	}
}

func TestVLLMCounterWindowDoesNotPairChangedSeriesOrDecreases(t *testing.T) {
	before := `vllm:request_queue_time_seconds_count{engine="0",model_name="m"} 10.0
vllm:request_queue_time_seconds_count{engine="1",model_name="m"} 8.0
vllm:time_to_first_token_seconds_count{model_name="m",engine="0"} 1.0
`
	after := `vllm:request_queue_time_seconds_count{model_name="m",engine="0"} 2.0
vllm:request_queue_time_seconds_count{engine="1",source="other",model_name="m"} 11.0
vllm:time_to_first_token_seconds_count{engine="0",model_name="m"} 1.0
vllm:request_queue_time_seconds_count{engine="0",model_name="unmatched"} 14.0
`
	report, err := CompareVLLMCounters(strings.NewReader(before), strings.NewReader(after), "m", "test-deployment")
	if err != nil {
		t.Fatal(err)
	}
	states := map[string]int{}
	for _, row := range report.Observations {
		states[row.State]++
		if row.State != "net_change" && row.NetIncrease != nil {
			t.Errorf("incomplete row claimed a change: %+v", row)
		}
	}
	for state, want := range map[string]int{"decreased": 1, "missing_before": 1, "missing_after": 1, "net_change": 1, "missing_both": 2} {
		if states[state] != want {
			t.Errorf("%s: got %d, want %d", state, states[state], want)
		}
	}
}

func TestVLLMCounterWindowRejectsInvalidInput(t *testing.T) {
	const valid = `vllm:request_queue_time_seconds_count{model_name="m",engine="0"} 1.0`
	for key, input := range map[string]string{
		"duplicate": valid + "\n" + valid,
		"fraction":  strings.Replace(valid, "1.0", "1.1", 1),
		"negative":  strings.Replace(valid, "1.0", "-1.0", 1),
		"unbounded": strings.Repeat("#\n", VLLMScrapeLimit),
		"label":     strings.Replace(valid, `engine="0"`, `model_name="m"`, 1),
		"timestamp": valid + " 1733359200000",
	} {
		t.Run(key, func(t *testing.T) {
			if _, err := CompareVLLMCounters(strings.NewReader(input), strings.NewReader(valid), "m", "fixture"); err == nil {
				t.Fatal("accepted an invalid scrape")
			}
		})
	}
}

func FuzzVLLMCounterLine(f *testing.F) {
	f.Add(`vllm:request_queue_time_seconds_count{model_name="m",engine="0"} 1.0`)
	f.Add(`vllm:request_success_total{model_name="m",engine="1",finished_reason="stop"} 0.0`)
	f.Add(`vllm:request_success_total{engine="0",engine="1",model_name="m"} NaN`)
	f.Fuzz(func(t *testing.T, line string) {
		key, sample, err := parseVLLMLine(line, "m")
		if err == nil && key != "" && (sample.value > maxVLLMCount || sample.metric == "") {
			t.Fatalf("invalid observation: %+v", sample)
		}
	})
}
